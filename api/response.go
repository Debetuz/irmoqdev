package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/internal/onec"
	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
)

// errorBody — barcha xato javoblarining yagona JSON shakli.
//
// Detail (2026-09-16) — faqat Error qisqartirilganda: skriptning `reject(msg)`
// rad etishida Error = skript muallifining xabari (foydalanuvchiga
// ko'rsatiladi), Detail = to'liq ichki xato zanjiri (diagnostika uchun).
//
// Code (2026-09-19, i18n 3-bosqich) — barqaror, mashina o'qiydigan xato turi
// (`not_found`, `already_posted`, ...): `error` matni o'zbek lotinida qotirilgan
// (Go kodida), UI esa Code bo'yicha o'z tilidagi sarlavhani ko'rsatadi.
// Kodlar to'plami — `classify`da; yangi kod qo'shilsa `api/ui/i18n/*.json`ning
// 4 katalogiga ham `err.<kod>` qo'shiladi (api/i18n_test.go tekshiradi).
type errorBody struct {
	Error  string `json:"error"`
	Code   string `json:"code,omitempty"`
	Detail string `json:"detail,omitempty"`
	// Incident (B47) - xato kodi (`E-3F7A2C`), "Сообщить об ошибке" formasida tafsilot shu kod bo'yicha olinadi.
	Incident string `json:"incident,omitempty"`
	// Unique (B66) - noyoblik buzilgan maydonlar va qiymatlar (UI maydon nomini tilda ko'rsatadi).
	Unique *uniqueBody `json:"unique,omitempty"`
	// Question (B67) - `post_question` savoli: foydalanuvchi rozi bo'lsa so'rov confirmed=true bilan qaytariladi.
	Question string `json:"question,omitempty"`
	// Info (0.58) - sababning tuzilgan maʼlumoti: interfeys xabarni şundan foydalanuvçi tilida tuzadi (errinfo.go).
	Info *errorInfo `json:"info,omitempty"`
}

type uniqueBody struct {
	Fields []string `json:"fields"`
	Values []string `json:"values,omitempty"`
}

// writeJSON — muvaffaqiyatli javobni JSON sifatida yozadi. body nil bo'lsa,
// faqat status kod bilan (tana yo'q) javob beriladi (masalan 204 No Content).
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if body == nil {
		return
	}
	// Xato encoderdan chiqsa ham (masalan mijoz aloqani uzgan bo'lsa) —
	// javob sarlavhasi allaqachon yozilgan, bu yerda qilishimiz mumkin
	// bo'lgan yagona narsa — jim o'tkazib yuborish (log qatlami hali yo'q).
	_ = json.NewEncoder(w).Encode(body)
}

// writeError — Go xatosini statusFor() orqali mos HTTP status kodiga
// xaritalab, {"error": "..."} shaklida yozadi.
func writeError(w http.ResponseWriter, err error) {
	writeErrorStack(w, err, "")
}

// writeErrorStack - writeError + xato kodi (B47); stack faqat panic'da (recoverMiddleware).
func writeErrorStack(w http.ResponseWriter, err error, stack string) {
	status, code := classify(err)
	info := viewerOf(w).info(err)
	body := errorBody{Error: info.visibleText(publicText(err, code), code), Code: code}
	var rejected *businesslogic.RejectError
	if errors.As(err, &rejected) {
		body = errorBody{Error: rejected.In(viewerOf(w).context()), Code: code, Detail: rejected.Translate(viewerOf(w).context(), body.Error)}
	}
	var ee *editError
	if errors.As(err, &ee) {
		body = errorBody{Error: ee.text, Code: code, Detail: body.Error}
	}
	var ce *confirmError
	if errors.As(err, &ce) {
		body.Question = ce.Question
	}
	var ue *storage.UniqueError
	if errors.As(err, &ue) && ue.Declared && (info == nil || !info.Restricted) {
		fields := make([]string, len(ue.Columns))
		for i, c := range ue.Columns {
			fields[i] = strings.Trim(c, `"`)
		}
		body.Unique = &uniqueBody{Fields: fields, Values: ue.Values}
	}
	body.Info = info
	if !noIncident[code] {
		detail := ""
		if raw := err.Error(); raw != body.Error {
			detail = raw // javobda yöq qismi (drayver matni, yopiq nomlar): administrator uni kod böyiça xatolar jurnalida köradi
		}
		body.Incident = incidents.add(incident{Status: status, ErrCode: code, Message: body.Error, Detail: detail, Stack: stack,
			Restricted: info != nil && (info.Restricted || info.shortHidden), Owner: viewerOf(w).account()})
	}
	writeJSON(w, status, body)
}

// publicText - mijozga beriladigan matn: bazaning kutilmagan xatosida drayver matni ("pq: ...") örniga umumiy xabar.
func publicText(err error, code string) string {
	if code == "internal" && errors.Is(err, storage.ErrDriver) {
		return storage.ErrDriver.Error()
	}
	return err.Error()
}

// statusFor — Go xatosini HTTP status kodiga aylantiradi.
//
// storage paketining neytral sentinel xatolari (ErrNotFound, ErrDuplicate,
// ErrStaleState, ErrAppendOnly, ErrInsufficientStock) document/posting
// paketlari tomonidan har doim %w bilan o'raladi (masalan
// document.findByID -> Unpost -> bu yerga) — shuning uchun errors.Is
// zanjirning istalgan chuqurligida ham ishlaydi.
//
// 2026-09-14: skriptning ATAYLAB business rad etishi (`reject(msg)`,
// businesslogic.ErrRejected) endi dasturiy/skript xatosidan farqlanadi — 422;
// hujjat holati ziddiyatlari (qayta Post, o'tkazilgan hujjatni tahrirlash,
// o'tkazilmaganini Unpost, keyingi hujjat bloklagan Unpost) — 409. Qolgan
// hammasi (validatsiya, skript bug'i) — 400.
func statusFor(err error) int {
	status, _ := classify(err)
	return status
}

// errorCodes — barcha xato kodlari (UI kataloglaridagi `err.<kod>` kalitlari
// shu ro'yxat bilan bir xil bo'lishi shart — api/i18n_test.go).
var errorCodes = []string{
	"internal", "invalid_request", "ambiguous_number", "not_found", "bad_reference", "rate_limited", "auth_required", "login_failed", "totp_required", "forbidden", "last_admin", "duplicate", "unique_violation", "busy", "stale_state", "outbox_state", "period_locked", "append_only", "schema_db_change", "schema_not_applied", "reload_unfinished", "chart_marks", "debug_state", "sequence_broken", "unposted_in_period", "ai_disabled", "ai_provider", "onec_not_configured", "onec_error", "idempotency_mismatch", "idempotency_gone",
	"recorder_only", "confirm_required", "lan_auth_required", "predefined_account", "account_code_exists",
	"already_posted", "marked_for_deletion", "not_posted", "later_document", "state_transition",
	"insufficient_stock", "entry_sides", "rejected", "configurator_disabled", "config_protected", "schema_invalid", "cross_origin",
	"query_error", "result_too_large", "request_too_large", "file_too_large", "cell_too_long", "jobs_busy", "work_running", "job_finished", "approval_required", "approval_changed", "approval_posted", "has_data", "approval_state", "exchange_config", "exchange_reset", "exchange_busy", "exchange_undelivered", "exchange_version", "exchange_unreachable", "exchange_no_center", "exchange_two_centers", "exchange_code", "exchange_relink", "exchange_linked", "exchange_not_new",
	"no_snapshot", "bi_busy", "repost_running", "repost_stopped", "repost_partial", "repost_beyond", "restore_changed", "document_busy", "incomplete_document", "create_from_base", "external_unknown", "external_client", "external_result", "external_locked", "external_done", "external_failed", "phone_busy",
}

// classify — Go xatosini (HTTP status, barqaror kod) juftiga aylantiradi;
// statusFor va writeError shu bitta jadvaldan foydalanadi.
func classify(err error) (int, string) {
	switch {
	case errors.Is(err, errInternal), errors.Is(err, errCommitUnknown): // yozilgan-yozilmagani nomaʼlum: hech qaysi aniq kod töğri emas
		return http.StatusInternalServerError, "internal"
	case errors.Is(err, storage.ErrBadReference):
		return http.StatusBadRequest, "bad_reference"
	case errors.Is(err, storage.ErrNotFound), errors.Is(err, errHelpNotFound):
		return http.StatusNotFound, "not_found"
	case errors.As(err, new(*ambiguousNumberError)):
		return http.StatusBadRequest, "ambiguous_number"
	case errors.Is(err, errConfirmRequired):
		return http.StatusConflict, "confirm_required"
	case isDeclaredUnique(err):
		return http.StatusConflict, "unique_violation"
	case errors.Is(err, storage.ErrDuplicate):
		return http.StatusConflict, "duplicate"
	case errors.Is(err, storage.ErrStaleState):
		return http.StatusConflict, "stale_state"
	case errors.Is(err, storage.ErrBusy), errors.Is(err, errJobsStopping):
		return http.StatusServiceUnavailable, "busy"
	case errors.Is(err, storage.ErrOutboxState):
		return http.StatusConflict, "outbox_state"
	case errors.Is(err, storage.ErrPeriodLocked):
		return http.StatusConflict, "period_locked"
	case errors.Is(err, storage.ErrAppendOnly):
		return http.StatusConflict, "append_only"
	case errors.Is(err, errRecorderOnly):
		return http.StatusConflict, "recorder_only"
	case errors.Is(err, errPredefinedAccount):
		return http.StatusConflict, "predefined_account"
	case errors.Is(err, errAccountCodeExists):
		return http.StatusConflict, "account_code_exists"
	case errors.Is(err, posting.ErrAlreadyPosted), errors.Is(err, document.ErrAlreadyPosted):
		return http.StatusConflict, "already_posted"
	case errors.Is(err, posting.ErrMarkedForDeletion), errors.Is(err, document.ErrMarkedForDeletion):
		return http.StatusConflict, "marked_for_deletion"
	case errors.Is(err, document.ErrStateTransition):
		return http.StatusConflict, "state_transition"
	case errors.Is(err, document.ErrStateRole):
		return http.StatusForbidden, "forbidden"
	case errors.Is(err, document.ErrNotPosted):
		return http.StatusConflict, "not_posted"
	case errors.Is(err, document.ErrLaterDocumentExists):
		return http.StatusConflict, "later_document"
	case errors.As(err, new(*document.IncompleteError)):
		return http.StatusUnprocessableEntity, "incomplete_document"
	case errors.Is(err, storage.ErrInsufficientStock):
		return http.StatusUnprocessableEntity, "insufficient_stock"
	case errors.As(err, new(*businesslogic.EntrySidesError)):
		return http.StatusUnprocessableEntity, "entry_sides"
	case errors.Is(err, errExternalFailed): // reject() ni ham öz içiga oladi - undan oldin
		return http.StatusUnprocessableEntity, "external_failed"
	case errors.Is(err, businesslogic.ErrRejected):
		return http.StatusUnprocessableEntity, "rejected"
	case errors.As(err, new(*http.MaxBytesError)):
		return http.StatusRequestEntityTooLarge, "request_too_large"
	case errors.Is(err, storage.ErrResultTooLarge):
		return http.StatusRequestEntityTooLarge, "result_too_large"
	case errors.As(err, new(*xlsx.TooLargeError)):
		return http.StatusRequestEntityTooLarge, "file_too_large"
	case errors.As(err, new(*xlsx.CellTextError)):
		return http.StatusUnprocessableEntity, "cell_too_long"
	case isQueryError(err):
		return http.StatusBadRequest, "query_error"
	case errors.Is(err, errBaseFileDelete), errors.Is(err, errLockedBaseFile):
		// B64: qatlam rejimida asos konfiguratsiya himoyalangan.
		return http.StatusConflict, "config_protected"
	case errors.As(err, new(metadata.SchemaErrors)):
		return http.StatusBadRequest, "schema_invalid"
	case errors.Is(err, errRenameHasData):
		return http.StatusConflict, "has_data"
	case errors.Is(err, errApprovalRequired):
		return http.StatusConflict, "approval_required"
	case errors.Is(err, errApprovalChanged):
		return http.StatusConflict, "approval_changed"
	case errors.Is(err, errApprovalPosted):
		return http.StatusConflict, "approval_posted"
	case errors.Is(err, errExternalUnknown):
		return http.StatusConflict, "external_unknown"
	case errors.Is(err, errExternalClient):
		return http.StatusConflict, "external_client"
	case errors.Is(err, errExternalLocked):
		return http.StatusConflict, "external_locked"
	case errors.Is(err, errExternalDone):
		return http.StatusConflict, "external_done"
	case errors.Is(err, errExternalResult):
		return http.StatusForbidden, "external_result"
	case errors.Is(err, errExchangeConfig):
		return http.StatusConflict, "exchange_config"
	case errors.Is(err, errExchangeNoCenter):
		return http.StatusConflict, "exchange_no_center"
	case errors.Is(err, errExchangeTwoCenters):
		return http.StatusConflict, "exchange_two_centers"
	case errors.Is(err, errExchangeCode):
		return http.StatusForbidden, "exchange_code"
	case errors.Is(err, errExchangeRelink):
		return http.StatusConflict, "exchange_relink"
	case errors.Is(err, errExchangeLinked):
		return http.StatusConflict, "exchange_linked"
	case errors.Is(err, errExchangeNotNew):
		return http.StatusConflict, "exchange_not_new"
	case errors.Is(err, errExchangeReset):
		return http.StatusConflict, "exchange_reset"
	case errors.Is(err, errExchangeBusy):
		return http.StatusConflict, "exchange_busy"
	case errors.Is(err, errExchangeVersion):
		return http.StatusConflict, "exchange_version"
	case errors.Is(err, errExchangeUnreachable):
		return http.StatusBadGateway, "exchange_unreachable"
	case errors.Is(err, errExchangeUndelivered):
		return http.StatusConflict, "exchange_undelivered"
	case errors.Is(err, errApprovalState):
		return http.StatusConflict, "approval_state"
	case errors.Is(err, errNoSnapshot):
		return http.StatusConflict, "no_snapshot"
	case errors.Is(err, errDocBusy):
		return http.StatusConflict, "document_busy"
	case errors.Is(err, errRepostPartial):
		return http.StatusUnprocessableEntity, "repost_partial"
	case errors.As(err, new(*repostBeyondError)):
		return http.StatusConflict, "repost_beyond"
	case errors.Is(err, errRestoreChanged):
		return http.StatusConflict, "restore_changed"
	case errors.Is(err, errRepostRunning):
		return http.StatusConflict, "repost_running"
	case errors.Is(err, errRepostStopped):
		return http.StatusConflict, "repost_stopped"
	case errors.Is(err, errBIBusy):
		return http.StatusConflict, "bi_busy"
	case errors.Is(err, errCreateFromBaseOnly):
		return http.StatusForbidden, "create_from_base"
	case errors.Is(err, errApprovalRole), errors.Is(err, errForbidden):
		return http.StatusForbidden, "forbidden"
	case errors.Is(err, errWorkRunning):
		return http.StatusConflict, "work_running"
	case errors.Is(err, errJobsBusy):
		return http.StatusConflict, "jobs_busy"
	case errors.Is(err, errJobState):
		return http.StatusConflict, "job_finished"
	case errors.As(err, new(*storage.ChartMarksError)):
		return http.StatusConflict, "chart_marks"
	case errors.Is(err, errReloadUnfinished):
		return http.StatusInternalServerError, "reload_unfinished"
	case errors.Is(err, errSchemaNeedsDB):
		// Konfigurator "Play": sxema o'zgarishi bazani ham o'zgartiradi (migratsiya yo'q).
		return http.StatusConflict, "schema_db_change"
	case errors.Is(err, errSchemaNotApplied):
		return http.StatusConflict, "schema_not_applied"
	case errors.Is(err, errIdemMismatch):
		return http.StatusUnprocessableEntity, "idempotency_mismatch"
	case errors.Is(err, errIdemGone):
		return http.StatusConflict, "idempotency_gone"
	case errors.Is(err, errOneCNotConfigured):
		return http.StatusConflict, "onec_not_configured"
	case errors.As(err, new(*onec.Error)):
		// 1C/OData xatosi (2026-12-06): ulanish, huquq, OData tarkibi - matnda maslahat bor.
		return http.StatusBadGateway, "onec_error"
	case errors.Is(err, errPhoneBusy):
		return http.StatusConflict, "phone_busy"
	case errors.Is(err, errAIDisabled):
		return http.StatusConflict, "ai_disabled"
	case errors.Is(err, errAIProvider):
		return http.StatusBadGateway, "ai_provider"
	case errors.Is(err, storage.ErrSequenceBroken):
		return http.StatusConflict, "sequence_broken"
	case errors.Is(err, storage.ErrUnpostedInPeriod):
		return http.StatusConflict, "unposted_in_period"
	case errors.Is(err, errDebugState):
		return http.StatusConflict, "debug_state"
	case errors.Is(err, errConfiguratorDisabled), errors.Is(err, errNotLayerMode):
		return http.StatusNotImplemented, "configurator_disabled"
	case errors.Is(err, storage.ErrDriver) && !errors.As(err, new(*storage.NotNullError)):
		return http.StatusInternalServerError, "internal"
	default:
		return http.StatusBadRequest, "invalid_request"
	}
}

// decodeJSON — so'rov tanasini v'ga dekodlaydi, aniq (Uzbek) xato xabari
// bilan. Raqamlar json.Number sifatida saqlanishi kerak bo'lgan joylarda
// (masalan map[string]any ichidagi maydon xaritalari) chaqiruvchi o'zi
// json.Decoder yaratib UseNumber() chaqiradi (qarang coerceFields) — bu
// funksiya oddiy, tipланган struct'lar uchun.
func decodeJSON(r *http.Request, v any) error {
	if r.Body == nil {
		return fmt.Errorf("so'rov tanasi bo'sh")
	}
	return decodeBody(json.NewDecoder(r.Body), v)
}

// decodeJSONNumbers - decodeJSON kabi, raqamlar json.Number: float64 katta yoki kasr sonni jim yaxlitlardi.
func decodeJSONNumbers(r *http.Request, v any) error {
	if r.Body == nil {
		return fmt.Errorf("so'rov tanasi bo'sh")
	}
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	return decodeBody(dec, v)
}

// decodeBody - tanada bitta qiymat bölişi kerak. Undan keyingisi öqilmasa, çegaradan oşgan yoki ikki marta ulangan sörov boşidagi
// bölagi bilan bajarilib ketardi.
func decodeBody(dec *json.Decoder, v any) error {
	err := dec.Decode(v)
	if err == nil {
		if _, end := dec.Token(); !errors.Is(end, io.EOF) {
			err = errors.New("qiymatdan keyin ortiqcha ma'lumot bor")
			if errors.As(end, new(*http.MaxBytesError)) {
				err = end
			}
		}
	}
	if err != nil {
		return fmt.Errorf("so'rov tanasi (JSON) noto'g'ri: %w", err)
	}
	return nil
}

// decodeJSONFields — so'rov tanasini map[string]any'ga, raqamlarni
// json.Number sifatida saqlab, dekodlaydi (coerceFields shu bilan ishlaydi
// — qarang coerce.go). target nil bo'lishi mumkin (masalan tana umuman
// yo'q/bo'sh bo'lishi joiz joylarda) — bunday holda bo'sh xarita qaytadi.
func decodeJSONFields(r *http.Request) (map[string]any, error) {
	if r.Body == nil || r.ContentLength == 0 {
		return map[string]any{}, nil
	}
	var raw map[string]any
	if err := decodeJSONNumbers(r, &raw); err != nil {
		return nil, err
	}
	if raw == nil {
		raw = map[string]any{}
	}
	return raw, nil
}

// decodeJSONRawObject — decodeJSONFields bilan bir xil (raqamlar
// json.Number), lekin ICHKI (nested) obyekt/massivlarni ham saqlaydi —
// documentBody kabi "header"/"sections" ikki darajali strukturalar uchun
// (encoding/json.Decoder.UseNumber() butun daraxt bo'ylab amal qiladi,
// faqat eng tashqi darajada emas).
func decodeJSONRawObject(r *http.Request) (map[string]any, error) {
	return decodeJSONFields(r)
}

// isQueryError — so'rov tilining sintaksis yoki sxema tekshiruvi xatosi (matnda qator:ustun bor).
func isQueryError(err error) bool {
	var se *query.SyntaxError
	var re *query.ResolveError
	return errors.As(err, &se) || errors.As(err, &re)
}

// isDeclaredUnique — sxemadagi `indexes:` noyobligi buzilgan (B66).
func isDeclaredUnique(err error) bool {
	var ue *storage.UniqueError
	return errors.As(err, &ue) && ue.Declared
}
