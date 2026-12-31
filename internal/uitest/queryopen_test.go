package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// repoQueries - repozitoriydagi hamma sörov: YAML `query:` qiymatlari va skriptlar (undagi satrlarni sahifaning özi topadi).
func repoQueries(t *testing.T) (queries, scripts []map[string]string) {
	t.Helper()
	add := func(file, key, text string) {
		m := map[string]string{"file": file, "text": text}
		if key == "query" {
			queries = append(queries, m)
		} else if strings.Contains(text, "SELECT") {
			scripts = append(scripts, m)
		}
	}
	var walk func(file, key string, n *yaml.Node)
	walk = func(file, key string, n *yaml.Node) {
		switch n.Kind {
		case yaml.ScalarNode:
			add(file, key, n.Value)
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				walk(file, n.Content[i].Value, n.Content[i+1])
			}
		default:
			for _, c := range n.Content {
				walk(file, key, c)
			}
		}
	}
	for _, dir := range []string{"configs", "examples", "packages", "cmd"} {
		err := filepath.WalkDir(filepath.Join("..", "..", dir), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			ext := filepath.Ext(path)
			if ext != ".yaml" && ext != ".tengo" {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			text := strings.ReplaceAll(string(data), "\r\n", "\n")
			if ext == ".tengo" {
				add(path, "", text)
				return nil
			}
			var doc yaml.Node
			if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			walk(path, "", &doc)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return queries, scripts
}

// O91: repozitoriydagi HAR sörov konstruktorda oçiladi va undan yasalgan matn öşa sörovning özi (server daraxtni solişturadi).
// Oçilmasligi mumkin bölgani - faqat bölaklardan qöşilgan matn, u alohida sanaladi.
func TestUI_QueryConstructorOpensAll(t *testing.T) {
	queries, scripts := repoQueries(t)
	hard := []string{
		"SELECT * FROM Catalog.Items", "SELECT i.*, 1 AS one FROM Catalog.Items i", "SELECT title FROM Catalog.Items WHERE NOT deleted",
		"SELECT i.title AS \"Order\", i.id AS \"Ҳужжат №\" FROM Catalog.\"Items\" AS i ORDER BY \"Order\" DESC, 2 LIMIT 0",
		"SELECT i.title AS t FROM Catalog.Items AS i WHERE i.a = 1 OR i.b = 2", "SELECT i.title AS t FROM Catalog.Items AS i WHERE i.a = 1 AND (i.b = 2 AND i.c = 3)",
		"SELECT i.title AS t FROM Catalog.Items AS i WHERE (i.a = 1 AND i.b = 2) OR NOT (i.c = 3 AND i.d BETWEEN 1 AND &Сана)",
		"SELECT i.title AS t FROM Catalog.Items AS i WHERE i.title = 'a -- b ''c'' &d /* e */' -- izoh\n/* yana\nizoh */ AND i.id NOT IN (SELECT r.item FROM Document.Sale.rows AS r)",
		"SELECT i.kind AS k, 'Jami' AS c, i.kind + 'x' AS kx, SUM(i.a) / COUNT(DISTINCT i.b) AS s FROM Catalog.Items AS i GROUP BY i.kind, i.extra HAVING COUNT(*) > 1",
		"SELECT i.kind AS k FROM Catalog.Items AS i GROUP BY i.kind", "SELECT COUNT(*) AS n FROM Catalog.Items AS i HAVING COUNT(*) > 1",
		"SELECT ROW_NUMBER() OVER (PARTITION BY i.kind ORDER BY i.title DESC) AS n, CAST(i.a AS decimal(15,2)) AS c, CASE WHEN i.a > 0 THEN 1 ELSE 0 END AS f FROM Catalog.Items AS i",
		"SELECT s.item, s.period FROM Register.Stock.Turnover(&From, NULL, MONTH, item = &I AND warehouse IS NOT NULL) AS s RIGHT OUTER JOIN Catalog.Items AS i ON i.id = s.item AND (i.a = 1 OR i.b = 2)",
		"SELECT l.account AS a FROM Ledger.Main.Balance(NULL, Items, Counterparties, account = &A) AS l FULL JOIN (SELECT x.id AS id FROM Catalog.Items AS x ORDER BY x.id LIMIT 3) AS q ON q.id = l.account",
		"(SELECT i.title AS t, sum(i.a) s FROM Catalog.Items i GROUP BY i.title) ORDER BY SUM(i.a) LIMIT 10 OFFSET 9007199254740993 TOTALS SUM(s) AS s BY OVERALL, t HIERARCHY;",
	}
	for i, q := range hard {
		queries = append(queries, map[string]string{"file": fmt.Sprint("murakkab ", i), "text": q})
	}
	a := startApp(t)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("sahifa", `document.querySelectorAll("#tree .tl").length > 5`)
	p.do(`(window.repo = { queries: ` + js(queries) + `, scripts: ` + js(scripts) + ` }, true)`)
	p.until("hammasi öqildi", `(window.started ||= (async () => {
		await loadQuerySchema();
		const all = [...repo.queries], out = { n: 0, joined: 0, bad: [] };
		for (const s of repo.scripts) for (const x of tengoStrings(s.text)) {
			const raw = s.text.slice(x.from, x.to), text = x.quote === "`+"`"+`" ? raw : JSON.parse('"' + raw + '"');
			if (!QC_SELECT.test(text)) continue;
			if (/\+\s*$/.test(s.text.slice(0, x.from - 1)) || /^\s*\+/.test(s.text.slice(x.to + 1))) out.joined++; else all.push({ file: s.file, text });
		}
		const one = async (x) => { const r = await qcLoad(x.text); out.n++; if (r.error) out.bad.push(x.file + ": " + r.error + "\n" + x.text); };
		for (let i = 0; i < all.length; i += 8) await Promise.all(all.slice(i, i + 8).map(one));
		window.repoDone = out; })(), !!window.repoDone)`)
	if bad := p.str(`repoDone.bad.join("\n\n")`); bad != "" {
		t.Errorf("oçilmagan sörovlar:\n%s", bad)
	}
	t.Logf("oçildi: %s, bölaklardan qöşilgan: %s", p.str(`repoDone.n`), p.str(`repoDone.joined`))
	if p.str(`repoDone.n > 100`) != "true" {
		t.Errorf("sörovlar topilmadi: %s", p.str(`repoDone.n`))
	}
	p.until("UNION rad etiladi", `qcLoad("SELECT i.id AS id FROM Catalog.Items AS i UNION SELECT i.id AS id FROM Catalog.Items AS i").then((r) => r.error === t("cfg.qc_no_union") && !r.q)`)
	p.until("satrdagi yangi qator", `qcLoad("SELECT 'a\nb' AS x FROM Catalog.Items").then((r) => r.error === t("cfg.qc_no_newline"))`)
}

// O91: oçilgan sörovni oynada tahrirlaş va joyiga qaytariş - hisobot, YAML `query:` bloki va skriptdagi satr.
func TestUI_QueryConstructorEdit(t *testing.T) {
	const query = "-- qoldiq\nSELECT s.item.title AS title, s.item, SUM(s.quantity_balance) AS qty\nFROM Register.Stock.Balance(&AsOf, item = &Wh) AS s\nWHERE NOT s.item.deleted AND (s.quantity_balance > 1 OR s.quantity_balance < 0)\nGROUP BY s.item.title, s.item\nHAVING SUM(s.quantity_balance) <> 0\nORDER BY 3 DESC\nTOTALS SUM(qty) BY OVERALL\n"
	const script = "  // \"SELECT izoh\"\n  a := query.run(\"SELECT i.title AS t FROM Catalog.Items AS i WHERE i.id = &Id\", {Id: 1})\n  b := query.run(\"SELECT i.title AS t FROM Catalog.\" + \"Items AS i\", {})\n"
	a := startAppWith(t, func(dir string) {
		for name, text := range map[string]string{
			"reports/query_test.yaml":      "kind: report\nname: QueryTest\nquery: |\n  " + strings.ReplaceAll(strings.TrimSpace(query), "\n", "\n  ") + "\n",
			"processors/query_script.yaml": "kind: processor\nname: QueryScript\nscript_inline: |\n" + script,
		} {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("sahifa", `document.querySelectorAll("#tree .tl").length > 5`)
	p.do(`(window.said = [], window.alert = (m) => { said.push(m); }, window.confirm = (m) => { said.push(m); return true; }, true)`)
	const (
		sql    = `document.querySelector("[data-qc-sql]")?.textContent`
		insert = `document.querySelector("[data-qc-insert]")`
		box    = `document.querySelector(".qc-box")`
	)
	col := func(expr string) string { return `document.querySelector('[data-qc-col="` + expr + `"]')` }
	fill := func(el, v string) string {
		return `((e) => { e.value = ` + js(v) + `; e.dispatchEvent(new Event("input")); })(` + el + `)`
	}

	// Hisobot: özgartirilmasa matn harfma-harf öziniki, savol ham berilmaydi.
	p.until("hisobot", `openReportDesigner("QueryTest").then(() => !!rd && !!rdQueryEditor)`)
	p.do(`(window.before = rd.p.query, true)`)
	p.click("konstruktor", `document.querySelector("[data-qc-open]")`)
	p.until("oçildi", `!!`+box+` && !!document.querySelector('[data-qc-part="having"]') && !!document.querySelector('[data-qc-part="totals"]') && document.querySelectorAll('.qc-right [data-qc-raw]').length === 2`)
	p.screenshot("opened")
	p.click("qöyiş", insert)
	p.until("matn joyida", `!`+box+` && rd.p.query === before && said.length === 0`)

	// Maydon olindi: tartib raqami nomga almaşdi, guruh ham tuzaldi; qolgan hamma qism joyida.
	p.click("konstruktor", `document.querySelector("[data-qc-open]")`)
	p.until("oçildi", `!!`+col("s.item")+` && `+col("s.item")+`.checked`)
	p.click("ombor olindi", col("s.item"))
	p.do(fill(`document.querySelectorAll('.qc-right [data-qc-raw]')[0]`, "s.item.deleted = FALSE OR s.item.price > 1"))
	want := "-- qoldiq\nSELECT\n  s.item.title AS title,\n  SUM(s.quantity_balance) AS qty\nFROM Register.Stock.Balance(&AsOf, item = &Wh) AS s\n" +
		"WHERE (s.item.deleted = FALSE OR s.item.price > 1)\n  AND (s.quantity_balance > 1 OR s.quantity_balance < 0)\nGROUP BY s.item.title\nHAVING SUM(s.quantity_balance) <> 0\nORDER BY qty DESC\nTOTALS SUM(qty) BY OVERALL"
	if got := p.str(sql); got != want {
		t.Errorf("matn:\n%s\nkutilgan:\n%s", got, want)
	}
	p.do(fill(`document.querySelectorAll('.qc-right [data-qc-raw]')[0]`, "NOT s.item.deleted"))
	p.do(fill(`document.querySelector('[data-qc-param="Wh"]')`, "00000000-0000-0000-0000-000000000001"))
	p.do(`document.querySelector('[data-qc-param="Wh"]').dispatchEvent(new Event("change"))`)
	p.click("sinaş", `document.querySelector("[data-qc-run]")`)
	p.until("parametrlar maydoni", `document.querySelector('[data-qc-param="AsOf"]').type === "date" && document.querySelector('[data-qc-param="Wh"]').type === "text" && !!document.querySelector("[data-qc-ok]")`)
	p.click("qöyiş", insert)
	p.until("matn almaşdi", `rd.p.query.includes("ORDER BY qty DESC") && !rd.p.query.includes("s.item,") && said.length === 0`)

	// Skript: kursor satr içida; parametr qöşilsa aytiladi, qolgan kod özgarmaydi.
	p.until("skript", `openText("processors/query_script.yaml").then(() => !!(editor && editor.getModel()))`)
	at := func(line, column int) {
		p.do(fmt.Sprintf(`(window.srcWas = editor.getValue(), said.length = 0, editor.setPosition({ lineNumber: %d, column: %d }), openCodeQuery(editor), true)`, line, column))
	}
	at(5, 40)
	p.until("oçildi", col("i.title")+`?.checked`)
	p.click("qöyiş", insert)
	p.until("skript joyida", `!`+box+` && editor.getValue() === srcWas`)
	at(5, 4)
	p.until("oçildi", col("i.title")+`?.checked`)
	p.click("şart", `document.querySelector('[data-qc-where="i.unit"]')`)
	p.click("qöyiş", insert)
	p.until("skriptga tuşdi", `editor.getValue() === srcWas.replace('"SELECT i.title AS t FROM Catalog.Items AS i WHERE i.id = &Id"', "`+"`"+`SELECT\n    i.title AS t\n  FROM Catalog.Items AS i\n  WHERE i.id = &Id\n    AND i.unit = &Unit`+"`"+`") && said.length === 1 && said[0].includes("Unit")`)
	at(10, 40)
	p.until("bölaklardan qöşilgan", `said.length === 1 && said[0].includes(t("cfg.qc_no_concat")) && !`+box+` && editor.getValue() === srcWas`)

	// YAML `query:` bloki.
	p.until("hisobot fayli", `openText("reports/query_test.yaml").then(() => editor.getValue().includes("name: QueryTest"))`)
	at(6, 5)
	p.until("oçildi", col("s.item")+`?.checked`)
	p.click("takrorsiz", `document.querySelector(".qc-right .rd-check input[type=checkbox]:not([data-x])")`)
	p.do(`(document.querySelector("[data-qc-limit]").value = "7", document.querySelector("[data-qc-limit]").dispatchEvent(new Event("input")), true)`)
	p.click("qöyiş", insert)
	p.until("blok almaşdi", `editor.getValue().startsWith("kind: report\nname: QueryTest\nquery: |\n  -- qoldiq\n  SELECT") && editor.getValue().includes("\n  LIMIT 7\n  TOTALS SUM(qty) BY OVERALL")`)
}
