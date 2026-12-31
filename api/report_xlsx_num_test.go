package api

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Millionlik butun son faylga son bölib tuşadi ("1.234567e+06" matni emas); fonda tayyorlangan faylning xatosi ham
// qaysi katak uzun ekanini aytadi.
func TestSQLite_ReportXLSXBigNumbers(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/counters.yaml": rvFile("kind: catalog\nname: Counters\nattributes:\n  - {name: title, type: string}\n  - {name: n, type: int64}\n  - {name: small, type: int}\n"),
		"reports/counters.yaml":  rvFile("kind: report\nname: Counters\nquery: |\n  SELECT c.title AS title, c.n AS n, c.small AS small, c.small * 2 AS twice FROM Catalog.Counters AS c\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, fixedNow, nil)
	add := func(title string, n any) {
		t.Helper()
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Counters", map[string]any{"title": title, "n": n, "small": 1234567}); resp.StatusCode != http.StatusCreated {
			t.Fatalf("yozuv: %d %v", resp.StatusCode, b)
		}
	}
	add("a", 123456789012)
	resp, err := http.Get(ts.URL + "/api/v1/reports/Counters?format=xlsx&lang=ru")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	f, err := zr.Open("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	sheet, _ := io.ReadAll(f)
	for _, want := range []string{"<v>123456789012</v>", "<v>1234567</v>", "<v>2469134</v>"} {
		if !strings.Contains(string(sheet), want) {
			t.Errorf("varaqda %s yöq: %s", want, sheet)
		}
	}

	add(strings.Repeat("a", 32768), 1)
	resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/reports/Counters/export?lang=ru", nil)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("eksport: %d %v", resp.StatusCode, b)
	}
	for i := 0; i < 100; i++ {
		_, j := doJSON(t, http.MethodGet, ts.URL+"/api/v1/background/"+b["job"].(string), nil)
		if j["state"] == "running" {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		info, _ := j["info"].(map[string]any)
		cell, _ := info["cell"].(map[string]any)
		if j["state"] != "failed" || j["code"] != "cell_too_long" || cell["column"] != "title" {
			t.Errorf("fon xatosi: %v", j)
		}
		return
	}
	t.Fatal("eksport tugamadi")
}
