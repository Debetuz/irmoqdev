package api

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Ommaviy yuboriş (0.30): /stop (reklama bormaydi, xizmat xabari boradi), bloklagan chat, bog'lanmagan qabul
// qiluvçi, takrorlar, fayl bir marta yuklanadi (keyin file_id), kechiktirilgan yuboriş va bekor qiliş, holat.
func TestSQLite_TelegramBroadcast(t *testing.T) {
	fs := fstest.MapFS{}
	maps.Copy(fs, tgFS)
	fs["processors/promo.yaml"] = &fstest.MapFile{Data: []byte(`kind: processor
name: Promo
params:
  - {name: kind, type: string, length: 10}
  - {name: text, type: string, length: 100}
  - {name: file, type: bool}
script_inline: |
  ids := []
  for r in query.run("SELECT c.id FROM Catalog.Contacts AS c", {}) { ids = append(ids, r) }
  spec := {to: ids, text: params.text, kind: params.kind}
  if params.file { spec.file = {name: "narx.pdf", bytes: bytes("PDFDATA")} }
  log("id=" + telegram.broadcast("clients", spec))
`)}
	reg, err := metadata.LoadFS(fs, ".")
	if err != nil {
		t.Fatal(err)
	}
	fake := newTGFake(t)
	var srv *Server
	ts := testServerSQLiteReg(t, reg, time.Now, func(s *Server) {
		s.TelegramAPI = fake.srv.URL
		srv = s
	})
	base := ts.URL + "/api/v1"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if resp, b := doJSON(t, http.MethodPut, base+"/telegram/bots/clients", map[string]any{"token": "CLIENTS"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("token: %v", b)
	}
	srv.StartTelegram(ctx)

	// A, B, C bog'langan (701, 702, 703), D - bog'lanmagan. C reklamadan çiqadi, B botni bloklaydi.
	ids := map[string]string{}
	for i, n := range []string{"A", "B", "C", "D"} {
		_, c := doJSON(t, http.MethodPost, base+"/catalogs/Contacts", map[string]any{"title": "Mijoz " + n})
		ids[n] = c["id"].(string)
		if n == "D" {
			continue
		}
		_, lc := doJSON(t, http.MethodPost, base+"/telegram/link-code", map[string]any{"bot": "clients", "target": ids[n]})
		chat := int64(701 + i)
		fake.push("CLIENTS", tgMsg(chat, "/start "+lc["code"].(string)))
		fake.waitSent(t, fmt.Sprint(chat), "Mijoz "+n)
	}
	fake.push("CLIENTS", tgMsg(703, "/stop"))
	waitFor(t, func() bool {
		_, l := doJSONArray(t, http.MethodGet, base+"/telegram/links", nil)
		return strings.Contains(fmt.Sprint(l), "opt_out:true")
	})
	fake.mu.Lock()
	fake.block["702"] = true
	fake.mu.Unlock()

	run := func(kind, text string, file bool) string {
		t.Helper()
		resp, out := doJSON(t, http.MethodPost, base+"/processors/Promo/run", map[string]any{"params": map[string]any{"kind": kind, "text": text, "file": file}})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("promo: %d %v", resp.StatusCode, out)
		}
		for _, l := range out["log"].([]any) {
			if s, ok := strings.CutPrefix(l.(string), "id="); ok {
				return s
			}
		}
		t.Fatalf("id yo'q: %v", out["log"])
		return ""
	}
	status := func(id string) (map[string]any, map[string]any) {
		t.Helper()
		resp, b := doJSON(t, http.MethodGet, base+"/telegram/broadcasts/"+id, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status: %v", b)
		}
		return b["broadcast"].(map[string]any), b["stats"].(map[string]any)
	}
	settled := func(id string) (map[string]any, map[string]any) {
		t.Helper()
		var rec, st map[string]any
		waitFor(t, func() bool { rec, st = status(id); return st["pending"].(float64) == 0 })
		return rec, st
	}

	// Reklama: A ga boradi, B - 403 (bloklagan), C - /stop (rejada o'tkazib yuboriladi), D - chat yo'q.
	adID := run("ad", "Aksiya", false)
	fake.waitSent(t, "701", "Aksiya")
	rec, st := settled(adID)
	if rec["targets"].(float64) != 4 || rec["queued"].(float64) != 2 || rec["skipped_opt_out"].(float64) != 1 || rec["no_chat"].(float64) != 1 {
		t.Errorf("reklama yozuvi: %v", rec)
	}
	if st["sent"].(float64) != 1 || st["blocked"].(float64) != 1 {
		t.Errorf("reklama holati: %v", st)
	}

	// Xizmat xabari fayl bilan: C ga ham boradi (/stop faqat reklamaga), B endi rejada bloklangan; fayl bir marta yuklanadi.
	svcID := run("service", "Tolov eslatmasi", true)
	fake.waitSent(t, "701", "Tolov eslatmasi")
	fake.waitSent(t, "703", "Tolov eslatmasi")
	rec, st = settled(svcID)
	if rec["queued"].(float64) != 2 || rec["skipped_blocked"].(float64) != 1 || st["sent"].(float64) != 2 {
		t.Errorf("xizmat: %v %v", rec, st)
	}
	fake.mu.Lock()
	uploads, reused := 0, 0
	for _, m := range fake.sent {
		if m["_method"] == "sendDocument" {
			if m["document"] == "DOC1" {
				reused++
			} else if m["document"] == "narx.pdf" {
				uploads++
			}
		}
	}
	fake.mu.Unlock()
	if uploads != 1 || reused != 1 {
		t.Errorf("fayl: yuklash %d, qayta ishlatish %d (1 va 1 kutilgan)", uploads, reused)
	}

	// Kechiktirilgan (administrator, skriptsiz) - bekor qilinadi, hech narsa ketmaydi.
	resp, b := doJSON(t, http.MethodPost, base+"/telegram/broadcasts", map[string]any{"bot": "clients", "text": "Ertaga", "kind": "service",
		"to": "all", "at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)})
	if resp.StatusCode != http.StatusCreated || b["queued"].(float64) != 2 {
		t.Fatalf("yaratiş: %d %v", resp.StatusCode, b)
	}
	lateID := b["id"].(string)
	if resp, b := doJSON(t, http.MethodPost, base+"/telegram/broadcasts/"+lateID+"/cancel", nil); resp.StatusCode != http.StatusOK || b["affected"].(float64) != 2 {
		t.Fatalf("bekor: %v", b)
	}
	rec, st = status(lateID)
	if rec["canceled"] != true || st["canceled"].(float64) != 2 || st["pending"].(float64) != 0 {
		t.Errorf("bekor qilingan: %v %v", rec, st)
	}
	// Noto'g'ri so'rovlar.
	if resp, _ := doJSON(t, http.MethodPost, base+"/telegram/broadcasts", map[string]any{"bot": "clients", "text": "x", "kind": "spam", "to": "all"}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri kind: %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodPost, base+"/telegram/broadcasts", map[string]any{"bot": "nope", "text": "x", "to": "all"}); resp.StatusCode == http.StatusCreated {
		t.Errorf("noma'lum bot qabul qilindi")
	}
	_, list := doJSONArray(t, http.MethodGet, base+"/telegram/broadcasts", nil)
	if n := len(list); n != 3 {
		t.Errorf("ro'yxat: %d", n)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("shart bajarilmadi (10 s)")
}
