package apicmd

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// -overlay rejimida Konfigurator yopiq: maslahat şu baza turida bajarib böladigan yölni aytadi (.exe PostgreSQL bazani oçmaydi).
func TestMarksAdvice(t *testing.T) {
	for _, c := range []struct {
		backend   string
		overlay   bool
		want, not string
	}{
		{"sqlite", false, "▶", ".exe"},
		{"postgres", false, "▶", ".exe"},
		{"sqlite", true, "irmoq pack", "-overlay siz"},
		{"postgres", true, "-overlay siz", ".exe"},
	} {
		if got := marksAdvice(c.backend, c.overlay); !strings.Contains(got, c.want) || strings.Contains(got, c.not) {
			t.Errorf("%s, overlay %v: %s", c.backend, c.overlay, got)
		}
	}
}

// Server (-apply-ddl siz) sxemadagi yangi balansdan taşqari belgini bazaga özi yozmaydi: bazadagi belgi bilan işlaydi va
// administratorni ogohlantiradi. Avval sxema bitta, provodka qoidasi boşqa belgiga tayanib işlayverardi.
func TestRun_ChartMarksDiffer(t *testing.T) {
	schema := func(cash, rent string) string {
		return writeSchema(t, map[string]string{
			"chart.yaml": "kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: cash, code: \"5010\", title: A" + cash + "}\n  - {name: capital, code: \"8500\", title: B}\n" +
				"  - {name: rent, code: \"001\", title: C" + rent + "}\n",
			"ledger.yaml": "kind: accounting_register\nname: Journal\nchart: Main\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n",
		})
	}
	const off = ", off_balance: true"
	for _, c := range []struct{ name, had, cash, rent, want string }{
		{"birinçi belgi", "", "", off, "Main: 001"},
		{"boşqa hisobda", off, off, "", "Main: 001, 5010"},
		{"bir xil", off, "", off, "<nil>"},
	} {
		t.Run(c.name, func(t *testing.T) {
			eachBackend(t, func(t *testing.T, backend, dsn string, db *sql.DB) {
				if err := run(context.Background(), schema("", c.had), backend, dsn, "", "uz-Latn", true, "check", ""); err != nil {
					t.Fatal(err)
				}
				ln, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				addr := ln.Addr().String()
				_ = ln.Close()
				ctx, cancel := context.WithCancel(context.Background())
				done := make(chan error, 1)
				go func() { done <- run(ctx, schema(c.cash, c.rent), backend, dsn, addr, "uz-Latn", false, "", "") }()
				var meta map[string]any
				for end := time.Now().Add(15 * time.Second); meta == nil && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
					if resp, err := http.Get("http://" + addr + "/api/v1/metadata"); err == nil {
						_ = json.NewDecoder(resp.Body).Decode(&meta)
						resp.Body.Close()
					}
				}
				cancel()
				if err := <-done; err != nil {
					t.Error(err)
				}
				if got := fmt.Sprint(meta["chart_problems"]); meta == nil || !strings.Contains(got, c.want) {
					t.Errorf("chart_problems = %s, kutilgan %s", got, c.want)
				}
			})
		})
	}
}
