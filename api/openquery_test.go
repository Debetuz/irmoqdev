package api

import (
	"net/http"
	"testing"
)

// O91: sörov konstruktorga oçiladi, parametr turlari sxemadan; oçib bölmaydigani - sababi bilan, buzug'i - 400.
func TestOpenQuery(t *testing.T) {
	onDebugServers(t, func(e debugEnv, _, _ string) {
		const text = "SELECT c.title AS t FROM Catalog.Clients AS c WHERE c.credit > &Min AND c.vip = &Vip"
		b, _ := e.ok("oçiş", http.MethodPost, "configurator/query", map[string]any{"text": text, "same": "select c.title t from Catalog.Clients c where c.credit > &Min and c.vip = &Vip"})
		params := b["params"].(map[string]any)
		if b["same"] != true || params["Min"] != "decimal(15,2)" || params["Vip"] != "bool" {
			e.t.Errorf("javob: %v", b)
		}
		if b, _ = e.ok("farq", http.MethodPost, "configurator/query", map[string]any{"text": text, "same": text + " LIMIT 1"}); b["same"] != false {
			e.t.Errorf("farq sezilmadi: %v", b)
		}
		// Sxemada yöq nom oçişga xalal bermaydi: uni konstruktorda tuzatiş mumkin.
		if b, _ = e.ok("nomaʼlum", http.MethodPost, "configurator/query", map[string]any{"text": "SELECT x.y AS z FROM Catalog.Gone AS x"}); b["query"] == nil || b["error"] == nil {
			e.t.Errorf("nomaʼlum jadval: %v", b)
		}
		if b, _ = e.ok("union", http.MethodPost, "configurator/query", map[string]any{"text": "SELECT a FROM T UNION SELECT b FROM U"}); b["reason"] != "union" || b["query"] != nil {
			e.t.Errorf("union: %v", b)
		}
		if resp, bad := doJSON(e.t, http.MethodPost, e.ts.URL+"/api/v1/configurator/query", map[string]any{"text": "SELECT a FROM"}); resp.StatusCode != http.StatusBadRequest {
			e.t.Errorf("buzuq sörov: %d %v", resp.StatusCode, bad)
		}
	})
}
