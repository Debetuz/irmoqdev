package api

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Bazadagi ortiqça NOT NULL (2026-12-26): sxemada maydon ixtiyoriy, eski bazada ustun hali majburiy. Xato maydonni
// aytadi (`info.field`, required), kod va texnik matn avvalgidek.
func notNullReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	fs := errInfoFS()
	opt := func(name, old, new string) {
		t.Helper()
		s := string(fs[name].Data)
		if !strings.Contains(s, old) {
			t.Fatalf("%s: %q yöq", name, old)
		}
		fs[name].Data = []byte(strings.Replace(s, old, new, 1))
	}
	opt("documents/sale.yaml", "ref: Catalog.Places}", "ref: Catalog.Places, optional: true}")
	opt("documents/sale.yaml", "ref: Catalog.Items}", "ref: Catalog.Items, optional: true}")
	opt("catalogs/items.yaml", "values: [goods, service]}", "values: [goods, service], optional: true}")
	opt("roles/blind.yaml", "Sale: [secret]", "Sale: [place]")
	reg, err := metadata.LoadFS(fs, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

var notNullOld = map[string]string{"document_sale": "place", "document_sale_rows": "item", "catalog_items": "kind"}

func TestSQLite_ErrorInfoNotNull(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runErrorInfoNotNull(t, testServerSQLiteReg(t, notNullReg(t), nil, func(s *Server) {
		s.AuthPath = path
		db := s.Store.(interface{ DB() *sql.DB }).DB()
		// SQLite'da SET NOT NULL yöq: jadvallar hali böş, eski taʼrif bilan qayta yaratiladi (bolasi birinçi öçadi).
		stmts := map[string]string{}
		for table, col := range notNullOld {
			var ddl string
			if err := db.QueryRow("SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&ddl); err != nil {
				t.Fatal(err)
			}
			stmts[table] = strings.Replace(ddl, " "+col+" TEXT", " "+col+" TEXT NOT NULL", 1)
			if stmts[table] == ddl {
				t.Fatalf("%s.%s: %s", table, col, ddl)
			}
		}
		for _, table := range []string{"document_sale_rows", "document_sale", "catalog_items"} {
			if _, err := db.Exec("DROP TABLE " + table); err != nil {
				t.Fatal(err)
			}
		}
		for _, table := range []string{"catalog_items", "document_sale", "document_sale_rows"} {
			if _, err := db.Exec(stmts[table]); err != nil {
				t.Fatal(err)
			}
		}
	}))
}

func TestIntegration_ErrorInfoNotNull(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runErrorInfoNotNull(t, testServerPostgresReg(t, notNullReg(t), nil, func(s *Server) {
		s.AuthPath = path
		for table, col := range notNullOld {
			if _, err := s.Store.(interface{ DB() *sql.DB }).DB().Exec("ALTER TABLE " + table + " ALTER COLUMN " + col + " SET NOT NULL"); err != nil {
				t.Fatal(err)
			}
		}
	}))
}

func runErrorInfoNotNull(t *testing.T, ts *httptest.Server) {
	token := ""
	call := func(path string, body map[string]any) (int, map[string]any) {
		t.Helper()
		return rbacCall(t, "POST", ts.URL+"/api/v1/"+path, token, body)
	}
	field := func(what string, code int, b map[string]any, want map[string]any) {
		t.Helper()
		info, _ := b["info"].(map[string]any)
		f, _ := info["field"].(map[string]any)
		if code != http.StatusBadRequest || b["code"] != "invalid_request" {
			t.Errorf("%s: %d %v", what, code, b)
		}
		for _, k := range []string{"group", "object", "section", "field", "reason"} {
			if f[k] != want[k] {
				t.Errorf("%s: %s = %v, kutilgan %v (%v)", what, k, f[k], want[k], b)
			}
		}
	}
	code, place := call("catalogs/Places", map[string]any{"title": "Asosiy"})
	if code != http.StatusCreated {
		t.Fatal(place)
	}
	head := map[string]any{"place": place["id"], "secret": "x"}

	code, b := call("documents/Sale", map[string]any{"header": map[string]any{"secret": "x"}})
	field("sarlavha", code, b, map[string]any{"group": "documents", "object": "Sale", "field": "place", "reason": "required"})
	if msg, _ := b["error"].(string); !strings.Contains(msg, "place") {
		t.Errorf("texnik matn yöqoldi: %q", msg)
	}
	code, b = call("documents/Sale", map[string]any{"header": head, "sections": map[string]any{"rows": []map[string]any{{"quantity": "1"}}}})
	field("qator", code, b, map[string]any{"group": "documents", "object": "Sale", "section": "rows", "field": "item", "reason": "required"})
	code, b = call("catalogs/Items", map[string]any{"title": "Un"})
	field("maʼlumotnoma", code, b, map[string]any{"group": "catalogs", "object": "Items", "field": "kind", "reason": "required"})

	// Yaşirin maydon: nomi berilmaydi, restricted bölgani uçun interfeys texnik matnni ham körsatmaydi.
	const pw = "correct-horse-1"
	call("users", map[string]any{"name": "boss", "password": pw})
	token = rbacLogin(t, ts.URL, "boss", pw)
	if code, b := call("users", map[string]any{"name": "blind", "password": pw, "roles": []string{"Blind"}}); code != http.StatusCreated {
		t.Fatal(b)
	}
	token = rbacLogin(t, ts.URL, "blind", pw)
	code, b = call("documents/Sale", map[string]any{"header": map[string]any{"secret": "x"}})
	field("yaşirin maydon", code, b, map[string]any{"group": "documents", "object": "Sale", "reason": "required"})
	if info, _ := b["info"].(map[string]any); info["restricted"] != true {
		t.Errorf("restricted kutilgandi: %v", b)
	}
}
