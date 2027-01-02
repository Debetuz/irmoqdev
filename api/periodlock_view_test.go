package api

import (
	"fmt"
	"testing"
)

// Hujjat oçilganda sanasi yopilgan davrda ekani aytiladi (O195): ilgari buni foydalanuvçi faqat yozuv rad etilganda bilardi. Sana -
// şu foydalanuvçiniki (rol sanasi bilan); davrni yopgan hujjatning öziga belgi yöq, uni bekor qiliş davrni qayta oçadi.
func TestDocumentView_PeriodLock(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		e := roleLockServer(t, pg)
		id := func(doc, date string) string {
			t.Helper()
			return e.call("POST", "documents/"+doc, map[string]any{"header": map[string]any{"date": day(date)}}, 201)["id"].(string)
		}
		jan, feb, mar := id("Close", "2026-01-31"), id("Close", "2026-02-28"), id("Close", "2026-03-20")
		want := func(user, doc, lock string) {
			t.Helper()
			code, b := rbacCall(t, "GET", e.base+"/api/v1/documents/Close/"+doc, e.tokens[user], nil)
			if got := fmt.Sprint(b["period_lock"]); code != 200 || got != lock {
				t.Errorf("%s: %d %s, kutilgan %s", user, code, got, lock)
			}
		}
		for _, d := range []string{jan, feb, mar} {
			want("boss", d, "<nil>")
		}
		e.call("PUT", "settings/lock-date", map[string]any{"date": "2026-01-31", "roles": map[string]any{"Oper": map[string]any{"kind": "days", "n": 1}}}, 200)
		want("boss", jan, "map[date:2026-01-31 role:false]")
		want("boss", feb, "<nil>")
		want("oper", feb, "map[date:2026-03-19 role:true]")
		want("oper", mar, "<nil>")

		e.call("PUT", "settings/lock-date", map[string]any{"date": "", "roles": map[string]any{}}, 200)
		e.call("POST", "documents/Close/"+jan+"/post", map[string]any{}, 200)
		want("boss", jan, "<nil>") // davrni özi yopgan, bekor qilsa oçiladi
		e.call("POST", "documents/Close/"+feb+"/post", map[string]any{}, 200)
		want("boss", jan, "map[date:2026-02-28 role:false]")
		want("boss", feb, "<nil>")

		// Rol sanasi şu kunning özida: umumiy sana oçiladi, rolniki yöq - bekor qiliş rad etiladi (document.Unpost).
		lock := func(date string, roles map[string]any) {
			t.Helper()
			e.call("PUT", "settings/lock-date", map[string]any{"date": date, "roles": roles}, 200)
		}
		lock("2026-02-28", map[string]any{"Oper": map[string]any{"kind": "date", "date": "2026-02-28"}})
		want("boss", feb, "<nil>")
		want("oper", feb, "map[date:2026-02-28 role:true]")
		// Administrator sanani qölda oldinga surgan: hujjat endi bekor qilinmaydi.
		lock("2026-03-10", map[string]any{})
		want("boss", feb, "map[date:2026-03-10 role:false]")
		// Rol sanasi undan ham keyin: foydalanuvçiga amaldagisi aytiladi.
		lock("2026-03-10", map[string]any{"Oper": map[string]any{"kind": "date", "date": "2026-03-15"}})
		want("oper", feb, "map[date:2026-03-15 role:true]")
	})
}
