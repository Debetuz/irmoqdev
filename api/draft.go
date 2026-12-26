package api

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Yarimta qoralama (0.59, A3; metadata/draft.go). Saqlaşda sörov `incomplete: true` bilan keladi va hujjatning DraftView
// körinişi işlatiladi; belgisiz sörov (REST integratsiyalari) avvalgidek hamma majburiy maydonni talab qiladi. Ötkazişning
// har yöli avval checkComplete'dan ötadi: savol, taşqi tizim (fiskal çek) va kelişuvdan ham oldin.

// saveRules - saqlaş qoidalari: oddiy yoki yarimta qoralamaniki.
func saveRules(doc *metadata.DocumentDef, body documentBody) (*metadata.DocumentDef, error) {
	if !body.Incomplete {
		return doc, nil
	}
	if !doc.IncompleteDrafts {
		return nil, fmt.Errorf("\"incomplete\": Document.%s uçun yoqilmagan (YAML: incomplete_drafts: true)", doc.Name)
	}
	return doc.DraftView(), nil
}

type postedBeforeKey struct{}

// withPostedBefore - ilgari ötkazilgan hujjat joyiga qaytarilmoqda (tahrir muvaffaqiyatsiz böldi, almaşuv): checkComplete
// tekşirmaydi. Majburiy maydon keyingi relizda qöşilgan bölsa eski hujjatlarda u böş (migratsiya qiymat öylab topmaydi),
// tekşiruv ularni ötkazilmagan holda qoldirardi. Qayta ötkaziş navbati ham tekşirmaydi (queuedComplete).
func withPostedBefore(ctx context.Context) context.Context {
	return context.WithValue(ctx, postedBeforeKey{}, true)
}

func checkComplete(ctx context.Context, doc *metadata.DocumentDef, header map[string]any, sections map[string][]map[string]any) error {
	if ctx.Value(postedBeforeKey{}) != nil {
		return nil
	}
	return document.CheckComplete(doc, header, sections)
}

// queuedComplete - töxtagan qayta ötkaziş navbatidagi hujjat (vaqtinça bekor qilingan) qoralama kabi körinadi, lekin navbat
// uni savolsiz ötkazadi: yarimta saqlab bölmaydi. header, sections - saqlanayotgan qismi, qolgani bazadan.
func (s *Server) queuedComplete(ctx context.Context, doc *metadata.DocumentDef, id string, header map[string]any, sections map[string][]map[string]any) error {
	if _, ok := s.Store.(storage.SettingsStore); !ok {
		return nil
	}
	q, err := s.loadRepostQueue(ctx)
	if err != nil || q == nil || !slices.ContainsFunc(q.Items, func(it repostItem) bool { return it.ID == id }) {
		return err
	}
	old, oldSections, err := s.fetchDocument(ctx, doc, id)
	if err != nil {
		return err
	}
	secs := maps.Clone(oldSections)
	if secs == nil {
		secs = map[string][]map[string]any{}
	}
	maps.Copy(secs, sections)
	return document.CheckComplete(doc, mergeFields(old.Fields, header), secs)
}
