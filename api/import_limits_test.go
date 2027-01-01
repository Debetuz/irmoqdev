package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// Bir neça KB li fayl server xotirasini töldirmaydi: fayl tayyorlaş manzili hamma kirgan foydalanuvçiga oçiq (O130).
func TestSQLite_ImportParse_TooLarge(t *testing.T) {
	ts := testServerSQLiteReg(t, outboxSchema(t), nil, nil)
	for name, c := range map[string]struct {
		body string
		want int
	}{
		"keng qator":   {strings.Repeat(",", 10_000) + "a\n" + strings.Repeat("b\n", 10_000), http.StatusRequestEntityTooLarge},
		"köp qator":    {strings.Repeat("b\n", importMaxRows+1), http.StatusRequestEntityTooLarge},
		"katta fayl":   {strings.Repeat("b", importMaxBytes+1), http.StatusRequestEntityTooLarge},
		"oddiy":        {"nomi;narx\nOlma;5\n", http.StatusOK},
		"böş ustunlar": {"nomi" + strings.Repeat(",", 10_000) + "\n" + strings.Repeat("b\n", 10_000), http.StatusOK},
	} {
		resp, err := http.Post(ts.URL+"/api/v1/import/parse", "application/octet-stream", strings.NewReader(c.body))
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		err = json.NewDecoder(resp.Body).Decode(&m)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != c.want || c.want != http.StatusOK && m["code"] != "file_too_large" {
			t.Errorf("%s: %d %v", name, resp.StatusCode, m["code"])
		}
	}
}
