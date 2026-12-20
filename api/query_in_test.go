package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// `maydon__in=id1,id2` (2026-12-20, jurnal `where:` sharti) — DB'siz: faqat havola maydoni,
// har qiymat UUID, bo'sh ro'yxat hech narsa topmaydi, 1000 tadan ko'pi rad etiladi.
func TestApplyListFilters_RefIn(t *testing.T) {
	known := map[string]metadata.FieldDef{
		"title":        {Name: "title", Type: metadata.TypeString},
		"cash_account": {Name: "cash_account", Type: metadata.TypeRef},
	}
	const a, b = "01a293a4-3fa5-7cd2-a7bc-2acb81d5172c", "01a293a4-3ff8-776c-a752-434403e87220"

	parse := func(qs string) (storage.Query, error) {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/documents/X?"+qs, nil)
		q := storage.Query{OrderBy: []string{"id"}}
		return q, applyListFilters(&q, r, known)
	}

	q, err := parse("cash_account__in=" + a + ",%20" + b + ",")
	if err != nil {
		t.Fatalf("xato: %v", err)
	}
	if len(q.Where) != 1 || q.Where[0].Column != "cash_account" || q.Where[0].Op != storage.OpIn {
		t.Fatalf("Where = %+v", q.Where)
	}
	if vals, _ := q.Where[0].Value.([]string); len(vals) != 2 || vals[0] != a || vals[1] != b {
		t.Errorf("qiymatlar = %v", q.Where[0].Value)
	}

	// Bo'sh ro'yxat (shartga mos element yo'q) - hech narsa topilmasligi kerak, filtrsiz qolmasin.
	q, err = parse("cash_account__in=")
	if err != nil {
		t.Fatalf("bo'sh ro'yxat: %v", err)
	}
	if vals, _ := q.Where[0].Value.([]string); len(vals) != 1 || vals[0] != "00000000-0000-0000-0000-000000000000" {
		t.Errorf("bo'sh ro'yxat qiymati = %v", q.Where[0].Value)
	}

	many := strings.TrimSuffix(strings.Repeat(a+",", 1001), ",")
	for qs, want := range map[string]string{
		"title__in=x":                  "faqat havola",
		"unknown__in=" + a:             "faqat havola",
		"cash_account__in=" + a + ",x": "UUID emas",
		"cash_account__in=" + many:     "1000",
	} {
		if _, err := parse(qs); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.40s: %q kutilgandi, olingani %v", qs, want, err)
		}
	}
}
