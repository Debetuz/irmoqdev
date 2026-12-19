package standalone

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Qatlam yuklanmagan holatda -allow-destructive mijoz qatlami qöşgan ustunlarni öçirmasligi kerak (2026-12-19).
func TestRun_LayerFallback_IgnoresAllowDestructive(t *testing.T) {
	dir := testutil.TempDir(t)
	dbPath := filepath.Join(dir, "app.db")
	base, stop := startApp(t, itemsSchema(false), dbPath)
	layered := "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 100\n  - name: code\n    type: string\n    length: 20\n"
	body, _ := json.Marshal(map[string]string{"content": layered})
	if code, m := doReq(t, http.MethodPut, base+"/api/v1/configurator/file?path=catalogs/items.yaml", string(body)); code != http.StatusOK {
		t.Fatalf("faylni yozish: %d %v", code, m)
	}
	if code, m := doReq(t, http.MethodPost, base+"/api/v1/configurator/reload", ""); code != http.StatusOK {
		t.Fatalf("reload: %d %v", code, m)
	}
	if code, m := doReq(t, http.MethodPost, base+"/api/v1/catalogs/Items", `{"title":"Noutbuk","code":"N1"}`); code != http.StatusCreated {
		t.Fatalf("yozish: %d %v", code, m)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}

	// Qatlam buziladi: dastur asos sxema bilan ochiladi.
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := eng.PutConfigLayerFile(context.Background(), storage.ConfigLayerFile{Path: "catalogs/items.yaml", Content: []byte("kind: catalog\nname: Items\nattributes: [{name: x, type: nonsense}]\n")}); err != nil {
		t.Fatal(err)
	}
	_ = eng.Close()

	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	var logs []string
	go func() {
		done <- Run(ctx, itemsSchema(false), Options{Addr: "127.0.0.1:0", DBPath: dbPath, AllowDestructive: true,
			Ready: func(a string) { ready <- a }, Logf: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }})
	}()
	select {
	case <-ready:
	case err := <-done:
		t.Fatalf("asos bilan ishga tushishi kerak edi: %v", err)
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("tayyor bo'lmadi")
	}
	cancel()
	<-done

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var code string
	if err := db.QueryRow("SELECT code FROM catalog_items WHERE title = 'Noutbuk'").Scan(&code); err != nil {
		t.Fatalf("qatlam qo'shgan ustun o'chirilgan: %v\nlog:\n%s", err, strings.Join(logs, "\n"))
	}
	if code != "N1" {
		t.Fatalf("code = %q", code)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "-allow-destructive e'tiborga olinmadi") {
		t.Errorf("ogohlantirish kutilgandi, log:\n%s", strings.Join(logs, "\n"))
	}
}
