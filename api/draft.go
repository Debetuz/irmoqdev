package api

import (
	"context"
	"fmt"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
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

// withPostedBefore - ilgari ötkazilgan hujjat joyiga qaytarilmoqda (document.CheckComplete, wasPosted).
func withPostedBefore(ctx context.Context) context.Context {
	return context.WithValue(ctx, postedBeforeKey{}, true)
}

func checkComplete(ctx context.Context, doc *metadata.DocumentDef, header map[string]any, sections map[string][]map[string]any) error {
	was, _ := ctx.Value(postedBeforeKey{}).(bool)
	return document.CheckComplete(doc, header, sections, was)
}
