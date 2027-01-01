package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

// Taşqi tizim javobi har xil böladi (O141): uzun matnning 4000-baytiga harf örtasi tögri keladi, nol bayt yoki boşqa kodirovkadagi
// matn uçraydi. PostgreSQL bunday matnni qabul qilmaydi: natija yozilmay, yetkazilgan xabar qayta-qayta yuborilardi.

func TestSQLite_OutboxAnyResponse(t *testing.T) {
	clk := &testClock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	runOutboxAnyResponse(t, testServerSQLiteReg(t, outboxSchema(t), clk.now, nil), clk)
}

func TestIntegration_OutboxAnyResponse(t *testing.T) {
	clk := &testClock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	runOutboxAnyResponse(t, testServerPostgresReg(t, outboxSchema(t), clk.now, nil), clk)
}

func runOutboxAnyResponse(t *testing.T, ts *httptest.Server, clk *testClock) {
	base := ts.URL + "/api/v1"
	bodies := map[string]string{
		"harf örtasi":  "a" + strings.Repeat("ў", 3000),
		"nol bayt":     "ok\x00ok",
		"windows-1251": "\xcf\xf0\xe8\xed\xff\xf2\xee",
		"oddiy":        `{"ok":true}`,
	}
	var mu sync.Mutex
	hits := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Title string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		mu.Lock()
		hits[in.Title]++
		mu.Unlock()
		_, _ = w.Write([]byte(bodies[in.Title]))
	}))
	defer srv.Close()
	if resp, b := doJSON(t, http.MethodPut, base+"/outbox/endpoints/soliq", map[string]any{"url": srv.URL}); resp.StatusCode != http.StatusOK {
		t.Fatalf("manzil: %d %v", resp.StatusCode, b)
	}
	for title := range bodies {
		_, b := doJSON(t, http.MethodPost, base+"/documents/Invoice", map[string]any{"header": map[string]any{"title": title, "amount": "1.00"}, "sections": map[string]any{}})
		if resp, b := doJSON(t, http.MethodPost, base+"/documents/Invoice/"+b["id"].(string)+"/post", map[string]any{"period": "2026-12-07T10:00:00Z"}); resp.StatusCode != http.StatusOK {
			t.Fatalf("post: %d %v", resp.StatusCode, b)
		}
	}
	for i := 0; i < 3; i++ { // ijara muddati ötgaç yozilmay qolgan xabar qayta olinardi
		doJSON(t, http.MethodPost, base+"/outbox/deliver", map[string]any{})
		clk.add(time.Hour)
	}
	_, list := doJSONArray(t, http.MethodGet, base+"/outbox", nil)
	if len(list) != len(bodies) {
		t.Fatalf("xabarlar: %d", len(list))
	}
	mu.Lock()
	defer mu.Unlock()
	for _, m := range list {
		var in struct{ Title string }
		_ = json.Unmarshal([]byte(m["body"].(string)), &in)
		got, _ := m["response_body"].(string)
		if m["status"] != "sent" || hits[in.Title] != 1 {
			t.Errorf("%s: holat %v, %d marta yuborildi", in.Title, m["status"], hits[in.Title])
		}
		if !utf8.ValidString(got) || len(got) > 4000 || strings.Contains(got, "\x00") {
			t.Errorf("%s: saqlangan javob yaroqsiz (%d bayt)", in.Title, len(got))
		}
		switch in.Title {
		case "harf örtasi":
			if !strings.HasPrefix(bodies[in.Title], got) || len(got) != 3999 {
				t.Errorf("uzun javob: %d bayt", len(got))
			}
		case "nol bayt":
			if got != "okok" {
				t.Errorf("nol bayt: %q", got)
			}
		case "oddiy":
			if got != bodies[in.Title] {
				t.Errorf("oddiy: %q", got)
			}
		}
	}
}
