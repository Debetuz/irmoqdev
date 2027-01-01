package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Xabar yölda yoki navbati kelguniça hujjati bekor qilinadi, tuzatiladi, qayta ötkaziladi (O141): har xabar köpi bilan bir marta va
// oxirgi mazmuni bilan ketadi.

func TestSQLite_OutboxCanceledMeanwhile(t *testing.T) {
	clk := &testClock{t: time.Now().UTC()} // xabar yozilgan vaqt dastur soatidan (posting), ijarasi şu bilan solişturiladi
	runOutboxCanceledMeanwhile(t, testServerSQLiteReg(t, outboxSchema(t), clk.now, nil), clk)
}

func TestIntegration_OutboxCanceledMeanwhile(t *testing.T) {
	clk := &testClock{t: time.Now().UTC()} // xabar yozilgan vaqt dastur soatidan (posting), ijarasi şu bilan solişturiladi
	runOutboxCanceledMeanwhile(t, testServerPostgresReg(t, outboxSchema(t), clk.now, nil), clk)
}

func runOutboxCanceledMeanwhile(t *testing.T, ts *httptest.Server, clk *testClock) {
	base := ts.URL + "/api/v1"
	var mu sync.Mutex
	var got []string              // yetib borgan sarlavhalar, tartibi bilan
	on := map[string]func() int{} // sarlavha -> xabar yölda ekan bajariladigan iş va javob kodi
	call := func(method, path string, body any) map[string]any {
		t.Helper()
		code, b := callCtx(context.Background(), method, base+path, body)
		if code >= 300 {
			t.Errorf("%s %s: %d %v", method, path, code, b)
		}
		return b
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Title string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		mu.Lock()
		got = append(got, in.Title)
		f := on[in.Title]
		delete(on, in.Title)
		mu.Unlock()
		if f != nil {
			w.WriteHeader(f())
		}
	}))
	defer srv.Close()
	call("PUT", "/outbox/endpoints/soliq", map[string]any{"url": srv.URL})

	header := func(title string) map[string]any {
		return map[string]any{"header": map[string]any{"title": title, "amount": "1.00"}, "sections": map[string]any{}}
	}
	post := func(id string) {
		call("POST", "/documents/Invoice/"+id+"/post", map[string]any{"period": "2026-12-07T10:00:00Z"})
	}
	create := func(title string) string {
		id := call("POST", "/documents/Invoice", header(title))["id"].(string)
		post(id)
		clk.add(time.Second) // navbat tartibi
		return id
	}
	unpost := func(id string) { call("POST", "/documents/Invoice/"+id+"/unpost", nil) }
	edit := func(id, title string) { call("PUT", "/documents/Invoice/"+id, header(title)) }
	message := func(id string) map[string]any {
		_, list := doJSONArray(t, "GET", base+"/outbox?recorder_id="+id, nil)
		return list[0] // yangisi birinçi
	}
	check := func(what string, want ...string) {
		t.Helper()
		for range 3 { // ijara muddati ham ötadi: keyinroq qayta ketmaydimi
			call("POST", "/outbox/deliver", map[string]any{})
			clk.add(time.Hour)
		}
		mu.Lock()
		defer mu.Unlock()
		if !slices.Equal(got, want) {
			t.Errorf("%s: yuborilgani %v, kutilgan %v", what, got, want)
		}
		got = nil
	}

	// Navbati kelmagan xabar bekor qilindi - yuborilmaydi; boşqasi tuzatilib qayta ötkazildi - tuzatilgani ketadi.
	a, b, c := create("a1"), create("b1"), create("c1")
	on["a1"] = func() int {
		unpost(b)
		unpost(c)
		edit(c, "c2")
		post(c)
		return 200
	}
	check("navbatda", "a1", "c2")
	if m := message(b); m["status"] != "canceled" {
		t.Errorf("bekor qilingan xabar: %v", m)
	}
	if m := message(a); m["status"] != "sent" {
		t.Errorf("birinçi xabar: %v", m)
	}

	// Yölda ekan bekor qilindi va "Qayta yuborish" bosildi: birinçi nusxasi yetib bordi, ikkinçisi ketmaydi.
	d := create("d1")
	on["d1"] = func() int {
		unpost(d)
		call("POST", fmt.Sprintf("/outbox/%v/retry", message(d)["id"]), nil)
		return 200
	}
	check("qölda qayta yuboriş", "d1")
	if m := message(d); m["status"] != "sent" {
		t.Errorf("qölda qayta yuboriş: %v", m)
	}

	// Yölda ekan bekor qilindi, uriniş esa yiqildi (400). Ijarasi tugamasidan tuzatib qayta ötkazilsa yangi mazmun ketadi.
	e := create("e1")
	on["e1"] = func() int { unpost(e); return 400 }
	call("POST", "/outbox/deliver", map[string]any{})
	edit(e, "e2")
	post(e)
	check("rad etilgaç tuzatildi", "e1", "e2")

	// Yölda ekan tuzatib qayta ötkazildi: yiqilsa tuzatilgani ketadi, yetib borgan bölsa yozuvda haqiqatan ketgani turadi.
	for title, code := range map[string]int{"f": 503, "g": 200} {
		id := create(title + "1")
		on[title+"1"] = func() int {
			unpost(id)
			edit(id, title+"2")
			post(id)
			return code
		}
		want := []string{title + "1", title + "2"}
		if code == 200 {
			want = want[:1]
		}
		check(title, want...)
		if m := message(id); m["status"] != "sent" || !strings.Contains(m["body"].(string), want[len(want)-1]) {
			t.Errorf("%s yozuvi: %v, kutilgan matn %s", title, m, want[len(want)-1])
		}
	}
}
