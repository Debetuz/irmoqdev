package api

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// B69: rasm maydoni va formatlangan matn (ikkala backend).

func imageSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{"catalogs/goods.yaml": &fstest.MapFile{Data: []byte(`kind: catalog
name: Goods
attributes:
  - {name: title, type: string, length: 50}
  - {name: photo, type: string, format: image, optional: true}
  - {name: about, type: string, format: richtext, optional: true}
`)}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_ImageAndRichText(t *testing.T) {
	runImageAndRichText(t, testServerSQLiteReg(t, imageSchema(t), nil, nil))
}

func TestIntegration_ImageAndRichText(t *testing.T) {
	runImageAndRichText(t, testServerPostgresReg(t, imageSchema(t), nil, nil))
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func runImageAndRichText(t *testing.T, ts *httptest.Server) {
	upload := func(data []byte) (int, map[string]any) {
		t.Helper()
		code, body := rawCall(t, http.MethodPost, ts.URL+"/api/v1/images", "image/png", data)
		m := map[string]any{}
		_ = jsonUnmarshal(body, &m)
		return code, m
	}
	png := pngBytes(t)
	code, b := upload(png)
	if code != http.StatusCreated {
		t.Fatalf("yuklash: %d %v", code, b)
	}
	id := b["id"].(string)
	resp, err := http.Get(ts.URL + "/api/v1/images/" + id)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" || resp.Header.Get("X-Content-Type-Options") != "nosniff" || !bytes.Equal(got, png) {
		t.Fatalf("olish: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	// SVG (skript bo'lishi mumkin) va oddiy fayl rad etiladi.
	for _, bad := range [][]byte{[]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), []byte("oddiy matn")} {
		if code, _ := upload(bad); code != http.StatusBadRequest {
			t.Fatalf("rasm emas - 400 kutilgan: %d", code)
		}
	}
	if resp, _ := http.Get(ts.URL + "/api/v1/images/00000000-0000-7000-8000-000000000000"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("yo'q rasm: %d", resp.StatusCode)
	}

	cat := ts.URL + "/api/v1/catalogs/Goods"
	rich := `<p>Yangi <b>tovar</b><script>alert(1)</script> <a href="javascript:alert(1)">x</a> <a href="https://e.uz" onclick="y()">sayt</a><img src=x onerror=z()></p> 2 < 3`
	resp2, body := doJSON(t, http.MethodPost, cat, map[string]any{"title": "Daftar", "photo": id, "about": rich})
	if resp2.StatusCode != http.StatusCreated {
		t.Fatalf("yaratish: %d %v", resp2.StatusCode, body)
	}
	_, item := doJSON(t, http.MethodGet, cat+"/"+body["id"].(string), nil)
	about := item["about"].(string)
	want := `<p>Yangi <b>tovar</b> <a>x</a> <a href="https://e.uz">sayt</a></p> 2 &lt; 3`
	if item["photo"] != id || about != want {
		t.Fatalf("saqlangan:\n%q\nkutilgan:\n%q", about, want)
	}
	if resp, b := doJSON(t, http.MethodPost, cat, map[string]any{"title": "X", "photo": "../etc"}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("noto'g'ri rasm identifikatori: %d %v", resp.StatusCode, b)
	}
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if !strings.Contains(jsonText(meta["catalogs"]), "richtext") {
		t.Fatal("/metadata da format yo'q")
	}
}

func TestSanitizeRichText(t *testing.T) {
	for in, want := range map[string]string{
		`<b onclick="x">a</b>`:                        `<b>a</b>`,
		`<STYLE>p{}</STYLE><i>k</i>`:                  `<i>k</i>`,
		`<!-- izoh --><u>u</u>`:                       `<u>u</u>`,
		`<a href='mailto:a@b.uz'>m</a>`:               `<a href="mailto:a@b.uz">m</a>`,
		`<a href=" JAVASCRIPT:alert(1)">j</a>`:        `<a>j</a>`,
		`<ul><li>1</li><li>2</li></ul>`:               `<ul><li>1</li><li>2</li></ul>`,
		`a<br/>b`:                                     `a<br>b`,
		`<iframe src="x"></iframe>matn`:               `matn`,
		`<div><span style="color:red">s</span></div>`: `<div>s</div>`,
	} {
		if got := sanitizeRichText(in); got != want {
			t.Errorf("%q -> %q, kutilgan %q", in, got, want)
		}
	}
}

func TestFieldFormatValidation(t *testing.T) {
	load := func(field string) error {
		_, err := metadata.LoadFS(fstest.MapFS{"catalogs/x.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: X\nattributes:\n  - {name: title, type: string, length: 10}\n  - " + field + "\n")}}, ".")
		return err
	}
	for field, want := range map[string]string{
		"{name: p, type: int, format: image}":                        "faqat type: string",
		"{name: p, type: string, format: video}":                     "noma'lum",
		"{name: p, type: string, length: 10, format: image}":         "kamida 36",
		"{name: p, type: string, format: richtext, multiline: true}": "birga",
	} {
		if err := load(field); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", field, err)
		}
	}
	if err := load("{name: p, type: string, format: image}"); err != nil {
		t.Errorf("to'g'ri rasm maydoni: %v", err)
	}
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }
