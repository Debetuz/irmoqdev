package standalone

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Dastur oynasi qayta ötkaziş paytida yopilsa ham boşlangan jarayon tugatiladi (0.56.2): yarmida uzilsa bekor qilingan
// hujjatlar ötkazilmagan holda qolardi.
func TestRun_ShutdownWaitsForRepost(t *testing.T) {
	old := shutdownGrace
	shutdownGrace = 10 * time.Millisecond
	defer func() { shutdownGrace = old }()
	db := filepath.Join(testutil.TempDir(t), "savdo.db")
	url, stop := startApp(t, savdoFS(t), db)
	c := compatClient{t, url}
	compatScenario(c)
	cp, wh, item := c.list("/api/v1/catalogs/Counterparties")[0]["id"], c.list("/api/v1/catalogs/Warehouses")[0]["id"], c.list("/api/v1/catalogs/Items")[0]["id"]
	const n = 60
	for i := 0; i < n; i++ {
		p := c.do("POST", "/api/v1/documents/Purchase", map[string]any{"header": map[string]any{"supplier": cp, "warehouse": wh},
			"sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": "1", "price": "100.00", "amount": "100.00", "vat_rate": "0", "vat_amount": "0.00"}}}})["id"]
		c.do("POST", fmt.Sprintf("/api/v1/documents/Purchase/%v/post", p), map[string]any{"period": fmt.Sprintf("2026-12-01T10:%02d:00Z", i)})
	}
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		resp, err := http.Post(url+"/api/v1/repost", "application/json", bytes.NewReader([]byte(`{"from":"2026-11-01T00:00:00Z"}`)))
		if err == nil {
			_ = resp.Body.Close()
		}
	}()
	for i := 0; c.do("GET", "/api/v1/repost", nil)["running"] != true; i++ {
		if i > 2000 {
			t.Fatal("qayta ötkaziş boşlanmadi")
		}
	}
	if err := stop(); err != nil {
		t.Fatalf("yopiliş: %v", err)
	}
	<-ended
	eng, err := sqlite.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = eng.Close() }()
	var posted int
	if err := eng.DB().QueryRow("SELECT count(*) FROM document_purchase WHERE posted = 1").Scan(&posted); err != nil {
		t.Fatal(err)
	}
	if posted != n+1 {
		t.Errorf("ötkazilgan kirimlar = %d (kutilgan %d)", posted, n+1)
	}
	if q, _, _ := eng.Setting(context.Background(), "repost_queue"); q != "" {
		t.Errorf("navbat qoldi: %.80s", q)
	}
	if last, _, _ := eng.Setting(context.Background(), "repost_last"); !strings.Contains(last, `"done":true`) {
		t.Errorf("natija = %.200s", last)
	}
}
