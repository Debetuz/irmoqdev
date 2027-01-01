package api

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Millionlik butun son faylga son bölib tuşadi ("1.234567e+06" matni emas); fonda tayyorlangan faylning xatosi ham
// qaysi katak uzun ekanini aytadi.
func TestSQLite_ReportXLSXBigNumbers(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/counters.yaml": rvFile("kind: catalog\nname: Counters\nattributes:\n  - {name: title, type: string}\n  - {name: n, type: int64}\n  - {name: small, type: int}\n"),
		"reports/counters.yaml":  rvFile("kind: report\nname: Counters\nquery: |\n  SELECT c.title AS title, c.n AS n, c.small AS small, c.small * 2 AS twice FROM Catalog.Counters AS c\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, fixedNow, nil)
	add := func(title string, n any) {
		t.Helper()
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Counters", map[string]any{"title": title, "n": n, "small": 1234567}); resp.StatusCode != http.StatusCreated {
			t.Fatalf("yozuv: %d %v", resp.StatusCode, b)
		}
	}
	add("a", 123456789012)
	resp, err := http.Get(ts.URL + "/api/v1/reports/Counters?format=xlsx&lang=ru")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	f, err := zr.Open("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	sheet, _ := io.ReadAll(f)
	for _, want := range []string{"<v>123456789012</v>", "<v>1234567</v>", "<v>2469134</v>"} {
		if !strings.Contains(string(sheet), want) {
			t.Errorf("varaqda %s yöq: %s", want, sheet)
		}
	}

	add(strings.Repeat("a", 32768), 1)
	resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/reports/Counters/export?lang=ru", nil)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("eksport: %d %v", resp.StatusCode, b)
	}
	for i := 0; i < 100; i++ {
		_, j := doJSON(t, http.MethodGet, ts.URL+"/api/v1/background/"+b["job"].(string), nil)
		if j["state"] == "running" {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		info, _ := j["info"].(map[string]any)
		cell, _ := info["cell"].(map[string]any)
		if j["state"] != "failed" || j["code"] != "cell_too_long" || cell["column"] != "title" {
			t.Errorf("fon xatosi: %v", j)
		}
		return
	}
	t.Fatal("eksport tugamadi")
}

// Sörov hisobotining jami qatorlari (TOTALS: guruhlar va umumiy) Excel fayliga ham tuşadi, qatorlar ekrandagi tartibda.
// Guruh nomi - havola bölsa nomi bilan. Avval faylda faqat batafsil qatorlar bor edi.
func TestSQLite_ReportXLSXQueryTotals(t *testing.T) {
	const query = "query: |\n  SELECT i.grp AS grp, i.title AS title, i.qty AS qty, i.price AS price FROM Catalog.Things AS i ORDER BY i.title\n"
	one := strings.Replace(query, "ORDER BY", "WHERE i.qty > 5 ORDER BY", 1)
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/groups.yaml": rvFile("kind: catalog\nname: Groups\nattributes:\n  - {name: title, type: string}\n"),
		"catalogs/things.yaml": rvFile("kind: catalog\nname: Things\nattributes:\n  - {name: title, type: string}\n  - {name: grp, type: ref, ref: Catalog.Groups}\n  - {name: qty, type: int}\n  - {name: price, type: decimal, precision: 20, scale: 2}\n"),
		"reports/all.yaml":     rvFile("kind: report\nname: All\n" + query + "  TOTALS SUM(qty) AS qty, SUM(price) AS price, COUNT(title) AS n BY OVERALL, grp\n"),
		"reports/many.yaml":    rvFile("kind: report\nname: Many\n" + query + "  TOTALS COUNT(*) AS n, MAX(qty) AS top, AVG(qty) AS qty, COUNT(grp) AS g, MIN(title) AS title BY OVERALL, grp\n"),
		"reports/none.yaml":    rvFile("kind: report\nname: None\nquery: |\n  SELECT i.title AS title FROM Catalog.Things AS i WHERE i.qty < 0\n  TOTALS COUNT(*) AS n BY OVERALL\n"),
		"reports/groups.yaml":  rvFile("kind: report\nname: OnlyGroups\n" + query + "  TOTALS SUM(qty) AS qty BY grp\n"),
		// Guruh ustuni öçiq opsiya bilan yaşirilgan (hamma qatorda qiymati bir xil).
		"constants/c.yaml": rvFile("kind: constants\nconstants:\n  - name: use_groups\n    type: bool\n    default: false\n    feature:\n      hides: [Report.Hidden.grp, Report.Bare.grp, Report.Option.price, Report.Source.qty, Report.Lone.grp]\n"),
		// Yaşirilgan ustunning öz jamlanmasi (top) u bilan birga ketadi, boşqasining unga nomdoş jamlanmasi öz ustunida qoladi.
		"reports/option.yaml": rvFile("kind: report\nname: Option\n" + strings.Replace(query, "ORDER BY", "WHERE i.qty = 5 ORDER BY", 1) + "  TOTALS SUM(qty) AS price, MAX(price) AS top, COUNT(*) AS n BY OVERALL, grp\n"),
		"reports/source.yaml": rvFile("kind: report\nname: Source\n" + strings.Replace(query, "ORDER BY", "WHERE i.qty = 5 ORDER BY", 1) + "  TOTALS SUM(qty) AS price, MAX(price) AS top BY OVERALL, grp\n"),
		"reports/alias.yaml":  rvFile("kind: report\nname: Alias\n" + query + "  TOTALS SUM(qty) AS price, MAX(title) AS title, COUNT(title) AS n BY OVERALL, grp\n"),
		"reports/alias2.yaml": rvFile("kind: report\nname: AliasTwo\n" + query + "  TOTALS SUM(qty) AS price, MAX(qty) AS qty BY OVERALL, grp\n"),
		"reports/lone.yaml":   rvFile("kind: report\nname: Lone\nquery: |\n  SELECT i.grp AS grp FROM Catalog.Things AS i WHERE i.qty > 5\n  TOTALS COUNT(grp) AS n BY grp, OVERALL\n"),
		"reports/hidden.yaml": rvFile("kind: report\nname: Hidden\n" + one + "  TOTALS SUM(qty) AS qty BY OVERALL, grp\n"),
		"reports/bare.yaml":   rvFile("kind: report\nname: Bare\ncolumn_synonyms: {grp: {ru: Группа}}\n" + strings.Replace(one, " i.title AS title,", "", 1) + "  TOTALS SUM(qty) AS qty, SUM(price) AS price BY OVERALL, grp\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, fixedNow, nil)
	add := func(cat string, rec map[string]any) string {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/"+cat, rec)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("yozuv: %d %v", resp.StatusCode, b)
		}
		return b["id"].(string)
	}
	fruit, veg := add("Groups", map[string]any{"title": "Meva"}), add("Groups", map[string]any{"title": "Sabzavot"})
	for _, x := range [][3]any{{"a", fruit, 1000000}, {"b", veg, 5}, {"c", fruit, 234567}} {
		add("Things", map[string]any{"title": x[0], "grp": x[1], "qty": x[2], "price": "1000000000000.25"})
	}
	get := func(path string) string {
		t.Helper()
		resp, err := http.Get(ts.URL + "/api/v1/reports/" + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		rows, err := xlsx.Read(body, 100)
		if err != nil {
			t.Fatalf("%s: %d %v %.300s", path, resp.StatusCode, err, body)
		}
		var out []string
		if name, _, _ := strings.Cut(path, "?"); slices.Contains([]string{"Bare", "Option", "Source", "Alias", "AliasTwo", "Lone"}, name) {
			out = append(out, strings.Join(rows[0], "|"))
		}
		for _, r := range rows[1:] {
			out = append(out, strings.TrimRight(strings.Join(r, "|"), "|"))
		}
		return strings.Join(out, "\n")
	}
	const p = "1000000000000.25"
	for _, c := range []struct{ path, want string }{
		{"All?format=xlsx&lang=uz-Latn", "Meva|2|1234567|2000000000000.50\nMeva|a|1000000|" + p + "\nMeva|c|234567|" + p +
			"\nSabzavot|1|5|" + p + "\nSabzavot|b|5|" + p + "\nJami|3|1234572|3000000000000.75"},
		// Körinadigan hamma ustunda jami bor: guruh nomi ularni bosib ketmaydi, oldiga öz ustuni qöşiladi.
		{"All?format=xlsx&lang=ru&columns=qty,title", "Meva|1234567|2\n|1000000|a\n|234567|c\nSabzavot|5|1\n|5|b\nИтого|1234572|3"},
		{"All?format=xlsx&lang=ru&columns=title,price", "Meva|2|2000000000000.50\n|a|" + p + "\n|c|" + p + "\nSabzavot|1|" + p + "\n|b|" + p + "\nИтого|3|3000000000000.75"},
		{"All?format=xlsx&lang=ru&columns=price,grp", "2000000000000.50|Meva\n" + p + "|Meva\n" + p + "|Meva\n" + p + "|Sabzavot\n" + p + "|Sabzavot\n3000000000000.75|Итого"},
		// COUNT(*), bir ustunning ikkinçi jamlanmasi va guruh ustunidagi COUNT - öz ustunlarida (n, top, g).
		{"Many?format=xlsx&lang=ru", "Meva|a|617283.500000||2|1000000|2\nMeva|a|1000000|" + p + "\nMeva|c|234567|" + p + "\nSabzavot|b|5.000000||1|5|1\nSabzavot|b|5|" + p +
			"\nИтого|a|411524.000000||3|1000000|3"},
		{"Many?format=xlsx&lang=ru&columns=n,grp", "2|Meva\n|Meva\n|Meva\n1|Sabzavot\n|Sabzavot\n3|Итого"},
		{"None?format=xlsx&lang=ru", "Итого|0"},
		{"Hidden?format=xlsx&lang=ru", "Meva|1234567\na|1000000|" + p + "\nc|234567|" + p + "\nИтого|1234567"},
		{"Bare?format=xlsx&lang=ru", "Группа|qty|price\nMeva|1234567|2000000000000.50\n|1000000|" + p + "\n|234567|" + p + "\nИтого|1234567|2000000000000.50"},
		{"Option?format=xlsx&lang=ru", "grp|title|qty|n\nSabzavot||5|1\nSabzavot|b|5\nИтого||5|1"},
		// Yaşirilgan ustundan hisoblangan jamlanma körinadigan ustun nomi bilan ham oşkor bölmaydi.
		{"Source?format=xlsx&lang=ru", "grp|title|price\nSabzavot||" + p + "\nSabzavot|b|" + p + "\nИтого||" + p},
		// Foydalanuvçi jamlanma turgan ustunni yaşirsa, u hisoblangan ustunga ötadi (band bölsa - öz ustuniga); hisoblangan
		// ustunning özi yaşirilgan bölsa, jamlanma ham körinmaydi. Öz ustunidagi jamlanma (n) yaşirilsa boşqa joyga ötmaydi.
		{"Alias?format=xlsx&lang=ru&columns=grp,title,qty", "grp|title|qty\nMeva|c|1234567\nMeva|a|1000000\nMeva|c|234567\nSabzavot|b|5\nSabzavot|b|5\nИтого|c|1234572"},
		{"Alias?format=xlsx&lang=ru&columns=grp,title", "grp|title\nMeva|c\nMeva|a\nMeva|c\nSabzavot|b\nSabzavot|b\nИтого|c"},
		{"AliasTwo?format=xlsx&lang=ru&columns=title,qty", "title|qty|price_total\nMeva|1000000|1234567\na|1000000\nc|234567\nSabzavot|5|5\nb|5\nИтого|1000000|1234572"},
		{"Lone?format=xlsx&lang=ru", "grp\nMeva\nИтого"}, // böş qatorlarni xlsx.Read taşlab ketadi
	} {
		if got := get(c.path); got != c.want {
			t.Errorf("%s:\n%s\nkutilgan:\n%s", c.path, got, c.want)
		}
	}
	// Fonda tayyorlangan fayl ham şu yozuvçidan ötadi.
	_, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/reports/All/export?lang=ru", nil)
	for i := 0; i < 100; i++ {
		_, j := doJSON(t, http.MethodGet, ts.URL+"/api/v1/background/"+fmt.Sprint(b["job"]), nil)
		if j["state"] == "running" {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		resp, err := http.Get(ts.URL + "/api/v1/background/" + fmt.Sprint(b["job"]) + "/file")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		rows, err := xlsx.Read(body, 100)
		if err != nil || len(rows) != 7 || rows[6][0] != "Итого" || rows[6][2] != "1234572" {
			t.Errorf("fondagi fayl: %v %v", err, rows)
		}
		return
	}
	t.Fatal("eksport tugamadi")
}
