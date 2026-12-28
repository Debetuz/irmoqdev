package api

import (
	"net/http"
	"testing"
)

// Töxtagan navbatdagi hujjatni foydalanuvçi özi hal qildi (ötkazdi, keyin ataylab bekor qildi yoki öçirişga belgiladi): eski
// navbat va reglament işi uni qayta ötkazmaydi. Codex 6-qism, 3-topilma.
func TestRepostQueue_Settled(t *testing.T) {
	const jan2, jan5 = "2026-01-02T09:00:00Z", "2026-01-05T09:00:00Z"
	do := func(t *testing.T, e *repostEnv, path string, body any) {
		t.Helper()
		if code, b := e.call("POST", "documents/"+path, body); code != http.StatusOK && code != http.StatusNoContent {
			t.Fatalf("%s: %d %v", path, code, b)
		}
	}
	empty := map[string]any{}
	// stopped - kirim va çiqim navbati bekor qiliş bosqiçida uzildi.
	stopped := func(t *testing.T, e *repostEnv) (in, out string) {
		in, out = e.doc("CashIn", "10", jan2, true), e.doc("CashOut", "4", jan5, true)
		e.killed(map[string]any{"from": jan1, "all": true}, false)
		if n, _ := e.status(); n != 2 {
			t.Fatalf("navbat: %d ta, kutilgan 2", n)
		}
		return in, out
	}
	// left - navbatda n ta hujjat qoldi va tungi iş boşqasiga tegmaydi.
	left := func(t *testing.T, e *repostEnv, n int, out, cash string) {
		t.Helper()
		if got, _ := e.status(); got != n {
			t.Errorf("navbat: %d ta, kutilgan %d", got, n)
		}
		if _, err := e.srv.repostJob(t.Context()); err != nil {
			t.Errorf("reglament işi: %v", err)
		}
		e.want("CashOut", out, "posted=false amount=4.00")
		e.is("qoldiq", e.cash(), cash)
	}

	t.Run("bekor qilindi", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			in, out := stopped(t, e)
			do(t, e, "CashIn/"+in+"/post", empty)
			do(t, e, "CashOut/"+out+"/post", empty)
			do(t, e, "CashOut/"+out+"/unpost", nil)
			left(t, e, 0, out, "10.00")

			// Keyin qayta ötkazilsa oddiy hujjat: yangi qayta ötkaziş uni ham oladi.
			do(t, e, "CashOut/"+out+"/post", empty)
			if code, b := e.call("POST", "repost", map[string]any{"from": jan1, "all": true}); code != 200 || b["done"] != true || b["reposted"] != float64(2) {
				t.Errorf("yangi qayta ötkaziş: %d %v", code, b)
			}
			e.want("CashOut", out, "posted=true amount=4.00")
		})
	})

	// Boşqa hujjati hali ötkazilmagan navbat davom ettiriladi, bekor qilinganiga tegilmaydi.
	t.Run("navbat davom etadi", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			e.doc("CashIn", "1", jan2, true)
			in, out := e.doc("CashIn", "10", jan2, true), e.doc("CashOut", "4", jan5, true)
			e.killed(map[string]any{"from": jan1, "all": true}, false)
			do(t, e, "CashIn/"+in+"/post", empty)
			do(t, e, "CashOut/"+out+"/post", empty)
			do(t, e, "CashOut/"+out+"/unpost", nil)
			left(t, e, 1, out, "11.00")
		})
	})

	t.Run("belgilandi va belgi olindi", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			_, out := stopped(t, e) // navbatdagi qoralama
			do(t, e, "CashOut/"+out+"/deletion-mark", map[string]any{"deleted": true})
			do(t, e, "CashOut/"+out+"/deletion-mark", map[string]any{"deleted": false})
			left(t, e, 1, out, "10.00")
		})
	})

	// Sörov tilidagi DELETE ham formadagi belgidek.
	t.Run("sörov tilida belgilandi va belgi olindi", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			_, out := stopped(t, e)
			const del = "DELETE FROM Document.CashOut WHERE NOT posted"
			free, err := e.srv.docs.edit(out) // şu payt tahrirlanayotgan hujjat belgilanmaydi
			if err != nil {
				t.Fatal(err)
			}
			if code, b := e.call("POST", "query/exec", map[string]any{"query": del}); code != http.StatusConflict || b["code"] != "document_busy" {
				t.Errorf("tahrirlanayotgan hujjat: %d %v", code, b)
			}
			free()
			if b := e.ok("POST", "query/exec", map[string]any{"query": del}); b["affected"] != float64(1) {
				t.Fatalf("belgilaş: %v", b)
			}
			do(t, e, "CashOut/"+out+"/deletion-mark", map[string]any{"deleted": false})
			left(t, e, 1, out, "10.00")
		})
	})

	t.Run("ötkazilib belgilandi", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			in, out := stopped(t, e)
			do(t, e, "CashIn/"+in+"/post", empty)
			do(t, e, "CashOut/"+out+"/post", empty)
			do(t, e, "CashOut/"+out+"/deletion-mark", map[string]any{"deleted": true})
			do(t, e, "CashOut/"+out+"/deletion-mark", map[string]any{"deleted": false})
			left(t, e, 0, out, "10.00")
		})
	})
}

// Hujjat manbada bekor qilindi: qabul qiluvçi bazadagi töxtagan navbat uni qayta ötkazmaydi, holati (qoralama) bir xil
// bölsa ham.
func TestRepostQueue_SettledAtSource(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		in := hq.doc("CashIn", "10", "2026-01-02T09:00:00Z", true)
		out := hq.doc("CashOut", "4", "2026-01-05T09:00:00Z", true)
		send(hq, br)
		br.is("filial qoldig'i", br.cash(), "6.00")
		br.killed(map[string]any{"from": jan1, "all": true}, false)
		if n, _ := br.status(); n != 2 {
			t.Fatalf("navbat: %d ta, kutilgan 2", n)
		}
		hq.ok("POST", "documents/CashOut/"+out+"/unpost", nil)
		send(hq, br) // kirim manbada ötkazilgan - almaşuv uni özi ötkazadi
		if n, _ := br.status(); n != 0 {
			t.Errorf("navbat: %d ta, kutilgan 0", n)
		}
		if _, err := br.srv.repostJob(t.Context()); err != nil {
			t.Error(err)
		}
		br.want("CashIn", in, "posted=true amount=10.00")
		br.want("CashOut", out, "posted=false amount=4.00")
	})
}
