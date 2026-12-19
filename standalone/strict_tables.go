package standalone

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// tableShapeDiff - maʼlumotnoma va hujjatdan taşqari jadval (registr, jamlanma, maʼlumot registri ...) bazadagi
// körinişi sxema talab qilganidan qanday farq qilişini tekşiradi (2026-12-19, tekşiruv H3). Bös qator - farq faqat
// xavfsiz (yangi ixtiyoriy ustun: resurs, rekvizit), migratsiya uni qöşadi.
//
// Avval faqat "bazadagi har bir ustun sxemada bormi" tekşirilardi va quyidagilar "0 özgariş" bölib ötib ketardi:
// ustun turi (resurs aniqligi 3->2: har ötkaziş jamlanma CHECK'iga urilardi, hisobot 10 barobar notöğri), kalit
// (jamlanmali registr yoki maʼlumot registriga yangi ölçov: har yoziş ON CONFLICT xatosi), yangi ölçov (eski
// harakatlarda NULL - bekor qiliş şarti uni körmasdi), enum qiymatlari (yangi qiymat eski CHECK bilan rad etilardi).
//
// newDims - ilovada hali bajarilmagan maʼlumot migratsiyasi bor (P9 `fill_null`): registrga yangi ölçov va
// jamlanma kaliti özgarişi şu holda ruxsat - migratsiya ölçovni töldiradi va jamlanmani qayta quradi.
func tableShapeDiff(ctx context.Context, db *sql.DB, reg *metadata.SchemaRegistry, table, actualSQL, stmt string, newDims bool) (string, error) {
	type col struct {
		typ string
		pk  int
	}
	actual := map[string]col{}
	rows, err := db.QueryContext(ctx, "SELECT name, type, pk FROM pragma_table_info(?)", table)
	if err != nil {
		return "", err
	}
	for rows.Next() {
		var n, typ string
		var pk int
		if err := rows.Scan(&n, &typ, &pk); err != nil {
			rows.Close()
			return "", err
		}
		actual[n] = col{typ: typ, pk: pk}
	}
	if err := rows.Close(); err != nil {
		return "", err
	}

	names, defs := sqlite.TableColumnDefs(stmt)
	want := map[string]string{}
	for _, n := range names {
		want[n] = columnType(defs[n])
	}
	for n := range actual {
		if _, ok := want[n]; !ok {
			return fmt.Sprintf("%s: %s ustuni sxemada yöq", table, n), nil
		}
	}
	for _, n := range names {
		a, ok := actual[n]
		if !ok {
			continue
		}
		if !strings.EqualFold(a.typ, want[n]) {
			return fmt.Sprintf("%s: %s ustuni turi %s -> %s (aniqlik yoki tur özgargan)", table, n, a.typ, want[n]), nil
		}
	}

	// Kalit (PRIMARY KEY) ustunlari.
	var actualPK []string
	for n, c := range actual {
		if c.pk > 0 {
			actualPK = append(actualPK, n)
		}
	}
	wantPK := primaryKeyColumns(stmt, defs)
	sort.Strings(actualPK)
	sort.Strings(wantPK)
	if strings.Join(actualPK, ",") != strings.Join(wantPK, ",") {
		totals := strings.HasPrefix(table, "totals_")
		if !(totals && newDims) {
			return fmt.Sprintf("%s: kalit (%s) -> (%s) - yangi ölçov qöşilgan", table, strings.Join(actualPK, ", "), strings.Join(wantPK, ", ")), nil
		}
	}

	// Yangi ölçov: eski qatorlarda bös (NULL) qoladi.
	for _, d := range dimensionColumns(reg, table) {
		if _, ok := actual[d]; ok {
			continue
		}
		if _, ok := want[d]; ok && !newDims {
			return fmt.Sprintf("%s: yangi ölçov %s - eski yozuvlarda u bös qoladi (ölçovni töldiradigan maʼlumot migratsiyasi kerak)", table, d), nil
		}
	}

	// Ruxsat etilgan qiymatlar (enum, holatlar): bazadagi CHECK sxemadagisi bilan bir xil bölişi kerak.
	wantIn := map[string]bool{}
	for _, c := range inChecks(stmt) {
		wantIn[c] = true
	}
	for _, c := range inChecks(actualSQL) {
		if !wantIn[c] {
			return fmt.Sprintf("%s: ruxsat etilgan qiymatlar özgargan (%s)", table, c), nil
		}
	}
	return "", nil
}

// columnType - ustun taʼrifidagi tur (nomdan keyingi birinçi söz).
func columnType(def string) string {
	f := strings.Fields(def)
	if len(f) < 2 {
		return ""
	}
	return f[1]
}

// primaryKeyColumns - CREATE TABLE dagi kalit ustunlari: `PRIMARY KEY (a, b)` qatori yoki ustundagi `PRIMARY KEY`.
func primaryKeyColumns(stmt string, defs map[string]string) []string {
	for _, ln := range strings.Split(stmt, "\n") {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(strings.ToUpper(t), "PRIMARY KEY") {
			if i, j := strings.IndexByte(t, '('), strings.LastIndexByte(t, ')'); i >= 0 && j > i {
				var out []string
				for _, p := range strings.Split(t[i+1:j], ",") {
					out = append(out, strings.Trim(strings.TrimSpace(p), `"`))
				}
				return out
			}
		}
	}
	var out []string
	for n, d := range defs {
		if strings.Contains(strings.ToUpper(d), "PRIMARY KEY") {
			out = append(out, n)
		}
	}
	return out
}

// dimensionColumns - registr va maʼlumot registri jadvalining ölçov ustunlari (boşqa jadvallar uçun bös).
func dimensionColumns(reg *metadata.SchemaRegistry, table string) []string {
	var dims []metadata.FieldDef
	for name, r := range reg.Registers {
		if sqlite.RegisterTable(name) == table {
			dims = r.Dimensions
		}
	}
	for name, r := range reg.InformationRegisters {
		if sqlite.InfoRegisterTable(name) == table {
			dims = r.Dimensions
		}
	}
	out := make([]string, len(dims))
	for i, d := range dims {
		out[i] = d.Name
	}
	return out
}

var inCheckRe = regexp.MustCompile(`(?i)CHECK\s*\(\s*"?([A-Za-z_][A-Za-z0-9_]*)"?\s+IN\s*\(([^)]*)\)\s*\)`)

// inChecks - `CHECK (ustun IN (...))` çeklovlari kanonik körinişda (bösliqlarsiz). Faqat şular soliştiriladi:
// boşqa CHECK matni (masalan decimal şakli) platforma versiyasi bilan özgarişi mumkin - mijoz bazasi şu sababli
// oçilmay qolmasin (AGENTS.md 18); decimal aniqligi ustun turi orqali uşlanadi.
func inChecks(sqlText string) []string {
	var out []string
	for _, m := range inCheckRe.FindAllStringSubmatch(sqlText, -1) {
		out = append(out, m[1]+" IN ("+strings.Join(strings.Fields(strings.ReplaceAll(m[2], ",", ", ")), " ")+")")
	}
	return out
}
