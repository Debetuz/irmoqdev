package api

import (
	"context"
	"errors"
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
// (document.UpdateAt) -> o'tkazish. Bu uchta alohida tranzaksiya; 2-3-qadam xato bersa, hujjat ESKI mazmuni bilan
// qayta yoziladi va qayta o'tkaziladi (kompensatsiya, api/exchange.go'dagi qabul bilan bir xil naqsh). Natija:
// muvaffaqiyatsiz qayta o'tkazishdan keyin hujjat avvalgidek o'tkazilgan qoladi va foydalanuvchi asl xatoni
// (masalan qoldiq yetmaydi) ko'radi. Kompensatsiya ham o'tmasa (oraliqda boshqa hujjat shu qoldiqni ishlatgan) -
// xabarda aniq aytiladi: hujjat o'tkazilmagan, u eski mazmuni bilan qayta ötkaziş navbatiga tuşadi. Sörov uzilsa yoki dastur
// öçirilsa ham hujjat jimgina qoralamada qolmaydi (0.62, unposted.go).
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
	done := release
	defer func() { done() }()
	r = r.WithContext(ctx)
	free, err := s.docs.edit(id) // bekor qiliş va qayta ötkaziş orasida hujjatga boşqa amal qilinmasin (docgate.go)
	if err != nil {
		writeError(w, err)
		return
	}
	done = func() { free(); release() }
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
	if ctx, err = s.approvalGateEdit(r.Context(), doc, id, old.Fields, oldSections, header, sections); err != nil { // kelishuv (2026-12-07)
		writeError(w, err)
		return
	}
	r = r.WithContext(ctx)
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

	if err := s.approvalBeforeWrite(r.Context(), doc, id); err != nil {
		writeError(w, err)
		return
	}
	ctx = document.WithSchema(r.Context(), s.reg())
	ctx, past := withPastCheck(ctx)
	period, err := s.repostEdited(ctx, principalName(r), doc, id, old, oldSections, header, sections)
	if err != nil {
		if rerr := (*repostRestoreError)(nil); errors.As(err, &rerr) && rerr.later != nil {
			rerr.later(done)
			done = func() {}
		}
		writeError(w, err)
		return
	}
	s.approvalAfterWrite(r.Context(), doc, id, principalName(r))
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
	u, err := newUnposted(doc, old, oldSections, user)
	if err != nil {
		return time.Time{}, err
	}
	if err := ctx.Err(); err != nil {
		return time.Time{}, err
	}
	// Şu yerdan boşlab sörov uzilsa ham amal oxirigaça boradi; dastur öçirilsa - u.save yozuvi böyiça tiklanadi (unposted.go).
	ctx = context.WithoutCancel(ctx)
	uctx := document.WithRowCheck(document.WithLaterAsSequence(document.WithoutBalanceCheck(ctx)), same)
	if err := document.Unpost(document.WithUnpostTx(uctx, u.save), s.Store, doc, id); err != nil {
		if !u.unsure || !noReply(err) {
			return time.Time{}, err // hech narsa o'zgarmagan
		}
		return time.Time{}, s.takeBack(ctx, doc, u, err) // Commit bajarilgan bölişi mumkin
	}
	u.unsure = false
	defer func() {
		if p := recover(); p != nil { // dastur xatosi: hujjat qaytariladi, xato esa odatdagidek jurnalga tuşadi
			if err := s.restoreUnposted(ctx, doc, u); err != nil {
				_ = s.queueUnposted(ctx, doc, u, err)
			}
			panic(p)
		}
	}()
	if s.editPause != nil {
		s.editPause()
	}
	// Yoziş ham, ötkaziş ham aniq versiyaga: orada boşqa server yozgan bölsa, uning yozgani tahrirga jimgina qöşilib ötmasin.
	written, cause := document.UpdateAt(document.WithUpdateTx(ctx, u.wrote), s.Store, doc, id, u.Version, header, sections)
	if cause == nil {
		if s.editWritten != nil {
			s.editWritten()
		}
		period, err := s.postStoredCtx(withPostTx(withExactVersion(posting.WithReplaced(ctx, replaced), written), u.drop), user, doc, id)
		if err == nil {
			return period, nil
		}
		cause = err
	}
	return time.Time{}, s.takeBack(ctx, doc, u, cause)
}

// takeBack - kompensatsiya: hujjatning ötkazilgan mazmuni qaytariladi; u ham ötmasa hujjat qayta ötkaziş navbatida körinadi.
// Natija - foydalanuvçiga aytiladigan xato: cause (hujjat avvalgi mazmuni bilan ötkazilgan) yoki repostRestoreError.
func (s *Server) takeBack(ctx context.Context, doc *metadata.DocumentDef, u *unpostedDoc, cause error) error {
	err := s.restoreUnposted(ctx, doc, u)
	if err == nil {
		return cause
	}
	rerr := &repostRestoreError{cause: cause, restore: err}
	if s.queueUnposted(ctx, doc, u, err) != nil {
		rerr.later = func(done func()) { go s.restoreLater(ctx, doc, u, done) }
	}
	return rerr
}

// repostRestoreError — qayta o'tkazish ham, eski holatni tiklash ham o'tmadi. Status va kod asl xatoga ko'ra
// (Unwrap), xabarda hujjat holati aytiladi. later nil emas - baza javob bermadi, navbatga ham yozib bölmadi: çaqiruvçi
// hujjatni band qilgan qulflarni şunga beradi, u baza qaytgaç hujjatni tiklab, ularni boşatadi.
type repostRestoreError struct {
	cause, restore error
	later          func(done func())
}

// unposted - hujjat haqiqatan ötkazilmagan; baza bekor qilişni tasdiqlamagan bölsa bu nomaʼlum.
func (e *repostRestoreError) unposted() bool { return !errors.Is(e.restore, errCommitUnknown) }

func (e *repostRestoreError) Error() string {
	if !e.unposted() {
		return hookMessage(e.cause)
	}
	return fmt.Sprintf("%v; hujjatni avvalgi holatiga qaytarib bo'lmadi (%v) - u hozir o'tkazilmagan, tekshirib qayta o'tkazing",
		hookMessage(e.cause), hookMessage(e.restore))
}

func (e *repostRestoreError) Unwrap() error { return e.cause }
