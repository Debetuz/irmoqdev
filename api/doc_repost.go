package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// O'tkazilgan hujjatni tahrirlash (0.56, 1C kabi): o'tkazilgan hujjat formada tahrirlanadi, "Записать" va
// "Провести" uni yangi mazmun bilan QAYTA o'tkazadi. Oddiy PUT o'tkazilgan hujjatni hamon rad etadi (409
// already_posted) - REST mijozlari uchun shartnoma o'zgarmadi; qayta o'tkazish shu alohida amal orqali.
//
// Tartib: o'tkazishdan chiqarish (document.Unpost, barcha xavfsizlik shartlari bilan) -> yangi mazmunni yozish
// (document.Update) -> o'tkazish. Bu uchta alohida tranzaksiya; 2-3-qadam xato bersa, hujjat ESKI mazmuni bilan
// qayta yoziladi va qayta o'tkaziladi (kompensatsiya, api/exchange.go'dagi qabul bilan bir xil naqsh). Natija:
// muvaffaqiyatsiz qayta o'tkazishdan keyin hujjat avvalgidek o'tkazilgan qoladi va foydalanuvchi asl xatoni
// (masalan qoldiq yetmaydi) ko'radi. Kompensatsiya ham o'tmasa (oraliqda boshqa hujjat shu qoldiqni ishlatgan) -
// xabarda aniq aytiladi: hujjat yangi mazmun bilan o'tkazilmagan holda qoladi.
//
// non_negative: o'tkazishdan chiqarish bosqichida qoldiq tekshirilmaydi (document.WithoutBalanceCheck) - yakuniy
// holat (yangi harakatlar bilan) o'tkazishda tekshiriladi. Aks holda sotilgan tovarning kirimini tahrirlash
// (masalan narxni tuzatish) oraliq manfiy qoldiq tufayli rad etilardi.
//
// Keyingi hujjat (1C kabi, 2026-12-20): o'tkazishdan chiqarish bosqichida keyingi hujjat bloklamaydi
// (document.WithLaterAsSequence) - ketma-ketlik shu sanadan buzilgan deb belgilanadi. Oddiy Unpost avvalgidek
// bloklanadi.

type repostEditRequest struct {
	body        documentBody
	interactive bool
	confirmed   bool
}

func decodeRepostEdit(r *http.Request) (repostEditRequest, error) {
	raw, err := decodeJSONRawObject(r)
	if err != nil {
		return repostEditRequest{}, err
	}
	body, err := documentBodyFromRaw(raw)
	if err != nil {
		return repostEditRequest{}, err
	}
	req := repostEditRequest{body: body}
	for k, dst := range map[string]*bool{"interactive": &req.interactive, "confirmed": &req.confirmed} {
		if v, ok := raw[k]; ok && v != nil {
			b, ok := v.(bool)
			if !ok {
				return repostEditRequest{}, fmt.Errorf("%q true/false bo'lishi kerak", k)
			}
			*dst = b
		}
	}
	return req, nil
}

// POST /api/v1/documents/{name}/{id}/repost {header, sections, version?, interactive?, confirmed?}
func (s *Server) handleDocumentRepost(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	id := r.PathValue("id")
	doc, err := s.lookupDocument(name)
	if err != nil {
		writeError(w, err)
		return
	}
	// Marshrut ruxsati - o'tkazilganni o'zgartirish (edit_posted, authz.go); tahrir bo'lgani uchun yozish ruxsati ham kerak.
	if !principalOf(r).can(metadata.PermDocuments, doc.Name, metadata.ActionWrite) {
		writeError(w, fmt.Errorf("%w: Document.%s - yozish huquqi yo'q", errForbidden, doc.Name))
		return
	}
	if err := s.externalLocked(r.Context(), doc, id); err != nil { // K1: tashqi tizim tasdiqlagan hujjat
		writeError(w, err)
		return
	}
	req, err := decodeRepostEdit(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if req.body.Incomplete {
		writeError(w, fmt.Errorf("\"incomplete\": ötkazilgan hujjat töliq bölişi şart"))
		return
	}
	header, err := coerceDocumentHeader(doc, req.body.Header)
	if err != nil {
		writeError(w, err)
		return
	}
	sections, err := coerceDocumentSections(doc, req.body.Sections)
	if err != nil {
		writeError(w, err)
		return
	}

	ctx, release, err := s.gate.enter(noGateWait(r.Context())) // qayta ötkaziş paytida rad etiladi (postgate.go)
	if err != nil {
		writeError(w, err)
		return
	}
	defer release()
	r = r.WithContext(ctx)
	free, err := s.docs.edit(id) // bekor qiliş va qayta ötkaziş orasida hujjatga boşqa amal qilinmasin (docgate.go)
	if err != nil {
		writeError(w, err)
		return
	}
	defer free()
	old, oldSections, err := s.fetchDocument(r.Context(), doc, id)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.rowCheck(r, metadata.PermDocuments, doc.Name)(old.Fields); err != nil { // ruxsat tekşiruvidan keyin özgargan bölişi mumkin
		writeError(w, err)
		return
	}
	if posted, _ := old.Fields["posted"].(bool); !posted {
		writeError(w, fmt.Errorf("document: %s (%s): %w — o'tkazilmagan hujjat oddiy saqlanadi (PUT) va o'tkaziladi (.../post)", doc.Name, id, document.ErrNotPosted))
		return
	}
	if del, _ := old.Fields["deleted"].(bool); del {
		writeError(w, fmt.Errorf("document: %s (%s): %w", doc.Name, id, posting.ErrMarkedForDeletion))
		return
	}
	if v := req.body.Version; v > 0 && v != recordVersion(old) {
		writeError(w, fmt.Errorf("document: %s (%s): %w — hujjat formadan keyin o'zgargan, qayta oching", doc.Name, id, storage.ErrStaleState))
		return
	}

	// Eski sana ham, yangisi ham: keçagi hujjatni bugunga suriş ham orqa sananing harakatlarini özgartiradi.
	if err := s.requireBackdate(principalOf(r), doc, old.Fields, docDateOf(old.Fields), docDateOf(header)); err != nil {
		writeError(w, err)
		return
	}
	if !s.writeHiddenOK(w, r, metadata.PermDocuments, doc.Name, header) {
		return
	}
	// Marşrut joriy yozuvni edit_posted doirasida tekşirgan; yoziş doirasi boşqa roldan bölişi mumkin, u ham kerak: aks
	// holda begona hujjat yangi qiymatlar bilan öz doirasiga "olib qöyilardi".
	if !s.rowWriteOK(r, metadata.PermDocuments, doc.Name, old.Fields, nil) || !s.rowWriteOK(r, metadata.PermDocuments, doc.Name, old.Fields, header) {
		writeRowForbidden(w, nil)
		return
	}
	if err := s.documentBeforeWrite(r, doc, id, false, header, sections); err != nil { // B67
		writeError(w, err)
		return
	}
	if err := s.approvalGate(r.Context(), doc, id); err != nil { // kelishuv (2026-12-07)
		writeError(w, err)
		return
	}
	// Yangi mazmun: eski va yangi birlashtirilgan (document.Update semantikasi).
	merged := mergeFields(old.Fields, header)
	secs := make(map[string][]map[string]any, len(oldSections))
	for k, v := range oldSections {
		secs[k] = v
	}
	for k, v := range sections {
		secs[k] = v
	}
	if err := checkComplete(r.Context(), doc, merged, secs); err != nil { // bekor qilişdan oldin
		writeError(w, err)
		return
	}
	if req.interactive { // post_question yangi mazmun bilan
		if err := s.postQuestion(r, doc, id, req.confirmed, merged, secs); err != nil {
			writeError(w, err)
			return
		}
	}

	ctx = document.WithSchema(r.Context(), s.reg())
	before := s.approvalSnapshot(r.Context(), doc, id)
	ctx, past := withPastCheck(ctx)
	period, err := s.repostEdited(ctx, principalName(r), doc, id, old, oldSections, header, sections)
	if err != nil {
		writeError(w, err)
		return
	}
	if before != s.approvalSnapshot(r.Context(), doc, id) {
		s.resetApprovalOnEdit(r.Context(), doc, id, principalName(r))
	}
	out := map[string]any{"reposted": true, "operative": isOperative(period, s.now())}
	if warns := s.pastWarnings(r.Context(), *past); len(warns) > 0 {
		out["warnings"] = warns
	}
	writeJSON(w, http.StatusOK, out)
}

// repostEdited — o'tkazishdan chiqarish, yangi mazmunni yozish, o'tkazish; xato bo'lsa eski mazmunni tiklab qayta
// o'tkazish. Qaytgan sana - harakatlar sanasi.
func (s *Server) repostEdited(ctx context.Context, user string, doc *metadata.DocumentDef, id string, old storage.Record,
	oldSections map[string][]map[string]any, header map[string]any, sections map[string][]map[string]any) (time.Time, error) {
	// Eski harakatlar (non_negative registrlar): bekor qiliş ularni tekşiruvsiz öçiradi, yakuniy ötkaziş esa
	// yangi minus eski taʼsirni tekşiradi (posting.WithReplaced).
	replaced := map[string][]storage.Record{}
	for _, rd := range doc.PostRegisterDefs() {
		if len(rd.NonNegativeRules()) == 0 {
			continue
		}
		recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.RegisterTable(rd.Name), Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}})
		if err != nil {
			return time.Time{}, err
		}
		if len(recs) > 0 {
			replaced[rd.Name] = recs
		}
	}
	same := func(fields map[string]any) error { // boşqa server jarayoni orada özgartirgan bölsa - uning işi yöqolmasin
		if v, _ := fields["version"].(int64); v != recordVersion(old) {
			return storage.ErrStaleState
		}
		return nil
	}
	uctx := document.WithRowCheck(document.WithLaterAsSequence(document.WithoutBalanceCheck(ctx)), same)
	if err := document.Unpost(uctx, s.Store, doc, id); err != nil {
		return time.Time{}, err // hech narsa o'zgarmagan
	}
	if s.editPause != nil {
		s.editPause()
	}
	var cause error
	if err := document.Update(ctx, s.Store, doc, id, header, sections); err != nil {
		cause = err
	} else if period, err := s.postStoredCtx(posting.WithReplaced(ctx, replaced), user, doc, id); err != nil {
		cause = err
	} else {
		return period, nil
	}

	// Kompensatsiya: eski sarlavha (sxema maydonlari va sana) va BARCHA tabel qismlari qaytariladi.
	restore := map[string]any{}
	for _, f := range doc.HeaderFields {
		if v, ok := old.Fields[f.Name]; ok {
			restore[f.Name] = v
		}
	}
	if d, ok := old.Fields[metadata.DocumentDateColumn].(time.Time); ok && !d.IsZero() {
		restore[metadata.DocumentDateColumn] = d
	}
	secs := make(map[string][]map[string]any, len(doc.TabularOrder))
	for _, sec := range doc.TabularOrder {
		rows := oldSections[sec]
		if rows == nil {
			rows = []map[string]any{}
		}
		secs[sec] = rows
	}
	var restoreErr error
	if err := document.Update(ctx, s.Store, doc, id, restore, secs); err != nil {
		restoreErr = err
	} else if _, err := s.postStoredCtx(withPostedBefore(ctx), user, doc, id); err != nil {
		restoreErr = err
	}
	if restoreErr != nil {
		return time.Time{}, &repostRestoreError{cause: cause, restore: restoreErr}
	}
	return time.Time{}, cause // hujjat avvalgi mazmuni bilan o'tkazilgan
}

// repostRestoreError — qayta o'tkazish ham, eski holatni tiklash ham o'tmadi. Status va kod asl xatoga ko'ra
// (Unwrap), xabarda hujjat holati aytiladi.
type repostRestoreError struct {
	cause, restore error
}

func (e *repostRestoreError) Error() string {
	return fmt.Sprintf("%v; hujjatni avvalgi holatiga qaytarib bo'lmadi (%v) - u hozir o'tkazilmagan, tekshirib qayta o'tkazing",
		hookMessage(e.cause), hookMessage(e.restore))
}

func (e *repostRestoreError) Unwrap() error { return e.cause }
