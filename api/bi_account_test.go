package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// ---- şaxsiy BI obyektlari ----

func TestSQLite_BIObjectAccount(t *testing.T) {
	reg := biBindReg(t)
	runBIObjectAccount(t, newBindEnv(t, func(mod func(*Server)) *httptest.Server { return testServerSQLiteReg(t, reg, nil, mod) }))
}

func TestIntegration_BIObjectAccount(t *testing.T) {
	reg := biBindReg(t)
	runBIObjectAccount(t, newBindEnv(t, func(mod func(*Server)) *httptest.Server { return testServerPostgresReg(t, reg, nil, mod) }))
}

func biBindReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadDir(biObjectsSchema(t))
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func runBIObjectAccount(t *testing.T, e *bindEnv) {
	csv := "date;region;client;amount;plan\n2026-11-10;North;A;200.00;150\n"
	e.call("POST", "bi/datasets/Sales/refresh", e.admin, map[string]any{"file": map[string]any{"name": "s.csv",
		"data": base64.StdEncoding.EncodeToString([]byte(csv))}}, http.StatusOK)
	spec := map[string]any{"dataset": "Sales", "type": "pie", "dimensions": []string{"client"}, "measures": []string{"revenue"}}
	dash := map[string]any{"title": "Şaxsiy", "widgets": []map[string]any{{"chart": "Mine"}}}
	listed := func(token string) bool {
		t.Helper()
		charts, _ := e.call("GET", "bi/catalog", token, nil, http.StatusOK)["charts"].([]any)
		return slices.ContainsFunc(charts, func(c any) bool { return c.(map[string]any)["name"] == "Mine" })
	}
	own := func(what, token string, version int) {
		t.Helper()
		if !listed(token) {
			t.Errorf("%s: öz diagrammasi katalogda yöq", what)
		}
		if m := e.call("GET", "bi/objects/chart/Mine", token, nil, http.StatusOK); m["editable"] != true || m["owner_id"] != nil {
			t.Errorf("%s: %v", what, m)
		}
		e.call("GET", "bi/dashboards/MineDash", token, nil, http.StatusOK)
		e.call("PUT", "bi/objects/chart/Mine", token, map[string]any{"spec": spec, "version": version}, http.StatusOK)
	}
	foreign := func(what, token string, version int) {
		t.Helper()
		if listed(token) {
			t.Errorf("%s: begona şaxsiy diagramma katalogda", what)
		}
		for _, c := range []struct {
			method, path string
			body         any
			want         int
		}{
			{"GET", "bi/objects/chart/Mine", nil, http.StatusNotFound},
			{"GET", "bi/charts/Mine/data", nil, http.StatusNotFound},
			{"GET", "bi/dashboards/MineDash", nil, http.StatusNotFound},
			{"PUT", "bi/objects/chart/Mine", map[string]any{"spec": spec, "version": version}, http.StatusForbidden},
			{"DELETE", "bi/objects/dashboard/MineDash", nil, http.StatusNotFound},
		} {
			if code, m := rbacCall(t, c.method, e.ts.URL+"/api/v1/"+c.path, token, c.body); code != c.want {
				t.Errorf("%s: %s %s: %d %v, kutilgan %d", what, c.method, c.path, code, m, c.want)
			}
		}
	}

	ali := e.user("ali", "Author")
	e.call("PUT", "bi/objects/chart/Mine", ali, map[string]any{"spec": spec}, http.StatusCreated)
	e.call("PUT", "bi/objects/dashboard/MineDash", ali, map[string]any{"spec": dash}, http.StatusCreated)
	own("egasi", ali, 1)
	foreign("Ali", e.user("Ali", "Author"), 2)
	// Administrator tahriri egasini almaştirmaydi.
	e.call("PUT", "bi/objects/chart/Mine", e.admin, map[string]any{"spec": spec, "version": 2}, http.StatusOK)
	own("administrator tahriridan keyin egasi", ali, 3)
	foreign("yangi ali", e.again("ali", "Author"), 4)
	e.call("GET", "bi/objects/chart/Mine", e.admin, nil, http.StatusOK)

	// Eski versiyada yasalgan (hisob belgisi yöq): öşa paytdagi hisobniki.
	vali := e.legacy("vali", "Author")
	for _, k := range [][2]string{{"chart", "Mine"}, {"dashboard", "MineDash"}} {
		body := spec
		if k[0] == "dashboard" {
			body = dash
		}
		raw, _ := json.Marshal(map[string]any{"kind": k[0], "name": k[1], "owner": "vali", "spec": body, "version": 1})
		if err := e.srv.Store.(storage.SettingsStore).SetSetting(context.Background(), biObjKey(k[0], k[1]), string(raw)); err != nil {
			t.Fatal(err)
		}
	}
	own("eski obyekt egasi", vali, 1)
	foreign("yangi vali", e.again("vali", "Author"), 2)
}
