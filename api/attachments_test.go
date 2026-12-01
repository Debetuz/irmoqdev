package api

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
)

// B29 (2026-12-01): ilova fayllar - yuklash, ro'yxat, yuklab olish, o'chirish, chegaralar.

func TestSQLite_Attachments(t *testing.T)      { runAttachments(t, testServerSQLiteDemo(t, nil)) }
func TestIntegration_Attachments(t *testing.T) { runAttachments(t, testServerPostgresDemo(t, nil)) }

func uploadFile(t *testing.T, url, name, ct string, data []byte) (*http.Response, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="file"; filename="`+name+`"`)
	h.Set("Content-Type", ct)
	pw, _ := mw.CreatePart(h)
	_, _ = pw.Write(data)
	_ = mw.Close()
	resp, err := http.Post(url, mw.FormDataContentType(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp, out
}

func runAttachments(t *testing.T, ts *httptest.Server) {
	_, u1 := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	_, u2 := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "kg"})
	base := ts.URL + "/api/v1/catalogs/Units/" + u1["id"].(string) + "/attachments"

	resp, a := uploadFile(t, base, `C:\tmp\Шартнома №1.pdf`, "application/pdf", []byte("%PDF-1.4 test"))
	if resp.StatusCode != http.StatusCreated || a["file_name"] != "Шартнома №1.pdf" || a["size"] != float64(13) || a["content_type"] != "application/pdf" {
		t.Fatalf("yuklash: %d %v", resp.StatusCode, a)
	}
	aid := a["id"].(string)
	_, b := uploadFile(t, base, "page.html", "text/html", []byte("<script>alert(1)</script>"))
	htmlID := b["id"].(string)

	_, list := doJSONArray(t, http.MethodGet, base, nil)
	if len(list) != 2 || list[0]["file_name"] != "Шартнома №1.pdf" {
		t.Fatalf("ro'yxat: %v", list)
	}

	get := func(url string) (*http.Response, []byte) {
		t.Helper()
		r, err := http.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		body, _ := io.ReadAll(r.Body)
		return r, body
	}
	r, body := get(base + "/" + aid + "?inline=1")
	if r.StatusCode != 200 || string(body) != "%PDF-1.4 test" || r.Header.Get("Content-Type") != "application/pdf" ||
		!strings.HasPrefix(r.Header.Get("Content-Disposition"), "inline;") || r.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("PDF yuklab olish: %d %v %q", r.StatusCode, r.Header, body)
	}
	// HTML hech qachon sahifa sifatida berilmaydi.
	r, _ = get(base + "/" + htmlID + "?inline=1")
	if r.Header.Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(r.Header.Get("Content-Disposition"), "attachment;") ||
		!strings.Contains(r.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("HTML sarlavhalari: %v", r.Header)
	}
	// Boshqa obyekt yo'li orqali o'qib bo'lmaydi; mavjud bo'lmagan obyekt - 404.
	other := ts.URL + "/api/v1/catalogs/Units/" + u2["id"].(string) + "/attachments"
	if r, _ := get(other + "/" + aid); r.StatusCode != http.StatusNotFound {
		t.Fatalf("boshqa obyekt orqali: %d", r.StatusCode)
	}
	if r, _ := get(ts.URL + "/api/v1/catalogs/Units/00000000-0000-7000-8000-000000000000/attachments"); r.StatusCode != http.StatusNotFound {
		t.Fatalf("yo'q obyekt: %d", r.StatusCode)
	}
	// Juda katta fayl - 413, hech narsa yozilmaydi.
	if resp, _ := uploadFile(t, base, "big.bin", "application/octet-stream", make([]byte, maxAttachmentSize+1)); resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("katta fayl: %d", resp.StatusCode)
	}
	// O'chirish.
	if resp, _ := doJSON(t, http.MethodDelete, base+"/"+htmlID, nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("o'chirish: %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodDelete, base+"/"+htmlID, nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("takroriy o'chirish: %d", resp.StatusCode)
	}
	if _, list = doJSONArray(t, http.MethodGet, base, nil); len(list) != 1 {
		t.Fatalf("o'chirishdan keyin: %v", list)
	}
	// Obyekt savat orqali jismoniy o'chirilsa - fayllari ham.
	doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units/"+u1["id"].(string)+"/deletion-mark", map[string]any{"deleted": true})
	if resp, out := doJSON(t, http.MethodPost, ts.URL+"/api/v1/trash/delete", map[string]any{"items": []map[string]any{{"kind": "catalog", "name": "Units", "id": u1["id"]}}}); resp.StatusCode != 200 || len(out["deleted"].([]any)) != 1 {
		t.Fatalf("savat: %d %v", resp.StatusCode, out)
	}
	_, u3 := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "m"})
	if r, _ := get(ts.URL + "/api/v1/catalogs/Units/" + u3["id"].(string) + "/attachments/" + aid); r.StatusCode != http.StatusNotFound {
		t.Fatalf("o'chirilgan obyekt fayli qolib ketdi: %d", r.StatusCode)
	}

	// Hujjatga ham biriktiriladi.
	_, wh := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Counterparties", map[string]any{"title": "T", "tin": "100000001"})
	_, doc := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt", map[string]any{"header": map[string]any{"supplier": wh["id"]}, "sections": map[string]any{"rows": []map[string]any{}}})
	if id, ok := doc["id"].(string); ok {
		if resp, _ := uploadFile(t, ts.URL+"/api/v1/documents/Receipt/"+id+"/attachments", "nakladnaya.png", "image/png", []byte{0x89, 'P', 'N', 'G'}); resp.StatusCode != http.StatusCreated {
			t.Fatalf("hujjatga: %d", resp.StatusCode)
		}
	} else {
		t.Fatalf("Receipt yaratilmadi: %v", doc)
	}
}

func TestCleanFileName(t *testing.T) {
	for in, want := range map[string]string{
		`C:\a\b\hisob.xlsx`: "hisob.xlsx", "../../etc/passwd": "passwd", "a<b>.txt": "a_b_.txt", "": "fayl", "..": "fayl", " x\x00y.doc ": "x_y.doc",
	} {
		if got := cleanFileName(in); got != want {
			t.Errorf("cleanFileName(%q) = %q, kutilgan %q", in, got, want)
		}
	}
}
