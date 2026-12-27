package api

import (
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
)

// Bekor qiliş va öçirişga belgilaş (0.59): keyingi hujjat faqat tartibga bog'liq registrda (partiya) tösiq. Kassa, qarz va
// provodka qoldig'i yig'indi: eski hujjat olib taşlansa keyingilarining natijasi özgarmaydi, minusdan esa non_negative
// saqlaydi. Avval bitta keyingi kassa hujjati ham eskisini bekor qilişni taqiqlardi.
func TestSQLite_UnpostRule(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteReg(t, repostReg(t, namedBatches), nil, func(s *Server) { srv = s })
	runUnpostRule(t, newRepostEnv(t, ts, srv))
}

// non_negative yozilmagan registrda minusdan saqlaydigan narsa yöq: eski tösiq qoladi; false - muallif ruxsat bergan.
func TestSQLite_UnpostRule_Undeclared(t *testing.T) {
	for text, code := range map[string]int{"": http.StatusConflict, ", non_negative: false": http.StatusNoContent} {
		var srv *Server
		ts := testServerSQLiteReg(t, repostReg(t, func(fs fstest.MapFS) {
			f := fs["registers/cash.yaml"]
			f.Data = []byte(strings.Replace(string(f.Data), ", non_negative: true", text, 1))
		}), nil, func(s *Server) { srv = s })
		e := newRepostEnv(t, ts, srv)
		first := e.doc("CashIn", "100", "2026-01-05T09:00:00Z", true)
		e.doc("CashOut", "80", "2026-01-06T09:00:00Z", true)
		if got, b := e.call("POST", "documents/CashIn/"+first+"/unpost", nil); got != code {
			t.Errorf("%q: %d %v, kutilgan %d", text, got, b, code)
		}
	}
}

func TestIntegration_UnpostRule(t *testing.T) {
	var srv *Server
	ts := testServerPostgresReg(t, repostReg(t, namedBatches), nil, func(s *Server) { srv = s })
	runUnpostRule(t, newRepostEnv(t, ts, srv))
}

func runUnpostRule(t *testing.T, e *repostEnv) {
	want := func(what, method, path string, body any, code int, reason string) {
		t.Helper()
		got, b := e.call(method, path, body)
		if got != code || reason != "" && b["code"] != reason {
			t.Errorf("%s: %d %v, kutilgan %d %s", what, got, b, code, reason)
		}
	}
	first := e.doc("CashIn", "100", "2026-01-05T09:00:00Z", true)
	second := e.doc("CashIn", "50", "2026-01-06T09:00:00Z", true)
	e.doc("CashIn", "30", "2026-01-07T09:00:00Z", true)
	want("kassa kirimi", "POST", "documents/CashIn/"+first+"/unpost", nil, http.StatusNoContent, "")
	want("öçirişga belgilaş", "POST", "documents/CashIn/"+second+"/deletion-mark", map[string]any{"deleted": true}, http.StatusNoContent, "")
	if h := e.get("CashIn", second); h["posted"] != false || h["deleted"] != true {
		t.Errorf("belgilangan hujjat: %v", h)
	}

	// Pul sarflangan bölsa kirimni olib bölmaydi: qoldiq minus.
	third := e.doc("CashIn", "60", "2026-01-08T09:00:00Z", true)
	e.doc("CashOut", "80", "2026-01-09T09:00:00Z", true)
	want("sarflangan pul", "POST", "documents/CashIn/"+third+"/unpost", nil, http.StatusUnprocessableEntity, "insufficient_stock")

	// Partiya: undan olingan keyingi sotuv bor - tösiq qoladi; sotuv olingaç mumkin.
	in := e.receipt("b0", "10", "2026-01-05T09:00:00Z")
	sale := e.doc("Sale", "4", "2026-01-10T09:00:00Z", true)
	want("sotilgan partiya", "POST", "documents/Receipt/"+in+"/unpost", nil, http.StatusConflict, "later_document")
	want("sotilgan partiyani belgilaş", "POST", "documents/Receipt/"+in+"/deletion-mark", map[string]any{"deleted": true}, http.StatusConflict, "later_document")
	want("sotuv", "POST", "documents/Sale/"+sale+"/unpost", nil, http.StatusNoContent, "")
	want("böş partiya", "POST", "documents/Receipt/"+in+"/unpost", nil, http.StatusNoContent, "")

	// Şu partiyaga keyin yana kirim bölgan, hali heç kim olmagan: birinçisini belgilaş mumkin (0.60.1).
	one := e.receipt("b7", "10", "2026-02-05T09:00:00Z")
	two := e.receipt("b7", "5", "2026-02-05T09:00:00Z")
	want("keyingi kirim tösiq emas", "POST", "documents/Receipt/"+one+"/deletion-mark", map[string]any{"deleted": true}, http.StatusNoContent, "")
	if h := e.get("Receipt", one); h["posted"] != false || h["deleted"] != true {
		t.Errorf("belgilangan kirim: %v", h)
	}
	if h := e.get("Receipt", two); h["posted"] != true {
		t.Errorf("keyingi kirim özgardi: %v", h)
	}
}
