package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Yuklagiç taniydigan har tur Konfigurator daraxtida bor yoki sababi bilan istisno (configuratorHidden). 0.63.3 gaça olti
// turning obyektlari daraxtda yöq edi: dataset, chart, exchange_plan, scheduled_job, update_handler, document_extension.
func TestConfiguratorTree_CoversLoaderKinds(t *testing.T) {
	js, err := os.ReadFile("ui/configurator.js")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(js), "const TREE_LAYOUT = [")
	layout, _, ok2 := strings.Cut(rest, "\n];")
	if !ok || !ok2 {
		t.Fatal("TREE_LAYOUT topilmadi")
	}
	known := map[string]bool{}
	for _, k := range metadata.KnownKinds() {
		known[k] = true
		_, inTree := configuratorFolder(k)
		reason := configuratorHidden[k]
		switch {
		case !inTree && reason == "":
			t.Errorf("%s: configuratorFolders da ham, configuratorHidden da ham yöq", k)
		case inTree && reason != "":
			t.Errorf("%s: ikkala röyxatda ham bor", k)
		case inTree && !strings.Contains(layout, `"`+k+`"`):
			t.Errorf("%s: ui/configurator.js TREE_LAYOUT da yöq", k)
		}
	}
	for _, f := range configuratorFolders {
		if !known[f.kind] {
			t.Errorf("%s: yuklagiç bunday turni bilmaydi", f.kind)
		}
		if got := metadata.InferKind(f.folder + "/x.yaml"); got != f.kind {
			t.Errorf("%s: papkasi %s, yuklagiç uni %q deb öqiydi", f.kind, f.folder, got)
		}
	}
	for _, lang := range []string{"en", "ru", "uz-Cyrl", "uz-Latn"} {
		var cat map[string]string
		data, err := os.ReadFile("ui/i18n/" + lang + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &cat); err != nil {
			t.Fatal(err)
		}
		for _, f := range configuratorFolders {
			m := regexp.MustCompile(`\b` + f.kind + `: "((?:nav|cfg|bi)\.[a-z_]+)"`).FindStringSubmatch(string(js))
			if cat["cfg.k_"+f.kind] == "" || m == nil || cat[m[1]] == "" {
				t.Errorf("%s: %s turining nomi yoki guruh nomi yöq", lang, f.kind)
			}
		}
	}
}

// kindsServer - oltala tur, ikkitasi yuklagiç qabul qiladigan boşqa nomli papkada.
func kindsServer(t *testing.T) (base, dir string, srv *Server, ts *httptest.Server) {
	t.Helper()
	dir = testutil.TempDir(t)
	for p, c := range map[string]string{
		"catalogs/items.yaml":            "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n",
		"documents/sale.yaml":            "kind: document\nname: Sale\nheader:\n  - {name: note, type: string, length: 20, optional: true}\n",
		"processors/work.yaml":           "kind: processor\nname: Work\nscript_inline: |\n  log(\"ok\")\n",
		"datasets/item_list.yaml":        "kind: dataset\nname: ItemList\nsource: query\nquery: |\n  SELECT i.title AS title, COUNT(*) AS n FROM Catalog.Items AS i GROUP BY i.title\nmeasures:\n  total: {expr: \"SUM(n)\"}\n",
		"bi_charts/item_chart.yaml":      "kind: chart\nname: ItemChart\ndataset: ItemList\ntype: table\ndimensions: [title]\nmeasures: [total]\n",
		"exchange_plans/branches.yaml":   "kind: exchange_plan\nname: Branches\ncontent: [Catalog.Items]\n",
		"scheduled/nightly.yaml":         "kind: scheduled_job\nname: Nightly\nschedule: \"30 2 * * *\"\nprocessor: Work\n",
		"scheduled_jobs/weekly.yaml":     "kind: scheduled_job\nname: Weekly\nschedule: \"30 2 * * 1\"\nprocessor: Work\n",
		"updates/fill_v2.yaml":           "kind: update_handler\nname: FillV2\nversion: \"2.0\"\nprocessor: Work\n",
		"document_extensions/extra.yaml": "kind: document_extension\nname: Extra\nextends: Sale\nscript_inline: |\n  x := 1\n",
	} {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	ts = testServerSQLiteReg(t, reg, nil, func(s *Server) { s.SchemaDir = dir; srv = s })
	return ts.URL + "/api/v1", dir, srv, ts
}

var newTreeKinds = []struct{ kind, name, path string }{
	{"dataset", "ItemList", "datasets/item_list.yaml"},
	{"chart", "ItemChart", "bi_charts/item_chart.yaml"},
	{"exchange_plan", "Branches", "exchange_plans/branches.yaml"},
	{"scheduled_job", "Nightly", "scheduled/nightly.yaml"},
	{"scheduled_job", "Weekly", "scheduled_jobs/weekly.yaml"},
	{"update_handler", "FillV2", "updates/fill_v2.yaml"},
	{"document_extension", "Extra", "document_extensions/extra.yaml"},
}

func TestConfiguratorTree_NewKindsOpen(t *testing.T) {
	base, _, _, _ := kindsServer(t)
	_, tree := doJSON(t, http.MethodGet, base+"/configurator/tree", nil)
	paths := map[string]string{}
	for _, g := range tree["groups"].([]any) {
		g := g.(map[string]any)
		for _, it := range g["items"].([]any) {
			it := it.(map[string]any)
			paths[g["kind"].(string)+"."+it["name"].(string)] = it["path"].(string)
		}
	}
	for _, k := range newTreeKinds {
		if got := paths[k.kind+"."+k.name]; got != k.path {
			t.Errorf("%s.%s: daraxtdagi yöl %q, kutilgan %q", k.kind, k.name, got, k.path)
			continue
		}
		if resp, b := doJSON(t, http.MethodGet, base+"/configurator/file?path="+url.QueryEscape(k.path), nil); resp.StatusCode != http.StatusOK {
			t.Errorf("%s: fayl oçilmadi: %d %v", k.path, resp.StatusCode, b)
		}
		resp, b := doJSON(t, http.MethodGet, base+"/configurator/object/"+k.kind+"/"+k.name, nil)
		if resp.StatusCode != http.StatusOK || b["path"] != k.path {
			t.Errorf("%s.%s xossalari: %d %v", k.kind, k.name, resp.StatusCode, b)
			continue
		}
		// Sinonim saqlanadi, sinonimi yöq turda esa oyna buni aytadi (saqlaş xato bermaydi).
		if b["synonyms_supported"] == true {
			if resp, b := doJSON(t, http.MethodPut, base+"/configurator/object/"+k.kind+"/"+k.name, map[string]any{"synonyms": map[string]any{"en": "New name"}}); resp.StatusCode != http.StatusOK {
				t.Errorf("%s.%s sinonimi: %d %v", k.kind, k.name, resp.StatusCode, b)
			}
		}
	}
}

func TestConfiguratorObject_NewKindsRename(t *testing.T) {
	base, dir, srv, _ := kindsServer(t)
	obj := base + "/configurator/objects/"
	if resp, b := doJSON(t, http.MethodPost, obj+"dataset/ItemList/rename", map[string]any{"name": "GoodsList"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("dataset: %d %v", resp.StatusCode, b)
	}
	if got := fileText(t, dir, "bi_charts/item_chart.yaml"); !strings.Contains(got, "dataset: GoodsList") {
		t.Errorf("diagrammadagi havola özgarmadi:\n%s", got)
	}
	// Holati bazada nom böyiça saqlanadi: nom özgarsa öçirilgan reglament işi özi yoqilib qolardi.
	ctx := context.Background()
	for _, key := range []string{"job_enabled:Nightly", "update_done:2.0:FillV2", nodeKey("Branches", "B1")} {
		if err := srv.setJobSetting(ctx, key, "false"); err != nil {
			t.Fatal(err)
		}
	}
	for _, o := range []string{"scheduled_job/Nightly", "update_handler/FillV2", "exchange_plan/Branches"} {
		if resp, b := doJSON(t, http.MethodPost, obj+o+"/rename", map[string]any{"name": "Other"}); resp.StatusCode != http.StatusConflict || b["code"] != "has_data" {
			t.Errorf("%s: %d %v (kutilgan 409 has_data)", o, resp.StatusCode, b)
		}
	}
	// Holati yöq iş boşqa papkada ham nomini özgartiradi, nusxa oladi va öçadi.
	if resp, b := doJSON(t, http.MethodPost, obj+"scheduled_job/Weekly/rename", map[string]any{"name": "Monday"}); resp.StatusCode != http.StatusOK || b["path"] != "scheduled_jobs/monday.yaml" {
		t.Errorf("Weekly: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, obj+"document_extension/Extra/copy", map[string]any{"name": "Extra2"}); resp.StatusCode != http.StatusCreated {
		t.Errorf("nusxa: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodDelete, obj+"document_extension/Extra2", nil); resp.StatusCode != http.StatusNoContent {
		t.Errorf("öçiriş: %d %v", resp.StatusCode, b)
	}
}
