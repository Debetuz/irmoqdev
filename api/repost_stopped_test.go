package api

import (
	"net/http"
	"testing"
)

// Töxtagan navbatdagi hujjatni guruhlab ötkaziş ötkazmaydi va sababini aytadi: qoldiq hali tiklanmagan, uni navbat tartib
// bilan ötkazadi. Codex 6-qism, 4-topilma.
func TestRepostStopped_GroupPost(t *testing.T) {
	const jan2, jan5 = "2026-01-02T09:00:00Z", "2026-01-05T09:00:00Z"
	onRepostBases(t, func(t *testing.T, e *repostEnv) {
		in, out := e.doc("CashIn", "10", jan2, true), e.doc("CashOut", "4", jan5, true)
		fresh := e.doc("CashIn", "1", jan5, false)
		e.killed(map[string]any{"from": jan1, "to": jan31, "all": true}, false)
		post := func(name, id string, group bool) (int, any) {
			t.Helper()
			code, b := e.call("POST", "documents/"+name+"/"+id+"/post", map[string]any{"interactive": true, "group": group})
			return code, b["code"]
		}
		for name, id := range map[string]string{"CashIn": in, "CashOut": out} {
			if code, why := post(name, id, true); code != http.StatusConflict || why != "repost_stopped" {
				t.Errorf("navbatdagi %s guruhda: %d %v", name, code, why)
			}
			if e.get(name, id)["posted"] != false {
				t.Errorf("navbatdagi %s guruhda ötib ketdi", name)
			}
		}

		// Davr böyiça ötkaziş işi ham navbatdagilarga tegmaydi, qolganini ötkazadi.
		res, _ := e.job(map[string]any{"documents": []string{"CashIn", "CashOut"}})["result"].(map[string]any)
		if res["posted"] != float64(1) || res["failed"] != float64(2) {
			t.Errorf("davr böyiça ötkaziş: %v", res)
		}
		for _, f := range res["failed_list"].([]any) {
			if f.(map[string]any)["code"] != "repost_stopped" {
				t.Errorf("sabab: %v", f)
			}
		}
		e.want("CashIn", fresh, "posted=true amount=1.00")

		// Bittalab ötkaziş avvalgidek; ataylab bekor qilingani navbatniki emas.
		if code, why := post("CashIn", in, false); code != 200 {
			t.Errorf("bittalab: %d %v", code, why)
		}
		if code, b := e.call("POST", "documents/CashIn/"+in+"/unpost", nil); code != http.StatusNoContent {
			t.Fatalf("bekor qiliş: %d %v", code, b)
		}
		if code, why := post("CashIn", in, true); code != 200 {
			t.Errorf("bekor qilingani guruhda: %d %v", code, why)
		}
		e.is("davom etiş", e.goOn(map[string]any{}), "done=true pending=0")
		e.want("CashOut", out, "posted=true amount=4.00")
	})
}
