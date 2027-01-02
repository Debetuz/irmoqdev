package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// fake1C - 1C standart OData interfeysining sun'iy nusxasi (Basic: Админ / pass).
func fake1C(t *testing.T) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != "Админ" || p != "1c-parol" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch strings.TrimPrefix(r.URL.Path, "/Buh/odata/standard.odata/") {
		case "":
			_, _ = w.Write([]byte(`{"value":[{"name":"Catalog_Номенклатура","url":"Catalog_Номенклатура"}]}`))
		case "Catalog_Номенклатура":
			_, _ = fmt.Fprint(w, `{"value":[{"Ref_Key":"0a0b0c0d-1111-2222-3333-444455556666","Description":"Daftar","Цена":12345678901234.56},{"Ref_Key":"0a0b0c0d-1111-2222-3333-444455556667","Description":"Ruchka","Цена":0.1}]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"odata.error":{"code":"14","message":{"lang":"ru","value":"Не найден ресурс"}}}`))
		}
	}))
	t.Cleanup(ts.Close)
	return ts
}

// withOneC - Savdo sxemasining nusxasi: `onec_sources: [buh]` va 1C'dan o'qiydigan ishlov.
func withOneC(s *Server) {
	reg := *s.Reg
	app := *reg.App
	app.OneCSources = []metadata.OneCSourceDef{{Name: "buh", Synonyms: metadata.LocalizedString{"ru": "1С:Бухгалтерия"}}}
	reg.App = &app
	procs := make(map[string]*metadata.ProcessorDef, len(reg.Processors)+1)
	for k, v := range reg.Processors {
		procs[k] = v
	}
	procs["OneCPrices"] = &metadata.ProcessorDef{Name: "OneCPrices", TengoScript: `
rows := onec.buh.list("Catalog_Номенклатура", {all: true})
total := decimal("0")
for r in rows { total = total + r.Цена }
log(len(rows), total)
log(onec.buh.list("Catalog_Нет"))
`}
	reg.Processors = procs
	s.Reg = &reg
}

func TestSQLite_OneCSettingsAndCheck(t *testing.T) {
	one := fake1C(t)
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { withOneC(s); s.AuthPath = authPath })
	base := ts.URL
	const pw = "correct-horse-1"
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, base, "boss", pw)
	rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": "seller", "password": pw, "roles": []string{"Seller"}})
	seller := rbacLogin(t, base, "seller", pw)

	// /metadata - ulanish nomi (manzilsiz) va sozlangani: ulanmagan bölsa UI 1C tugmalarini körsatmaydi (O196).
	meta := func(user string, ready bool) {
		t.Helper()
		want := fmt.Sprintf("[map[configured:%v name:buh synonyms:map[ru:1С:Бухгалтерия]]]", ready)
		if _, b := rbacCall(t, "GET", base+"/api/v1/metadata", user, nil); fmt.Sprint(b["onec_sources"]) != want {
			t.Errorf("metadata onec_sources = %v, kutilgan %s", b["onec_sources"], want)
		}
	}
	meta(admin, false)
	meta(seller, false)
	// Sozlanmagan ulanish: tekshiruv 409 onec_not_configured.
	if code, b := rbacCall(t, "POST", base+"/api/v1/onec/sources/buh/check", admin, nil); code != http.StatusConflict || b["code"] != "onec_not_configured" {
		t.Errorf("sozlanmagan: %d %v", code, b)
	}
	// Faqat admin.
	if code, _ := rbacCall(t, "PUT", base+"/api/v1/onec/sources/buh", seller, map[string]any{"url": one.URL + "/Buh"}); code != http.StatusForbidden {
		t.Errorf("sotuvchi sozladi: %d", code)
	}
	if code, b := rbacCall(t, "PUT", base+"/api/v1/onec/sources/buh", admin, map[string]any{"url": "ftp://x"}); code != http.StatusBadRequest {
		t.Errorf("noto'g'ri manzil: %d %v", code, b)
	}
	if code, b := rbacCall(t, "PUT", base+"/api/v1/onec/sources/yoq", admin, map[string]any{"url": one.URL}); code != http.StatusNotFound {
		t.Errorf("e'lon qilinmagan: %d %v", code, b)
	}
	code, b := rbacCall(t, "PUT", base+"/api/v1/onec/sources/buh", admin, map[string]any{"url": one.URL + "/Buh", "user": "Админ", "password": "1c-parol"})
	if code != http.StatusOK || b["has_password"] != true || b["password"] != nil {
		t.Fatalf("sozlash: %d %v", code, b)
	}
	meta(seller, true)
	_, b = rbacCall(t, "GET", base+"/api/v1/onec/sources", admin, nil)
	if s := fmt.Sprint(b); strings.Contains(s, "1c-parol") || !strings.Contains(s, "has_password:true") {
		t.Errorf("ro'yxatda parol: %v", b)
	}
	// Tekshiruv.
	if _, b = rbacCall(t, "POST", base+"/api/v1/onec/sources/buh/check", admin, nil); b["ok"] != true || fmt.Sprint(b["count"]) != "1" {
		t.Errorf("tekshiruv: %v", b)
	}
	// Ishlov 1C'dan o'qiydi: 2 qator, Decimal yig'indisi aniq; tarkibda yo'q obyekt - 502 onec_error, maslahat bilan.
	code, b = rbacCall(t, "POST", base+"/api/v1/processors/OneCPrices/run", admin, map[string]any{})
	if code != http.StatusBadGateway || b["code"] != "onec_error" || !strings.Contains(fmt.Sprint(b["error"]), "Настройка стандартного интерфейса OData") {
		t.Errorf("ishlov: %d %v", code, b)
	}
	// Parolni o'zgartirmasdan saqlash (password berilmadi) - eski parol qoladi; noto'g'ri parol - ok:false, kind auth.
	rbacCall(t, "PUT", base+"/api/v1/onec/sources/buh", admin, map[string]any{"url": one.URL + "/Buh", "user": "Админ"})
	if _, b = rbacCall(t, "POST", base+"/api/v1/onec/sources/buh/check", admin, nil); b["ok"] != true {
		t.Errorf("parol saqlanmadi: %v", b)
	}
	rbacCall(t, "PUT", base+"/api/v1/onec/sources/buh", admin, map[string]any{"url": one.URL + "/Buh", "user": "Админ", "password": "boshqa"})
	if _, b = rbacCall(t, "POST", base+"/api/v1/onec/sources/buh/check", admin, nil); b["ok"] != false || b["kind"] != "auth" || strings.Contains(fmt.Sprint(b), "boshqa") {
		t.Errorf("noto'g'ri parol: %v", b)
	}
}

// Ishlov skripti 1C ro'yxatini o'qiydi va sonlar aniq qoladi.
func TestSQLite_OneCProcessorReads(t *testing.T) {
	one := fake1C(t)
	ts := testServerSQLiteSavdoWith(t, func(s *Server) {
		withOneC(s)
		s.reg().Processors["OneCPrices"].TengoScript = `
rows := onec.buh.list("Catalog_Номенклатура", {all: true})
total := decimal("0")
for r in rows { total = total + r.Цена }
log(len(rows), total, rows[0].Description)
`
	})
	rbacCall(t, "PUT", ts.URL+"/api/v1/onec/sources/buh", "", map[string]any{"url": one.URL + "/Buh/", "user": "Админ", "password": "1c-parol"})
	code, b := rbacCall(t, "POST", ts.URL+"/api/v1/processors/OneCPrices/run", "", map[string]any{})
	if code != http.StatusOK || fmt.Sprint(b["log"]) != "[2 12345678901234.66 Daftar]" {
		t.Errorf("ishlov: %d %v", code, b)
	}
}
