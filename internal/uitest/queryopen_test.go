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

// Oçilgan sörovdagi bitta tahrir qolgan qismlarni jim buzmaydi: yöqoladigan şart aytiladi, tartib va nomlar birga özgaradi.
func TestUI_QueryConstructorEditKeepsRest(t *testing.T) {
	a := startApp(t)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("sahifa", `document.querySelectorAll("#tree .tl").length > 5`)
	p.do(`(window.said = [], window.yes = true, window.alert = (m) => { said.push(m); }, window.confirm = (m) => { said.push(m); return yes; }, loadQuerySchema())`)
	// edit - sörov oçiladi, act bajariladi; natija - oynadagi matn (probellar bittadan).
	p.do(`(window.edit = async (text, act) => {
		document.querySelectorAll(".cfg-overlay").forEach((e) => e.remove());
		said.length = 0; yes = true;
		const { q, error } = await qcLoad(text);
		if (error) return "oçilmadi: " + error;
		await openQueryConstructor((x) => { window.inserted = x; }, text, q);
		const R = document.querySelector(".qc-right"), set = (e, v, type) => { e.value = v; e.dispatchEvent(new Event(type || "input")); };
		await act({ R, set, field: (i) => R.querySelectorAll(".qc-field")[i], drop: (i) => document.querySelectorAll(".qc-tbhead")[i].querySelector("button").click() });
		return document.querySelector("[data-qc-sql]").textContent.replace(/\s+/g, " "); }, true)`)
	alias := `const e = [...field(0).querySelectorAll("input")].pop(); `
	const items = "FROM Catalog.Items AS i"
	for _, c := range []struct{ name, query, act, want, said string }{
		{"oraliq jadval, qoşimça şart qoladi", "SELECT i.title, r.quantity " + items + " LEFT JOIN Catalog.Items AS j ON j.id = i.id LEFT JOIN Document.Sale.rows AS r ON r.item = j.id AND r.quantity > 5",
			`drop(1)`, "SELECT i.title, r.quantity " + items + " LEFT JOIN Document.Sale.rows AS r ON r.item = i.id AND r.quantity > 5", ""},
		{"birinçi jadval, şart WHERE ga", "SELECT r.quantity " + items + " LEFT JOIN Document.Sale.rows AS r ON r.item = i.id AND (r.quantity > 5 OR r.quantity < 1)",
			`drop(0)`, "SELECT r.quantity FROM Document.Sale.rows AS r WHERE (r.quantity > 5 OR r.quantity < 1)", ""},
		{"ong tomondagi jadval", "SELECT i.title " + items + " INNER JOIN Catalog.Items AS j ON i.id = j.id WHERE i.unit = j.unit AND i.price BETWEEN 1 AND 2",
			`drop(1)`, "SELECT i.title " + items + " WHERE i.price BETWEEN 1 AND 2", "i.unit = j.unit"},
		{"HAVING dagi jadval", "SELECT i.title, COUNT(*) AS n " + items + " INNER JOIN Catalog.Items AS j ON i.id = j.id GROUP BY i.title HAVING MAX(j.price) > 1 AND COUNT(*) > 2",
			`drop(1)`, "SELECT i.title, COUNT(*) AS n " + items + " GROUP BY i.title HAVING COUNT(*) > 2", "MAX(j.price) > 1"},
		{"rad etilsa joyida", "SELECT i.title " + items + " INNER JOIN Catalog.Items AS j ON i.id = j.id WHERE i.unit = j.unit",
			`window.yes = false; drop(1)`, "SELECT i.title " + items + " INNER JOIN Catalog.Items AS j ON i.id = j.id WHERE i.unit = j.unit", "i.unit = j.unit"},
		{"tartib raqami songa", "SELECT 1, i.title " + items + " ORDER BY 1", `field(1).querySelector("button").click()`, "SELECT i.title, 1 " + items + " ORDER BY 2", ""},
		{"tartib raqami öçirilganda", "SELECT 2, i.title, 'a' " + items + " ORDER BY 1, 3", `[...field(0).querySelectorAll("button")].pop().click()`, "SELECT i.title, 'a' " + items + " ORDER BY 2", ""},
		{"yulduzça va tartib raqami", "SELECT *, 'a' AS z " + items + " ORDER BY 1", `field(1).querySelector("button").click()`, "SELECT *, 'a' AS z " + items + " ORDER BY 1", "ORDER BY"},
		{"qiymatdagi OR", "SELECT i.title " + items + " WHERE i.price = &N AND i.title = 'a'", `set(R.querySelectorAll(".rd-block")[1].querySelector("input"), "&N OR i.title = 'b'")`,
			"SELECT i.title " + items + " WHERE (i.price = &N OR i.title = 'b') AND i.title = 'a'", ""},
		{"TOTALS dagi nom", "SELECT i.kind, i.price AS total " + items + " TOTALS SUM(Total), COUNT(total) AS n BY OVERALL, kind",
			`const e = [...field(1).querySelectorAll("input")].pop(); set(e, "amount", "change"); set([...field(0).querySelectorAll("input")].pop(), "tur", "change")`,
			"SELECT i.kind AS tur, i.price AS amount " + items + " TOTALS SUM(amount), COUNT(amount) AS n BY OVERALL, tur", ""},
		{"tartibdagi nom, boşqa harf", "SELECT i.price AS p " + items + " ORDER BY P DESC", alias + `set(e, "pp", "change")`, "SELECT i.price AS pp " + items + " ORDER BY pp DESC", ""},
		{"band nom, boşqa harf", "SELECT i.price AS p, i.title AS q " + items, alias + `set(e, "Q", "change")`, "SELECT i.price AS p, i.title AS q " + items, ""},
		{"içma-iç agregat", "SELECT i.price + 1 AS p, COUNT(*) AS n " + items + " GROUP BY i.price + 1", `set(R.querySelector("[data-qc-raw]"), "SUM(ABS(i.price))")`,
			"SELECT SUM(ABS(i.price)) AS p, COUNT(*) AS n " + items, ""},
		{"agregat yozilib, qaytarildi", "SELECT i.price + 1 AS p, COUNT(*) AS n " + items + " GROUP BY i.price + 1", `const e = R.querySelector("[data-qc-raw]"); set(e, "SUM(i.price)"); set(e, "i.price + 2")`,
			"SELECT i.price + 2 AS p, COUNT(*) AS n " + items + " GROUP BY i.price + 2", ""},
		{"HAVING dagi guruh", "SELECT i.price AS p " + items + " GROUP BY i.price HAVING i.price > 0", `set(R.querySelector("[data-qc-agg]"), "MIN", "change")`,
			"SELECT MIN(i.price) AS p " + items + " GROUP BY i.price HAVING i.price > 0", ""},
		{"nomida nuqta bor taxallus", `SELECT "a..b".* FROM Catalog.Items AS "a..b"`, ``, `SELECT "a..b".* FROM Catalog.Items AS "a..b"`, ""},
	} {
		p.do(`edit(` + js(c.query) + `, async ({ R, set, field, drop }) => { ` + c.act + ` }).then((x) => { window.res = x; }, (e) => { window.res = "xato: " + e; })`)
		if got := p.str(`window.res`); got != c.want {
			t.Errorf("%s:\n%s\nkutilgan:\n%s", c.name, got, c.want)
		}
		if got := p.str(`said.join("|")`); (c.said == "") != (got == "") || !strings.Contains(got, c.said) {
			t.Errorf("%s: aytilgani %q, kutilgan %q", c.name, got, c.said)
		}
	}

	// Sinaşdagi katta butun son va __proto__ nomli parametr özgarmay ketadi.
	p.do(`(window.real = window.fetch, window.fetch = (u, o) => { if (String(u).endsWith("/api/v1/query")) window.sent = o.body; return real(u, o); }, true)`)
	p.do(`edit("SELECT i.title FROM Catalog.Items AS i WHERE 1 = &Big AND i.title = &__proto__", async ({ set }) => {
		for (const e of document.querySelectorAll("[data-qc-param]")) set(e, e.dataset.qcParam === "Big" ? "9007199254740993" : "z", "change");
		document.querySelector("[data-qc-run]").click(); })`)
	p.until("sinov tugadi", `!!document.querySelector("[data-qc-ok]")`)
	if got := p.str(`JSON.parse(sent).params.Big + " " + sent.includes('"__proto__":"z"')`); got != "9007199254740993 true" {
		t.Errorf("yuborilgan parametrlar: %s", p.str(`sent`))
	}

	// Jadval bilan ketadigan ifoda aytiladi (içki sörovdagi bir xil taxallus ham şu nomda), röyxat parametri IN'ning istalgan joyida.
	p.do(`edit("SELECT (SELECT r.n FROM &A(n int) AS r LIMIT 1) AS m, b.n FROM &B(n int) AS b LEFT JOIN &A(n int) AS r ON r.n = b.n", async ({ drop }) => { drop(1); })`)
	if got := p.str(`said.join("|")`); !strings.Contains(got, "SELECT r.n") {
		t.Errorf("öçadigan ustun aytilmadi: %q", got)
	}
	if got := p.str(`["(&N + 1)", "((&N))", "(1, (&N), 2)", "(1 - &N)", "(SELECT a, &N, b FROM T)", "(ROUND(&N, 1))"].map((s) => (qcInList("x IN " + s, "N") ? 1 : 0)).join("")`); got != "011000" {
		t.Errorf("röyxat elementi: %s", got)
	}
	if got := p.str(`qcListParam({ tables: [] }, "SELECT 1 WHERE x IN (0, &Ns)", "Ns") + qcListParam({ tables: [] }, "SELECT 1 WHERE x in (LOWER(TRIM(LOWER(TRIM('A')))), &ns)", "Ns") + qcListParam({ tables: [] }, "SELECT 1 WHERE x IN (LOWER(&Ns), 'b')", "Ns") + qcListParam({ tables: [] }, "SELECT 1 WHERE x IN (SELECT y FROM T WHERE z = &Ns)", "Ns") + " " + JSON.stringify(qcJSON('[1, -2.50, "01", 1e3, -1.25E+1, 5e-3]')) + " " + (() => { try { return JSON.stringify(qcJSON("[01]")); } catch (e) { return "xato"; } })() + ((s) => qcPlain(s) === s ? "" : " uzun")("0." + "0".repeat(40000) + "1e0")`); got != `["..."]["..."] ["1","-2.50","01","1000","-12.5","0.005"] xato` {
		t.Errorf("röyxat parametri: %s", got)
	}

	// Qöyişdan oldin server tekşiradi: buzilgan sörov faqat rozilik bilan qöyiladi.
	p.do(`edit("SELECT i.price AS p FROM Catalog.Items AS i TOTALS SUM(p) BY OVERALL", async ({ R, set }) => { window.inserted = ""; yes = false; set(R.querySelector('[data-qc-part="totals"]'), "SUM(gone) BY OVERALL"); })`)
	p.click("qöyiş", `document.querySelector("[data-qc-insert]")`)
	p.until("xato aytildi", `said.length === 1 && said[0].includes("gone") && !!document.querySelector(".qc-box") && inserted === ""`)
	p.do(`(yes = true)`)
	p.click("qöyiş", `document.querySelector("[data-qc-insert]")`)
	p.until("rozilik bilan qöyildi", `!document.querySelector(".qc-box") && inserted.includes("SUM(gone)")`)
}

// Kursordagi sörovni topiş va joyiga qaytariş: qoşni satr, izoh ortidagi `+`, öqib bölmaydigan matn va boşqa fayl.
func TestUI_QueryConstructorPlace(t *testing.T) {
	const text = "SELECT i.title AS t FROM Catalog.Items AS i"
	a := startAppWith(t, func(dir string) {
		for name, s := range map[string]string{
			"processors/z_a.yaml": "kind: processor\nname: ZA\nscript_inline: |\n  x := \"prefix\" + /* c */ (\"" + text + "\")\n  a := \"" + text + "\"; b := \"unrelated\"\n  c := \"\\x53ELECT i.title FROM Catalog.Items AS i\"\n  n := len(query.run(\"" + text + "\")) + 1\n",
			"processors/z_b.yaml": "kind: processor\nname: ZB\nscript_inline: |\n  keep := 1\n",
			"reports/z_e.yaml":    "kind: report\nname: ZE\nquery: >\n  " + text + "\n",
			"reports/z_f.yaml":    "kind: report\nname: ZF\nquery: |  # izoh\n  " + text + "\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("sahifa", `document.querySelectorAll("#tree .tl").length > 5`)
	p.do(`(window.said = [], window.alert = (m) => { said.push(m); }, window.confirm = (m) => { said.push(m); return true; }, true)`)
	open := func(name string) {
		t.Helper()
		p.until(name, `openText(`+js(name)+`).then(() => (window.srcWas = editor.getValue(), editor.getValue().includes("name: Z")))`)
	}
	refused := func(what string, line, column int, key string) {
		t.Helper()
		p.do(fmt.Sprintf(`(said.length = 0, editor.setPosition({ lineNumber: %d, column: %d }), openCodeQuery(editor))`, line, column))
		if got := p.str(`said.length + " " + (said[0] || "").includes(t(` + js(key) + `)) + " " + !!document.querySelector(".qc-box")`); got != "1 true false" {
			t.Errorf("%s: %s %s", what, got, p.str(`JSON.stringify(said)`))
		}
	}
	at := func(line, column int) string {
		return p.str(fmt.Sprintf(`(editor.setPosition({ lineNumber: %d, column: %d }), (queryAt(editor) || {}).text || "yöq")`, line, column))
	}
	open("processors/z_a.yaml")
	refused("izoh ortidagi +", 4, 50, "cfg.qc_no_concat")
	refused("maxsus belgi", 6, 15, "cfg.qc_no_string")
	if got := at(5, 65); got != "yöq" {
		t.Errorf("boşqa satrda turib qoşni sörov topildi: %s", got)
	}
	if got := at(5, 4); got != text {
		t.Errorf("qatordagi yagona sörov: %s", got)
	}
	if got := at(7, 30); got != text || p.str(`String(queryAt(editor).concat)`) != "false" {
		t.Errorf("çaqiruv ortidagi + ulaş emas: %s", got)
	}
	open("reports/z_e.yaml")
	refused("query: >", 4, 5, "cfg.qc_no_folded")
	open("reports/z_f.yaml")
	if got := at(4, 5); got != text {
		t.Errorf("izohli sarlavha: %s", got)
	}

	// Oyna oçiq turganda boşqa fayl oçildi: sörov unga yozilmaydi, oyna va undagi iş qoladi.
	open("processors/z_a.yaml")
	p.do(`(said.length = 0, editor.setPosition({ lineNumber: 5, column: 20 }), openCodeQuery(editor))`)
	p.until("oçildi", `!!document.querySelector("[data-qc-limit]")`)
	p.do(`(document.querySelector("[data-qc-limit]").value = "7", document.querySelector("[data-qc-limit]").dispatchEvent(new Event("input")), true)`)
	open("processors/z_b.yaml")
	p.do(`(document.querySelector("[data-qc-insert]").click(), true)`)
	p.until("aytildi", `said.length === 1 && said[0] === t("cfg.format_changed") && !!document.querySelector(".qc-box")`)
	if p.str(`String(editor.getValue() === srcWas)`) != "true" {
		t.Errorf("boşqa fayl özgardi: %s", p.str(`editor.getValue()`))
	}
	open("processors/z_a.yaml")
	p.do(`(document.querySelector("[data-qc-insert]").click(), true)`)
	p.until("öz joyiga tuşdi", `!document.querySelector(".qc-box") && editor.getValue().includes("LIMIT 7") && editor.getValue().includes("b := \"unrelated\"")`)
}

// Röyxat va jadval parametri (O100, O101): ustunlari körinadi, sinovda qiymati JSON bilan beriladi, matn özgarmaydi.
func TestUI_QueryConstructorRowsParam(t *testing.T) {
	const query = "SELECT r.item.title AS t, SUM(r.qty) AS qty, COUNT(*) AS n FROM &Rows(item Catalog.Items, qty decimal(15,3), n int) AS r LEFT JOIN Catalog.Items AS i ON i.id = r.item WHERE r.n IN (&Ids) GROUP BY r.item.title"
	a := startApp(t)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("sahifa", `document.querySelectorAll("#tree .tl").length > 5`)
	p.until("oçildi", `(window.opening ||= qcLoad(`+js(query)+`).then((r) => { window.failed = r.error || ""; openQueryConstructor((now) => { window.put = now; return true; }, `+js(query)+`, r.q); })) && !!document.querySelector('[data-qc-col="r.qty"]')`)
	if got := p.str(`failed + ["Rows", "Ids"].map((n) => document.querySelector('[data-qc-param="' + n + '"]').placeholder).join(" ")`); got != `[{"item":"...","qty":"...","n":"..."}] ["..."]` {
		t.Errorf("namunalar: %s", got)
	}
	try := func(rows, ids, want string) {
		t.Helper()
		for name, v := range map[string]string{"Rows": rows, "Ids": ids} {
			p.do(`((e) => { e.value = ` + js(v) + `; e.dispatchEvent(new Event("change")); })(document.querySelector('[data-qc-param="` + name + `"]'))`)
		}
		p.click("sinaş", `document.querySelector("[data-qc-run]")`)
		p.until("javob", `!!document.querySelector(".qc-result .err, .qc-result .ok")`)
		if got := p.str(`document.querySelector(".qc-result").textContent`); !strings.Contains(got, want) {
			t.Errorf("Rows=%s Ids=%s\n%q kutilgan: %q", rows, ids, want, got)
		}
	}
	try(`[{"item": null, "qty": 1.10, "n": 9007199254740993}, {"item": null, "qty": "2", "n": 9007199254740992}]`, `["9007199254740993"]`, "1.1001") // JS sonni yaxlitlasa ikkalasi ham topilmaydi yoki ikkalasi topiladi
	p.expectError("400")
	try(`[{"item": null,`, `[1]`, "&Rows: ")
	try(`[{"item": null, "qty": 1}]`, `[1]`, "1-qatorda")
	// Sanaga öxşagan matn ham qiymat: qayta çizişda öçmaydi.
	ids, distinct := `document.querySelector('[data-qc-param="Ids"]')`, `[...document.querySelectorAll(".qc-right input[type=checkbox]")].at(-1)`
	p.do(`((e) => { e.value = "2026-01-01"; e.dispatchEvent(new Event("change")); })(` + ids + `)`)
	p.click("DISTINCT", distinct)
	p.click("DISTINCT", distinct)
	if got := p.str(ids + `.value`); got != "2026-01-01" {
		t.Errorf("kiritilgan matn öçdi: %q", got)
	}
	p.click("qöyiş", `document.querySelector("[data-qc-insert]")`)
	p.until("matn öziniki", `window.put === `+js(query))

	// Sana ustuni: amal IN, =, yana IN bölsa yozilgan sanalar röyxati qoladi, sana maydonining öz qiymati esa tozalanadi.
	const dates = "SELECT s.number AS n FROM Document.Sale AS s WHERE s.date IN (&Days)"
	p.until("sanalar", `(window.second ||= qcLoad(`+js(dates)+`).then((r) => { openQueryConstructor(() => true, `+js(dates)+`, r.q); })) && !!document.querySelector('[data-qc-param="Days"]')`)
	days, op := `document.querySelector('[data-qc-param="Days"]')`, `document.querySelector('[data-qc-op="s.date"]')`
	set := func(el, v string) {
		p.do(`((e) => { e.value = ` + js(v) + `; e.dispatchEvent(new Event("change")); })(` + el + `)`)
	}
	const list = `["2026-01-01T12:00:00Z"]`
	set(days, list)
	set(op, "=")
	if got := p.str(days + `.type`); got != "date" {
		t.Fatalf("sana maydoni kutilgan: %s", got)
	}
	set(op, "IN")
	if got := p.str(days + `.value`); got != list {
		t.Errorf("röyxat öçdi: %q", got)
	}
	set(op, "=")
	set(days, "2026-02-03")
	set(op, "IN")
	if got := p.str(days + `.value`); got != "" {
		t.Errorf("sana röyxatda qoldi: %q", got)
	}
}
