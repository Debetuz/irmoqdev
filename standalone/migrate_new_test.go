package standalone

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// Yangi obyekt (registr, topshiriq) qo'shilganda — mavjud baza yangi jadvallar bilan moslashadi (2026-10-02), eski ma'lumot saqlanadi.
func TestRun_NewRegisterAndTaskAdded_Migrates(t *testing.T) {
	dbPath := filepath.Join(testutil.TempDir(t), "app.db")
	cat := "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 100\n"
	base, stop := startApp(t, fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte(cat)}}, dbPath)
	resp, err := http.Post(base+"/api/v1/catalogs/Items", "application/json", strings.NewReader(`{"title":"Noutbuk"}`))
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST: %v %v", resp, err)
	}
	resp.Body.Close()
	if err := stop(); err != nil {
		t.Fatal(err)
	}

	bigger := fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(cat)},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
			"lock_order: [item]\ntotals:\n  enabled: true\nresources:\n  - name: quantity\n    type: decimal\n    precision: 18\n    scale: 3\n")},
		"tasks/todo.yaml": &fstest.MapFile{Data: []byte("kind: task\nname: Todo\nheader:\n  - name: title\n    type: string\n    length: 50\n")},
	}
	var logs []string
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, bigger, Options{Addr: "127.0.0.1:0", DBPath: dbPath, Ready: func(a string) { ready <- a },
			Logf: func(f string, a ...any) { logs = append(logs, strings.TrimSpace(f)) }})
	}()
	var base2 string
	select {
	case a := <-ready:
		base2 = "http://" + a
	case err := <-done:
		t.Fatalf("yangi registr/topshiriq bilan ishga tushish rad etildi: %v", err)
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("Run tayyor bo'lmadi")
	}
	defer func() { cancel(); <-done }()

	get := func(path string) (int, string) {
		r, err := http.Get(base2 + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	if code, body := get("/api/v1/catalogs/Items"); code != 200 || !strings.Contains(body, "Noutbuk") {
		t.Errorf("eski ma'lumot: %d %s", code, body)
	}
	if code, body := get("/api/v1/registers/Stock"); code != 200 || strings.TrimSpace(body) != "[]" {
		t.Errorf("yangi registr: %d %s", code, body)
	}
	if code, body := get("/api/v1/tasks/Todo"); code != 200 || strings.TrimSpace(body) != "[]" {
		t.Errorf("yangi topshiriq: %d %s", code, body)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "moslashtirildi") {
		t.Errorf("migratsiya log'i kutilgandi: %v", logs)
	}
}
