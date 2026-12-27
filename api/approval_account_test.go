package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// sseKinds - qisqa vaqt içida kelgan şu turdagi hodisalar soni.
func sseKinds(ch <-chan sseEvent, kind string) int {
	n := 0
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return n
			}
			if ev.Type == kind {
				n++
			}
		case <-time.After(400 * time.Millisecond):
			return n
		}
	}
}

// ---- kelişuv natijasi ----

func TestSQLite_ApprovalAccount(t *testing.T) {
	runApprovalAccount(t, newBindEnv(t, func(mod func(*Server)) *httptest.Server {
		return testServerSQLiteReg(t, approvalSchema(t), nil, mod)
	}))
}

func TestIntegration_ApprovalAccount(t *testing.T) {
	runApprovalAccount(t, newBindEnv(t, func(mod func(*Server)) *httptest.Server {
		return testServerPostgresReg(t, approvalSchema(t), nil, mod)
	}))
}

func runApprovalAccount(t *testing.T, e *bindEnv) {
	mgr := e.user("mgr", "Manager")
	submit := func(token string) string {
		t.Helper()
		id := e.call("POST", "documents/Purchase", token, map[string]any{"header": map[string]any{"title": "x", "amount": "1.00"}, "sections": map[string]any{}}, http.StatusCreated)["id"].(string)
		if m := e.call("POST", "documents/Purchase/"+id+"/approval/submit", token, map[string]any{}, http.StatusOK); m["submitted_id"] != nil {
			t.Errorf("hisob belgisi javobda: %v", m)
		}
		return id
	}
	// result - qaror çiqdi; tinglovçiga neçta "approval" hodisasi keldi.
	result := func(id, token string) int {
		t.Helper()
		ch, closeFn := sseOpen(t, e.ts.URL, token)
		defer closeFn()
		e.call("POST", "documents/Purchase/"+id+"/approval/decide", mgr, map[string]any{"decision": "approve"}, http.StatusOK)
		return sseKinds(ch, "approval")
	}
	ali, big := e.user("ali", "Clerk"), e.user("Ali", "Clerk")
	if n := result(submit(ali), ali); n != 1 {
		t.Errorf("yuboruvçi: %d ta natija, kutilgan 1", n)
	}
	if n := result(submit(ali), big); n != 0 {
		t.Errorf("Ali ga begona kelişuv natijasi keldi")
	}
	id := submit(ali)
	if n := result(id, e.again("ali", "Clerk")); n != 0 {
		t.Errorf("yangi ali ga öçirilgan foydalanuvçining kelişuv natijasi keldi")
	}

	// Yangilanişdan oldin yuborilgan kelişuv: öşa paytdagi hisobniki.
	vali := e.legacy("vali", "Clerk")
	old := func(token string) string {
		t.Helper()
		id := submit(token)
		st, err := e.srv.loadApproval(context.Background(), "Purchase", id)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(map[string]any{"round": st.Round, "status": st.Status, "submitted_by": st.SubmittedBy, "print": st.Print, "steps": st.Steps})
		if err := e.srv.Store.(storage.SettingsStore).SetSetting(context.Background(), approvalKey("Purchase", id), string(b)); err != nil {
			t.Fatal(err)
		}
		return id
	}
	if n := result(old(vali), vali); n != 1 {
		t.Errorf("eski kelişuv yuboruvçisi: %d ta natija, kutilgan 1", n)
	}
	id = old(vali)
	if n := result(id, e.again("vali", "Clerk")); n != 0 {
		t.Errorf("yangi vali ga eski kelişuv natijasi keldi")
	}
}
