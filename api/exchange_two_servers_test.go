package api

import (
	"context"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Bitta bazada ikki server (O23): br markazdan xabar qabul qilmoqda, öşa bazadagi ikkinçi server (two) esa uçinçi bazaga (far)
// xabar beradi. Vaqtinça bekor qilingan hujjat u yerga qoralama bölib ketmaydi.

type twoServers struct{ hq, br, two, far *repostEnv }

func eachTwoServers(t *testing.T, run func(t *testing.T, e twoServers)) {
	edit := func(fs fstest.MapFS) {
		fs["exchange/branches.yaml"] = &fstest.MapFile{Data: []byte("kind: exchange_plan\nname: Branches\ncontent: [Document.CashIn, Document.CashOut]\n")}
	}
	onExchangeBasesWith(t, edit, func(t *testing.T, hq, br *repostEnv) {
		far, two := &repostEnv{t: t}, &repostEnv{t: t}
		far.ts = testServerSQLiteReg(t, repostReg(t, edit), nil, func(s *Server) { far.srv = s })
		far.ok("PUT", "exchange/Branches/self", map[string]any{"code": "B2", "title": "Uzoq"})
		far.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"title": "Filial"})
		br.ok("PUT", "exchange/Branches/nodes/B2", map[string]any{"title": "Uzoq"})
		two.srv = NewServer(br.srv.reg(), br.srv.Store)
		two.ts = httptest.NewServer(two.srv.Routes())
		t.Cleanup(two.ts.Close)
		e := twoServers{hq, br, two, far}
		e.forward("") // birinçi xabar töliq böladi, keyingilari - faqat özgarişlar
		run(t, e)
	})
}

// forward - ikkinçi serverdan uçinçi bazaga. Tasdiğisi ham qaytadi: keyingi xabarda faqat şundan keyingi özgarişlar böladi.
func (e twoServers) forward(full string) {
	e.far.t.Helper()
	e.far.ok("POST", "exchange/Branches/nodes/B1/import", e.two.ok("GET", "exchange/Branches/nodes/B2/export"+full, nil))
	e.two.ok("POST", "exchange/Branches/nodes/B2/import", e.far.ok("GET", "exchange/Branches/nodes/B1/export", nil))
}

func TestExchange_TwoServersExportDuringImport(t *testing.T) {
	const jan2 = "2026-01-02T09:00:00Z"
	for _, full := range []string{"", "?full=true"} {
		t.Run("full="+full, func(t *testing.T) {
			eachTwoServers(t, func(t *testing.T, e twoServers) {
				id := e.hq.doc("CashIn", "10", jan2, true)
				send(e.hq, e.br)
				e.forward(full)
				e.far.want("CashIn", id, "posted=true amount=10.00")

				e.hq.ok("POST", "documents/CashIn/"+id+"/repost", map[string]any{"header": map[string]any{"amount": "11"}})
				fresh := e.hq.doc("CashIn", "3", jan2, true)
				e.br.srv.editPause = func() { // eski mazmun bekor qilingan, yangisi hali yozilmagan
					e.br.srv.editPause = nil
					e.two.want("CashIn", id, "posted=false amount=10.00")
					e.forward(full)
					e.far.want("CashIn", id, "posted=true amount=10.00")
				}
				e.br.srv.editWritten = func() { // yangi mazmun yozilgan, hali ötkazilmagan
					e.br.srv.editWritten = nil
					e.forward(full)
					e.far.want("CashIn", id, "posted=true amount=11.00")
					e.far.want("CashIn", fresh, "posted=true amount=3.00")
				}
				send(e.hq, e.br)
				if e.br.srv.editPause != nil || e.br.srv.editWritten != nil {
					t.Fatal("tuzoq işlamadi")
				}
				e.forward(full)
				e.far.want("CashIn", id, "posted=true amount=11.00")
				e.far.is("qoldiq", e.far.cash(), "14.00")
			})
		})
	}
}

// Yangi hujjat şu bazada ötmadi va qoralama qoldi: uçinçi bazaga ötkazilgan bölib ketgan bölsa, keyingi xabar buni tuzatadi.
func TestExchange_TwoServersPostFails(t *testing.T) {
	eachTwoServers(t, func(t *testing.T, e twoServers) {
		id := e.hq.doc("CashIn", "10", "2026-01-02T09:00:00Z", true)
		lock := func(day string) {
			if err := e.br.srv.Store.(storage.SettingsStore).SetSetting(t.Context(), storage.SettingLockDate, day); err != nil {
				t.Fatal(err)
			}
		}
		e.br.srv.editWritten = func() {
			e.br.srv.editWritten = nil
			e.forward("")
			e.far.want("CashIn", id, "posted=true amount=10.00")
			lock("2026-12-31")
		}
		if r := send(e.hq, e.br); len(r["post_errors"].([]any)) != 1 {
			t.Fatalf("javob: %v", r)
		}
		lock("")
		e.two.want("CashIn", id, "posted=false amount=10.00")
		e.forward("")
		e.far.want("CashIn", id, "posted=false amount=10.00")
		e.br.ok("POST", "documents/CashIn/"+id+"/post", map[string]any{})
		e.forward("")
		e.far.want("CashIn", id, "posted=true amount=10.00")
	})
}

// Xabar tuzilayotganda hujjat navbatga tuşdi: navbat xabar boşida öqilgan bölsa ham hujjat qoralama bölib ketmaydi.
func TestExchange_TwoServersQueuedDuringExport(t *testing.T) {
	eachTwoServers(t, func(t *testing.T, e twoServers) {
		id := e.br.doc("CashIn", "10", "2026-01-02T09:00:00Z", true)
		e.forward("")
		e.br.halfEdit062("CashIn", id, nil)
		list := e.br.srv.interrupted(t.Context(), t.Logf)
		if len(list) != 1 {
			t.Fatal(len(list))
		}
		log := e.two.srv.Store.(storage.ChangeLog)
		fs := e.two.mid(postgres.DocumentTable("CashIn"), id, func(read func()) {
			if err := e.br.srv.queueUnposted(context.Background(), list[0].doc, list[0].u, errRestoreChanged); err != nil {
				t.Error(err)
			}
			read()
		})
		e.two.srv.Store = struct {
			*midStore
			storage.ChangeLog
		}{fs, log}
		e.forward("")
		e.far.want("CashIn", id, "posted=true amount=10.00")
	})
}
