package api

import (
	"testing"
	"time"
)

// Bugungi hujjat vaqti (0.59; 1C «operativ vaqt belgisi»): interfeysdan birinçi marta ötkazilganda ötkaziş paytiga
// qöyiladi va har keyingisi oldingisidan keyin turadi. Orqa sanali hujjat, boşqa dastur yuborgani, davr yopuvçi hujjat va
// ötkazilganni tahrirlaş vaqtni özgartirmaydi.
func TestSQLite_OperativeTime(t *testing.T) {
	var srv *Server
	now := time.Date(2026, 3, 10, 15, 30, 10, 500, time.UTC)
	ts := testServerSQLiteReg(t, repostReg(t, repostJobFS), func() time.Time { return now }, func(s *Server) { srv = s })
	e := newRepostEnv(t, ts, srv)
	post := func(name, id string, body map[string]any) string {
		t.Helper()
		if code, b := e.call("POST", "documents/"+name+"/"+id+"/post", body); code != 200 {
			t.Fatalf("%s: %d %v", name, code, b)
		}
		return e.get(name, id)["date"].(string)
	}
	ui := map[string]any{"interactive": true}
	check := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %s, kutilgan %s", what, got, want)
		}
	}
	first := e.doc("CashIn", "100", "2026-03-10T09:00:00Z", false)
	check("ertalabgi qoralama", post("CashIn", first, ui), "2026-03-10T15:30:10Z")
	second := e.doc("CashIn", "50", "2026-03-10T18:00:00Z", false)
	check("şu soniyada ikkinçisi, forma sanasi bilan", post("CashIn", second, map[string]any{"interactive": true, "period": "2026-03-10T18:00:00Z"}), "2026-03-10T15:30:11Z")
	now = now.Add(time.Minute)
	check("keyingisi", post("CashIn", e.doc("CashIn", "1", "2026-03-10T00:00:00Z", false), ui), "2026-03-10T15:31:10Z")

	check("orqa sana", post("CashIn", e.doc("CashIn", "1", "2026-03-09T09:00:00Z", false), ui), "2026-03-09T09:00:00Z")
	check("kelajak sana", post("CashIn", e.doc("CashIn", "1", "2026-03-11T09:00:00Z", false), ui), "2026-03-11T09:00:00Z")
	check("boşqa dastur", post("CashIn", e.doc("CashIn", "1", "2026-03-10T08:15:00Z", false), map[string]any{}), "2026-03-10T08:15:00Z")
	end := e.create("documents/MonthEnd", map[string]any{"header": map[string]any{"date": "2026-03-10T23:59:59Z"}})
	check("davr yopuvçi", post("MonthEnd", end, ui), "2026-03-10T23:59:59Z")
	e.call("POST", "documents/MonthEnd/"+end+"/unpost", nil)

	if code, b := e.call("POST", "documents/CashIn/"+first+"/repost", map[string]any{"header": map[string]any{"amount": "120"}, "interactive": true}); code != 200 {
		t.Fatalf("tahrir: %d %v", code, b)
	}
	check("ötkazilganni tahrirlaş", e.get("CashIn", first)["date"].(string), "2026-03-10T15:30:10Z")
}

// Bir xil vaqtdagi hujjatlar qayta ötkazişda asl ÖTKAZILIŞ tartibida boradi (0.59): avval yaratiliş tartibi olinardi va
// kirimdan oldin yaratilgan sotuv "vaqtini tekşiring" röyxatiga tuşardi.
func TestSQLite_RepostSameMomentOrder(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteReg(t, repostReg(t, namedBatches), nil, func(s *Server) { srv = s })
	runRepostSameMomentOrder(t, newRepostEnv(t, ts, srv))
}

func TestIntegration_RepostSameMomentOrder(t *testing.T) {
	var srv *Server
	ts := testServerPostgresReg(t, repostReg(t, namedBatches), nil, func(s *Server) { srv = s })
	runRepostSameMomentOrder(t, newRepostEnv(t, ts, srv))
}

func runRepostSameMomentOrder(t *testing.T, e *repostEnv) {
	const at = "2026-01-05T09:00:00Z"
	sale := e.doc("Sale", "3", at, false) // yaratiliş böyiça birinçi
	e.receipt("b0", "5", at)
	if code, b := e.call("POST", "documents/Sale/"+sale+"/post", map[string]any{}); code != 200 {
		t.Fatalf("%d %v", code, b)
	}
	for i := range 2 {
		code, b := e.call("POST", "repost", map[string]any{"from": "2026-01-01T00:00:00Z"})
		if late, _ := b["late"].([]any); code != 200 || b["done"] != true || len(late) != 0 {
			t.Errorf("%d-marta: %d %v", i+1, code, b)
		}
	}
}
