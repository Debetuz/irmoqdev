package api

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Hujjatlar ro'yxatidagi summa ustunlari (B23, 2026-12-01): `list_totals: [rows.amount]` — har hujjat
// uchun tabel qismi maydoni yig'indisi `_totals` kalitida ({"rows.amount": "123.00"}). Yig'indi aniq
// (decimal), maydon shkalasida; qatorsiz hujjatda nol. Faqat ko'rinish uchun — bazada saqlanmaydi.

const listTotalsChunk = 500

func (s *Server) attachListTotals(ctx context.Context, doc *metadata.DocumentDef, out []map[string]any) error {
	if len(doc.ListTotals) == 0 || len(out) == 0 {
		return nil
	}
	ids := make([]string, 0, len(out))
	for _, row := range out {
		if id, ok := row["id"].(string); ok {
			ids = append(ids, id)
		}
	}
	sums := map[string]map[string]decimal.Decimal{} // doc id -> key -> yig'indi
	bySection := map[string][]metadata.ListTotalDef{}
	for _, lt := range doc.ListTotals {
		bySection[lt.Section] = append(bySection[lt.Section], lt)
	}
	for sec, lts := range bySection {
		for start := 0; start < len(ids); start += listTotalsChunk {
			chunk := ids[start:min(start+listTotalsChunk, len(ids))]
			recs, err := s.Store.Find(ctx, storage.Query{
				Table: postgres.DocumentSectionTable(doc.Name, sec),
				Where: []storage.Condition{{Column: "doc_id", Op: storage.OpIn, Value: chunk}},
			})
			if err != nil {
				return fmt.Errorf("document %q: %s yig'indisi: %w", doc.Name, sec, err)
			}
			for _, rec := range recs {
				docID := fmt.Sprint(rec.Fields["doc_id"])
				for _, lt := range lts {
					v := rec.Fields[lt.Field.Name]
					if v == nil {
						continue
					}
					d, err := decimal.NewFromString(fmt.Sprint(v))
					if err != nil {
						return fmt.Errorf("document %q: %s qiymati %q: %w", doc.Name, lt.Key(), v, err)
					}
					if sums[docID] == nil {
						sums[docID] = map[string]decimal.Decimal{}
					}
					sums[docID][lt.Key()] = sums[docID][lt.Key()].Add(d)
				}
			}
		}
	}
	for _, row := range out {
		id, _ := row["id"].(string)
		t := make(map[string]any, len(doc.ListTotals))
		for _, lt := range doc.ListTotals {
			t[lt.Key()] = sums[id][lt.Key()].StringFixed(int32(lt.Field.Scale))
		}
		row["_totals"] = t
	}
	return nil
}

// listTotalsJSON — /metadata uchun.
func listTotalsJSON(doc *metadata.DocumentDef) []map[string]any {
	out := make([]map[string]any, 0, len(doc.ListTotals))
	for _, lt := range doc.ListTotals {
		out = append(out, map[string]any{"key": lt.Key(), "section": lt.Section, "field": fieldsJSON([]metadata.FieldDef{lt.Field})[0]})
	}
	return out
}
