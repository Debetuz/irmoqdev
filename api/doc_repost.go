package api

import (
	"fmt"
	"net/http"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
)

// O'tkazilgan hujjatni tahrirlash (0.56, 1C kabi): o'tkazilgan hujjat formada tahrirlanadi, "Записать" va
// "Провести" uni yangi mazmun bilan QAYTA o'tkazadi. Oddiy PUT o'tkazilgan hujjatni hamon rad etadi (409
// already_posted) - REST mijozlari uchun shartnoma o'zgarmadi; qayta o'tkazish shu alohida amal orqali.
//
// Hammasi bitta tranzaksiyada (0.63, doc_edit.go): o'tkazishdan chiqarish (document.Unpost), yangi mazmun (document.Update)
// va o'tkazish. Xato bo'lsa hujjat, uning harakatlari va tannarxi aynan avvalgidek qoladi, foydalanuvchi esa asl xatoni
// (masalan qoldiq yetmaydi) ko'radi.
//
// non_negative: o'tkazishdan chiqarish qadamida qoldiq tekshirilmaydi (document.WithoutBalanceCheck) - yakuniy
// holat (yangi harakatlar bilan) o'tkazishda tekshiriladi. Aks holda sotilgan tovarning kirimini tahrirlash
// (masalan narxni tuzatish) oraliq manfiy qoldiq tufayli rad etilardi.
//
// Keyingi hujjat (1C kabi, 2026-12-20): o'tkazishdan chiqarish qadamida keyingi hujjat bloklamaydi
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
	free, err := s.docs.use(id) // almaşuv şu hujjatni vaqtinça bekor qilgan bölsa - rad (docgate.go)
	if err != nil {
		writeError(w, err)
		return
	}
	defer free()
	old, oldSections, err := s.fetchOneState(r.Context(), doc, id)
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
	if req.body.Version <= 0 && s.editLanded(id, old) {
		writeError(w, fmt.Errorf("document: %s (%s): %w — oldingi tahrirga baza javob bermagan edi va hujjat özgargan: uni qayta oçib tekşiring", doc.Name, id, storage.ErrStaleState))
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
	manual, err := externalResultInput(principalOf(r), doc, old.Fields, header)
	if err != nil {
		writeError(w, err)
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
	if err := checkComplete(r.Context(), doc, merged, secs); err != nil { // post_question dan oldin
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
	period, err := s.editPosted(ctx, principalName(r), doc, id, old, header, sections)
	if err != nil {
		writeError(w, err)
		return
	}
	noteActedRow(r.Context(), merged)
	s.approvalAfterWrite(r.Context(), doc, id, principalName(r))
	s.externalManual(r, doc, id, manual, old.Fields, header)
	out := map[string]any{"reposted": true, "operative": isOperative(period, s.now())}
	if warns := s.pastWarnings(r.Context(), *past); len(warns) > 0 {
		out["warnings"] = warns
	}
	writeJSON(w, http.StatusOK, out)
}
