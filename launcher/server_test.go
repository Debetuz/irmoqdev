package launcher

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

func testServer(t *testing.T) (*httptest.Server, *Store, *Manager) {
	t.Helper()
	store := NewStore(filepath.Join(testutil.TempDir(t), "launcher.json"))
	mgr := &Manager{procs: map[string]*exec.Cmd{}, logs: map[string]*LogBuffer{}, IrmoqAPIPath: irmoqapiTestBinary(t)}
	ts := httptest.NewServer(NewServer(store, mgr).Routes())
	t.Cleanup(ts.Close)
	return ts, store, mgr
}

func doJSON(t *testing.T, method, url string, body any) (*http.Response, map[string]any) {
	t.Helper()
	var m map[string]any
	doRequest(t, method, url, body, &m)
	return lastResp, m
}

func doJSONArr(t *testing.T, method, url string) (*http.Response, []map[string]any) {
	t.Helper()
	var a []map[string]any
	doRequest(t, method, url, nil, &a)
	return lastResp, a
}

// lastResp — doRequest'ning javob obyektini alohida qaytarish o'rniga
// (bir nechta natija turi kerakligi sababli) oddiy paket-darajasidagi
// o'zgaruvchida saqlaydi. Testlar ketma-ket (parallel emas) ishlaydi.
var lastResp *http.Response

func doRequest(t *testing.T, method, url string, body any, out any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("so'rov yaratilmadi: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("so'rov: %v", err)
	}
	lastResp = resp
	data, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("javob o'qilmadi: %v", err)
	}
	if len(data) == 0 {
		return
	}
	if err := json.Unmarshal(data, out); err != nil {
		t.Fatalf("javob JSON emas (%s): %v", data, err)
	}
}

func TestServer_IndexAndAsset(t *testing.T) {
	ts, _, _ := testServer(t)
	resp, err := http.Get(ts.URL + "/")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /: %v, %v", err, resp)
	}
	if resp.Header.Get("Content-Security-Policy") != "frame-ancestors 'self'" || resp.Header.Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Errorf("boşqa sayt içiga joylaştiriladi: %v", resp.Header)
	}
	resp, err = http.Get(ts.URL + "/ui/app.js")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /ui/app.js: %v, %v", err, resp)
	}
}

func TestServer_AddListStartStopRemove(t *testing.T) {
	ts, _, _ := testServer(t)
	dir := filepath.Join("..", "cmd", "irmoqdemo", "schema")

	resp, added := doJSON(t, http.MethodPost, ts.URL+"/api/bases", map[string]any{
		"name": "Demo", "schema_dir": dir, "backend": "sqlite",
		"db": filepath.Join(testutil.TempDir(t), "irmoq.db"), "addr": "127.0.0.1:18097",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/bases: %d %v", resp.StatusCode, added)
	}
	id := added["id"].(string)

	resp, list := doJSONArr(t, http.MethodGet, ts.URL+"/api/bases")
	if resp.StatusCode != http.StatusOK || len(list) != 1 || list[0]["running"] != false {
		t.Fatalf("GET /api/bases: %d %v", resp.StatusCode, list)
	}

	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/bases/"+id+"/start", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("start: %d", resp.StatusCode)
	}
	t.Cleanup(func() { doJSON(t, http.MethodPost, ts.URL+"/api/bases/"+id+"/stop", nil) })

	_, list = doJSONArr(t, http.MethodGet, ts.URL+"/api/bases")
	if list[0]["running"] != true || list[0]["tracked_by_me"] != true {
		t.Fatalf("start'dan keyin running/tracked_by_me true bo'lishi kerak edi: %v", list[0])
	}

	// Ishlab turgan bazani o'chirishga urinish — 409.
	resp, _ = doJSON(t, http.MethodDelete, ts.URL+"/api/bases/"+id, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("ishlab turgan bazani o'chirish: 409 kutilgandi, %d", resp.StatusCode)
	}

	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/bases/"+id+"/stop", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stop: %d", resp.StatusCode)
	}
	resp, _ = doJSON(t, http.MethodDelete, ts.URL+"/api/bases/"+id, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("to'xtatilgandan keyin o'chirish: %d", resp.StatusCode)
	}
	_, list = doJSONArr(t, http.MethodGet, ts.URL+"/api/bases")
	if len(list) != 0 {
		t.Errorf("o'chirilgandan keyin ro'yxat bo'sh bo'lishi kerak edi: %v", list)
	}
}

func TestServer_AddValidationError(t *testing.T) {
	ts, _, _ := testServer(t)
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/bases", map[string]any{"name": ""})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bo'sh nom: 400 kutilgandi, %d %v", resp.StatusCode, body)
	}
}

func TestServer_Update(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(filepath.Join(dir, "list.json"))
	mgr := NewManager()
	srv := NewServer(store, mgr)
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	// Qo'shish
	resp, _ := http.Post(ts.URL+"/api/bases", "application/json", strings.NewReader(`{"name": "Eski", "schema_dir": ".", "db": "1.db", "addr": "127.0.0.1:8080"}`))
	var b1 Base
	json.NewDecoder(resp.Body).Decode(&b1)
	resp.Body.Close()

	// Tahrirlash
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/bases/"+b1.ID, strings.NewReader(`{"name": "Yangi", "schema_dir": ".", "db": "2.db", "addr": "127.0.0.1:8081"}`))
	req.Header.Set("Content-Type", "application/json")
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("kutilmagan xato: %v", err)
	}
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("kutilmagan status: %d", resp2.StatusCode)
	}

	var updated Base
	json.NewDecoder(resp2.Body).Decode(&updated)
	if updated.Name != "Yangi" || updated.DB != "2.db" {
		t.Errorf("kutilmagan yangilangan qiymatlar: %+v", updated)
	}

	// Yana Get orqali tekshiramiz
	saved, _ := store.Get(b1.ID)
	if saved.Name != "Yangi" || saved.DB != "2.db" {
		t.Errorf("DB'da saqlanmagan: %+v", saved)
	}
}
