package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Hujjat faqat boşqa hujjat asosida (2026-12-17, 1C "Интерактивное добавление", OneBase `interactive_create`).
//
// `interactive_create: false` bo'lgan hujjatni qölda (ro'yxatdagi "Создать", nusxa olish, REST orqali bo'ş
// tana bilan) faqat rolida `create` amali bor foydalanuvçi yaratadi; administrator - doim. Qolganlar uçun
// `POST /documents/{name}` tanasida asos belgisi şart: `based_on: {source, source_id}` (sxemada e'lon
// qilingan manba hujjat, mavjud va foydalanuvçi uni öqiy oladi) yoki `based_on: {onec, object}` (sxemadagi
// 1C manbasi). Bu belgini `POST .../based-on` javobi beradi, interfeys uni saqlaşda qaytaradi. Kod orqali
// yaratiş (işlov, HTTP servis, almaşuv, 1C sinxronlaş) bu tekşiruvdan ötmaydi.

// errCreateFromBaseOnly — qölda yaratiş taqiqlangan hujjat asos belgisisiz yaratilmoqda (403).
var errCreateFromBaseOnly = errors.New("bu hujjat faqat boşqa hujjat asosida yaratiladi")

// docBasedOnRef — yaratiş tanasidagi asos belgisi.
type docBasedOnRef struct {
	Source   string
	SourceID string
	OneC     string
	Object   string
}

// parseDocBasedOnRef — tanadagi "based_on" obyekti (yo'q bo'lsa nil).
func parseDocBasedOnRef(v any) (*docBasedOnRef, error) {
	if v == nil {
		return nil, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("\"based_on\" — {source, source_id} yoki {onec, object} obyekt bo'lishi kerak")
	}
	return &docBasedOnRef{Source: asString(m["source"]), SourceID: metadata.CanonicalUUID(asString(m["source_id"])),
		OneC: asString(m["onec"]), Object: asString(m["object"])}, nil
}

// canCreateDocument — foydalanuvçi hujjatni qölda (asossiz) yarata oladimi.
func canCreateDocument(p *principal, doc *metadata.DocumentDef) bool {
	return doc.InteractiveCreate || p.can(metadata.PermDocuments, doc.Name, metadata.ActionCreate)
}

// checkCreateFromBase — qölda yaratiş ruxsati yo'q bo'lsa asos belgisini tekşiradi.
func (s *Server) checkCreateFromBase(r *http.Request, doc *metadata.DocumentDef, ref *docBasedOnRef) error {
	p := principalOf(r)
	if canCreateDocument(p, doc) {
		return nil
	}
	if ref == nil {
		return errCreateFromBaseOnly
	}
	if ref.OneC != "" {
		for _, b := range doc.BasedOn {
			if b.OneC != nil && strings.EqualFold(b.OneC.Source, ref.OneC) && strings.EqualFold(b.OneC.Object, ref.Object) {
				return nil
			}
		}
		return fmt.Errorf("%w: sxemada %s/%s manbasi yo'q", errCreateFromBaseOnly, ref.OneC, ref.Object)
	}
	if ref.Source == "" || ref.SourceID == "" {
		return errCreateFromBaseOnly
	}
	var src *metadata.DocumentDef
	for _, b := range doc.BasedOn {
		if d, ok := b.Source(); ok && strings.EqualFold(d.Name, ref.Source) {
			src = d
		}
	}
	if src == nil {
		return fmt.Errorf("%w: %s asosida kiritilmaydi (sxemada based_on yo'q)", errCreateFromBaseOnly, ref.Source)
	}
	header, _, err := s.fetchDocument(r.Context(), src, ref.SourceID)
	if err != nil || !p.can(metadata.PermDocuments, src.Name, metadata.ActionRead) ||
		!p.scope(metadata.PermDocuments, src.Name, metadata.ActionRead).matches(header.Fields) {
		return fmt.Errorf("%w: manba hujjat topilmadi", errCreateFromBaseOnly)
	}
	return nil
}
