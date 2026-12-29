package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Konfigurator daraxtida reglament işi, almaşuv rejasi, yangilaş işlovi, hujjat kengaytmasi, maʼlumotlar töplami va
// diagramma körinadi; bosilsa xossalari, "Matn" da fayli oçiladi (0.63.3 gaça ular daraxtda yöq edi).
func TestUI_ConfiguratorTreeKinds(t *testing.T) {
	a := startApp(t)
	files := []struct{ group, kind, name, path, text string }{
		{"Datasets", "dataset", "ZzItems", "datasets/zz_items.yaml", "source: query\nquery: |\n  SELECT i.title AS title, COUNT(*) AS n FROM Catalog.Units AS i GROUP BY i.title\nmeasures:\n  total: {expr: \"SUM(n)\"}\n"},
		{"Charts", "chart", "ZzChart", "bi_charts/zz_chart.yaml", "dataset: ZzItems\ntype: table\ndimensions: [title]\nmeasures: [total]\n"},
		{"Exchange plans", "exchange_plan", "ZzPlan", "exchange_plans/zz_plan.yaml", "content: [Catalog.Units]\n"},
		{"Scheduled jobs", "scheduled_job", "ZzJob", "scheduled/zz_job.yaml", "schedule: \"30 2 * * *\"\nprocessor: ZzWork\nenabled: false\n"},
		{"Update handlers", "update_handler", "ZzUpdate", "updates/zz_update.yaml", "version: \"9.0\"\nprocessor: ZzWork\n"},
		{"Document extensions", "document_extension", "ZzExt", "extensions/zz_ext.yaml", "extends: Sale\nscript_inline: |\n  x := 1\n"},
		{"", "processor", "ZzWork", "processors/zz_work.yaml", "script_inline: |\n  log(\"ok\")\n"},
	}
	for _, f := range files {
		full := filepath.Join(a.schema, filepath.FromSlash(f.path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("kind: "+f.kind+"\nname: "+f.name+"\n"+f.text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)

	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("til", `(i18n.lang === "en" || (localStorage.setItem("irmoq_lang", "en"), location.reload(), false))`)
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5`)
	p.fill("daraxt qidiruvi", `document.getElementById("tree-search")`, "Zz")
	row := func(text string) string {
		return fmt.Sprintf(`[...document.querySelectorAll("#tree .tl")].find((e) => e.textContent === %q)`, text)
	}
	for _, f := range files[:6] {
		p.until(f.kind+" guruhi", row(f.group))
		p.click(f.name, row(f.name))
		p.until(f.name+" xossalari", fmt.Sprintf(`[...document.querySelectorAll("#objwin input[readonly]")].some((e) => e.value === %q)`, f.path))
		p.until(f.name+" fayli", fmt.Sprintf(`(openText(%q), true)`, f.path))
		p.until(f.name+" matni", fmt.Sprintf(`editor && editor.getModel() && editor.getModel().getValue().includes("name: %s")`, f.name))
	}
	p.click("reglament işi", row("ZzJob"))
	p.until("xossalar", `document.querySelector("#objwin input[readonly]")?.value === "ZzJob"`)
	p.screenshot("daraxt")
}
