package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// applyListFilters — DB'siz unit testlar (pagination, 2026-09-14): limit/offset
// va maydon filtrlari storage.Query'ga to'g'ri tushishi, noto'g'ri qiymatlar
// esa DARHOL rad etilishi (jim e'tiborsiz qoldirilmasligi).

func listFilterKnown() map[string]metadata.FieldDef {
	return map[string]metadata.FieldDef{
		"title": {Name: "title", Type: metadata.TypeString},
	}
}

func TestApplyListFilters_LimitOffsetAndFilter(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/catalogs/Items?limit=10&offset=20&title=Noutbuk", nil)
	q := storage.Query{OrderBy: []string{"id"}}
	if err := applyListFilters(&q, r, listFilterKnown()); err != nil {
		t.Fatalf("kutilmagan xato: %v", err)
	}
	if q.Limit != 10 || q.Offset != 20 {
		t.Fatalf("Limit/Offset noto'g'ri: Limit=%d Offset=%d", q.Limit, q.Offset)
	}
	if len(q.Where) != 1 || q.Where[0].Column != "title" || q.Where[0].Value != "Noutbuk" {
		t.Fatalf("Where noto'g'ri: %+v", q.Where)
	}
	if len(q.OrderBy) != 1 || q.OrderBy[0] != "id" {
		t.Fatalf("chaqiruvchi bergan OrderBy o'zgarib ketdi: %v", q.OrderBy)
	}
}

func TestApplyListFilters_ZeroOffsetAllowed(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/x?offset=0&limit=0", nil)
	var q storage.Query
	if err := applyListFilters(&q, r, listFilterKnown()); err != nil {
		t.Fatalf("offset=0/limit=0 ruxsat etilishi kerak edi: %v", err)
	}
	if q.Limit != 0 || q.Offset != 0 {
		t.Fatalf("Limit/Offset 0 bo'lishi kerak: %+v", q)
	}
}

func TestApplyListFilters_InvalidPaging(t *testing.T) {
	for _, qs := range []string{"limit=-1", "offset=-1", "offset=abc", "limit=1.5", "offset="} {
		r := httptest.NewRequest(http.MethodGet, "/x?"+qs, nil)
		var q storage.Query
		if err := applyListFilters(&q, r, listFilterKnown()); err == nil {
			t.Errorf("%q uchun xato kutilgandi, olingan Query: %+v", qs, q)
		}
	}
}

func TestApplyListFilters_UnknownParam(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/x?page=2", nil)
	var q storage.Query
	if err := applyListFilters(&q, r, listFilterKnown()); err == nil {
		t.Fatalf("noma'lum \"page\" parametri uchun xato kutilgandi")
	}
}

func TestApplyListFilters_Order(t *testing.T) {
	for qs, want := range map[string]bool{"order=desc": true, "order=asc": false} {
		r := httptest.NewRequest(http.MethodGet, "/x?"+qs, nil)
		var q storage.Query
		if err := applyListFilters(&q, r, listFilterKnown()); err != nil || q.OrderDesc != want {
			t.Errorf("%q: OrderDesc=%v err=%v (kutilgan %v)", qs, q.OrderDesc, err, want)
		}
	}
	for _, qs := range []string{"order=up", "order=", "order=DESC"} {
		r := httptest.NewRequest(http.MethodGet, "/x?"+qs, nil)
		var q storage.Query
		if err := applyListFilters(&q, r, listFilterKnown()); err == nil {
			t.Errorf("%q uchun xato kutilgandi", qs)
		}
	}
}
