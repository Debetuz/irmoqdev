package standalone

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// Tekşiruv M6 (2026-12-20): registr rekviziti yoki resursi (konstanta, topşiriq maydoni ham) sxemadan olib taşlansa,
// dastur bazani rad etardi - aslida xavfsiz özgariş: ustun maʼlumoti bilan saqlanadi va NULL qabul qiladi (buzuvçi
// rejimsiz migratsiya). Kalit (PRIMARY KEY) ustunini olib taşlaş esa hamon rad etiladi.
func TestRun_StrictTableCheck_Removals(t *testing.T) {
	cases := []struct {
		name     string
		from, to map[string]string
		want     string
	}{
		{"registr rekviziti olib taşlandi", map[string]string{"moves_attr": "  - {name: note, type: string, length: 50}\n"}, nil, ""},
		{"registr resursi olib taşlandi (jamlanmali)", map[string]string{"stock_res": "  - {name: amount, type: decimal, precision: 18, scale: 2}\n"}, nil, ""},
		{"maʼlumot registri ölçovi olib taşlandi (kalit)", map[string]string{"prices_dims": "  - {name: store, type: ref, ref: Catalog.Stores}\n"}, nil, "store"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dbPath := filepath.Join(testutil.TempDir(t), "app.db")
			_, stop := startApp(t, strictSchema(c.from), dbPath)
			if err := stop(); err != nil {
				t.Fatal(err)
			}
			if c.want == "" {
				_, stop := startApp(t, strictSchema(c.to), dbPath)
				if err := stop(); err != nil {
					t.Fatal(err)
				}
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			err := Run(ctx, strictSchema(c.to), Options{Addr: "127.0.0.1:0", DBPath: dbPath, Logf: func(string, ...any) {}})
			if err == nil || !errors.Is(err, ErrSchemaIncompatible) || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("rad etilişi kerak edi (%q), olingan: %v", c.want, err)
			}
		})
	}
}
