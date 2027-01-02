package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
)

// fake1CData - sun'iy 1C OData: obyekt -> elementlar (test o'zgartiradi). $filter faqat "IsFolder eq false"
// va "DeletionMark eq false" ni tushunadi; $top/$skip - sahifalash.
type fake1CData struct {
	mu   sync.Mutex
	rows map[string][]map[string]any
}

func (d *fake1CData) set(entity string, rows ...map[string]any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.rows[entity] = rows
}

func fake1CSync(t *testing.T, d *fake1CData) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		entity := strings.TrimPrefix(r.URL.Path, "/Buh/odata/standard.odata/")
		key := ""
		if i := strings.Index(entity, "(guid'"); i > 0 && strings.HasSuffix(entity, "')") {
			entity, key = entity[:i], entity[i+6:len(entity)-2]
		}
		d.mu.Lock()
		rows, ok := d.rows[entity]
		d.mu.Unlock()
		notFound := func() {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"odata.error":{"code":"14","message":{"lang":"ru","value":"Не найден ресурс"}}}`))
		}
		if !ok {
			notFound()
			return
		}
		if key != "" { // bitta element: Entity(guid'...')
			for _, row := range rows {
				if row["Ref_Key"] == key {
					_ = json.NewEncoder(w).Encode(row)
					return
				}
			}
			notFound()
			return
		}
		q := r.URL.Query()
		f := q.Get("$filter")
		var guids []string // "Ref_Key eq guid'...' or ..."
		for rest := f; ; {
			i := strings.Index(rest, "Ref_Key eq guid'")
			if i < 0 {
				break
			}
			rest = rest[i+len("Ref_Key eq guid'"):]
			guids = append(guids, rest[:36])
		}
		sub := ""
		if i := strings.Index(f, "substringof('"); i >= 0 {
			sub = f[i+len("substringof('"):]
			sub = sub[:strings.Index(sub, "'")]
		}
		dateBound := func(op string) string { // "Date ge datetime'2026-02-01T00:00:00'"
			i := strings.Index(f, "Date "+op+" datetime'")
			if i < 0 {
				return ""
			}
			return f[i+len("Date "+op+" datetime'") : i+len("Date "+op+" datetime'")+19]
		}
		from, to := dateBound("ge"), dateBound("le")
		var out []map[string]any
		for _, row := range rows {
			if d := fmt.Sprint(row["Date"]); (from != "" && d < from) || (to != "" && d > to) {
				continue
			}
			if strings.Contains(f, "IsFolder eq false") && row["IsFolder"] == true {
				continue
			}
			if strings.Contains(f, "DeletionMark eq false") && row["DeletionMark"] == true {
				continue
			}
			if strings.Contains(f, "Posted eq true") && row["Posted"] != true {
				continue
			}
			if guids != nil && !containsStr(guids, fmt.Sprint(row["Ref_Key"])) {
				continue
			}
			if sub != "" && !strings.Contains(fmt.Sprint(row["Number"]), sub) {
				continue
			}
			out = append(out, row)
		}
		skip, _ := strconv.Atoi(q.Get("$skip"))
		if skip > len(out) {
			skip = len(out)
		}
		out = out[skip:]
		if top, err := strconv.Atoi(q.Get("$top")); err == nil && top < len(out) {
			out = out[:top]
		}
		if out == nil {
			out = []map[string]any{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"value": out})
	}))
	t.Cleanup(ts.Close)
	return ts
}

func g(n int) string { return fmt.Sprintf("00000000-0000-0000-0000-%012d", n) }

func el1C(n int, descr string, extra map[string]any) map[string]any {
	m := map[string]any{"Ref_Key": g(n), "Description": descr, "DeletionMark": false}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func TestSQLite_OneCSync(t *testing.T) { runOneCSync(t, testServerSQLiteSavdo(t)) }

func TestPostgres_OneCSync(t *testing.T) { runOneCSync(t, testServerPostgresSavdo(t)) }

func runOneCSync(t *testing.T, ts *httptest.Server) {
	data := &fake1CData{rows: map[string][]map[string]any{}}
	one := fake1CSync(t, data)
	base := ts.URL + "/api/v1"
	if code, b := rbacCall(t, "PUT", base+"/onec/sources/buh", "", map[string]any{"url": one.URL + "/Buh"}); code != http.StatusOK {
		t.Fatalf("ulanish: %d %v", code, b)
	}
	unitsEnt, itemsEnt := "Catalog_КлассификаторЕдиницИзмерения", "Catalog_Номенклатура"
	data.set(unitsEnt, el1C(1, "шт", nil), el1C(2, "кг", nil))
	data.set(itemsEnt,
		el1C(10, "Товары", map[string]any{"IsFolder": true, "Parent_Key": g(0), "Артикул": "", "ЕдиницаИзмерения_Key": g(0), "СтавкаНДС": ""}),
		el1C(11, "Холодильник", map[string]any{"IsFolder": false, "Parent_Key": g(10), "Артикул": "HL-300", "ЕдиницаИзмерения_Key": g(1), "СтавкаНДС": "НДС12"}),
		el1C(12, "Пакет", map[string]any{"IsFolder": false, "Parent_Key": g(10), "Артикул": "", "ЕдиницаИзмерения_Key": g(2), "СтавкаНДС": "БезНДС"}),
		el1C(13, "Старый товар", map[string]any{"IsFolder": false, "Parent_Key": g(0), "Артикул": "OLD", "ЕдиницаИзмерения_Key": g(1), "СтавкаНДС": "НДС12", "DeletionMark": true}),
		el1C(14, "Без единицы", map[string]any{"IsFolder": false, "Parent_Key": g(0), "Артикул": "NU-1", "ЕдиницаИзмерения_Key": g(99), "СтавкаНДС": "НДС12"}),
		el1C(15, "Телевизор", map[string]any{"IsFolder": false, "Parent_Key": g(10), "Артикул": "TV-43", "ЕдиницаИзмерения_Key": g(1), "СтавкаНДС": "НДС7"}),
	)

	// IRMOQ'da qo'lda yaratilgan tovar (onec_id bo'sh): match: [sku] bo'yicha 1C elementiga biriktiriladi.
	code, u := rbacCall(t, "POST", base+"/catalogs/Units", "", map[string]any{"title": "дона"})
	if code != http.StatusCreated {
		t.Fatalf("birlik: %d %v", code, u)
	}
	code, tv := rbacCall(t, "POST", base+"/catalogs/Items", "", map[string]any{"title": "ТВ (қўлда)", "sku": "TV-43", "unit": u["id"]})
	if code != http.StatusCreated {
		t.Fatalf("tovar: %d %v", code, tv)
	}

	report := func(b map[string]any, cat string) map[string]any {
		t.Helper()
		list, _ := b["catalogs"].([]any)
		for _, x := range list {
			if m := x.(map[string]any); m["catalog"] == cat {
				return m
			}
		}
		t.Fatalf("hisobotda %s yo'q: %v", cat, b)
		return nil
	}
	counts := func(m map[string]any) string {
		return fmt.Sprintf("read=%v created=%v updated=%v unchanged=%v marked=%v skipped=%v", m["read"], m["created"], m["updated"], m["unchanged"], m["marked"], m["skipped_count"])
	}

	// dry_run: hisobot bor, bazaga hech narsa yozilmaydi.
	code, b := rbacCall(t, "POST", base+"/catalogs/Items/onec-sync", "", map[string]any{"dry_run": true})
	if code != http.StatusOK || b["dry_run"] != true {
		t.Fatalf("dry_run: %d %v", code, b)
	}
	if got := counts(report(b, "Items")); got != "read=6 created=3 updated=1 unchanged=0 marked=0 skipped=2" {
		t.Errorf("dry_run Items: %s %v", got, report(b, "Items"))
	}
	if _, arr := rbacCallArr(t, base+"/catalogs/Units", ""); len(arr) != 1 {
		t.Errorf("dry_run yozdi: birliklar %d", len(arr))
	}

	// Haqiqiy sinxronlash: avval Units (havola nishoni), keyin Items - bitta tranzaksiyada.
	code, b = rbacCall(t, "POST", base+"/catalogs/Items/onec-sync", "", nil)
	if code != http.StatusOK {
		t.Fatalf("sync: %d %v", code, b)
	}
	if list := b["catalogs"].([]any); len(list) != 2 || list[0].(map[string]any)["catalog"] != "Units" {
		t.Errorf("tartib: %v", b["catalogs"])
	}
	if got := counts(report(b, "Units")); got != "read=2 created=2 updated=0 unchanged=0 marked=0 skipped=0" {
		t.Errorf("Units: %s", got)
	}
	it := report(b, "Items")
	if got := counts(it); got != "read=6 created=3 updated=1 unchanged=0 marked=0 skipped=2" {
		t.Errorf("Items: %s %v", got, it)
	}
	if s := fmt.Sprint(it["skipped"]); !strings.Contains(s, "o'chirishga belgilangan") || !strings.Contains(s, "unit: havola Catalog.Units da topilmadi") {
		t.Errorf("o'tkazib yuborilganlar sababi: %s", s)
	}
	if s := fmt.Sprint(it["warnings"]); !strings.Contains(s, "НДС7") {
		t.Errorf("map'da yo'q qiymat ogohlantirishi: %s", s)
	}

	_, items := rbacCallArr(t, base+"/catalogs/Items?include_deleted=true&limit=100", "")
	byKey := map[string]map[string]any{}
	for _, x := range items {
		m := x.(map[string]any)
		byKey[fmt.Sprint(m["onec_id"])] = m
	}
	_, units := rbacCallArr(t, base+"/catalogs/Units?limit=100", "")
	unitID := map[string]string{}
	for _, x := range units {
		m := x.(map[string]any)
		unitID[fmt.Sprint(m["onec_id"])] = fmt.Sprint(m["id"])
	}
	grp, fr, pk, tvr := byKey[g(10)], byKey[g(11)], byKey[g(12)], byKey[g(15)]
	switch {
	case grp == nil || grp["is_group"] != true || grp["title"] != "Товары":
		t.Fatalf("guruh: %v", grp)
	case fr == nil || fr["parent"] != grp["id"] || fr["unit"] != unitID[g(1)] || fr["sku"] != "HL-300" || !decEq(fr["vat_rate"], "12"):
		t.Errorf("Холодильник: %v", fr)
	case pk == nil || pk["unit"] != unitID[g(2)] || !decEq(pk["vat_rate"], "0"):
		t.Errorf("Пакет: %v", pk)
	case tvr == nil || tvr["id"] != tv["id"] || tvr["title"] != "Телевизор" || tvr["parent"] != grp["id"] || tvr["vat_rate"] != nil:
		t.Errorf("match bilan biriktirilmadi: %v (qo'lda yaratilgan id %v)", tvr, tv["id"])
	}
	if byKey[g(13)] != nil || byKey[g(14)] != nil {
		t.Error("o'tkazib yuborilgan element yaratildi")
	}

	// Takror: hech narsa o'zgarmaydi.
	_, b = rbacCall(t, "POST", base+"/catalogs/Items/onec-sync", "", nil)
	if got := counts(report(b, "Items")); got != "read=6 created=0 updated=0 unchanged=4 marked=0 skipped=2" {
		t.Errorf("takror: %s %v", got, report(b, "Items"))
	}

	// 1C'da nom o'zgardi va Пакет o'chirishga belgilandi.
	data.set(itemsEnt,
		el1C(10, "Товары", map[string]any{"IsFolder": true, "Parent_Key": g(0), "Артикул": "", "ЕдиницаИзмерения_Key": g(0), "СтавкаНДС": ""}),
		el1C(11, "Холодильник 300 л", map[string]any{"IsFolder": false, "Parent_Key": g(10), "Артикул": "HL-300", "ЕдиницаИзмерения_Key": g(1), "СтавкаНДС": "НДС12"}),
		el1C(12, "Пакет", map[string]any{"IsFolder": false, "Parent_Key": g(10), "Артикул": "", "ЕдиницаИзмерения_Key": g(2), "СтавкаНДС": "БезНДС", "DeletionMark": true}),
		el1C(15, "Телевизор", map[string]any{"IsFolder": false, "Parent_Key": g(10), "Артикул": "TV-43", "ЕдиницаИзмерения_Key": g(1), "СтавкаНДС": "НДС7"}),
	)
	_, b = rbacCall(t, "POST", base+"/catalogs/Items/onec-sync", "", nil)
	if got := counts(report(b, "Items")); got != "read=4 created=0 updated=2 unchanged=2 marked=1 skipped=0" {
		t.Errorf("o'zgarish: %s %v", got, report(b, "Items"))
	}
	_, m := rbacCall(t, "GET", base+"/catalogs/Items/"+fmt.Sprint(fr["id"]), "", nil)
	if m["title"] != "Холодильник 300 л" {
		t.Errorf("nom yangilanmadi: %v", m)
	}
	_, m = rbacCall(t, "GET", base+"/catalogs/Items/"+fmt.Sprint(pk["id"]), "", nil)
	if m["deleted"] != true {
		t.Errorf("o'chirish belgisi: %v", m)
	}

	// Kontragentlar va shartnomalar: guruhlar filtrlanadi, noto'g'ri STIR - bo'sh qoladi (ogohlantirish),
	// band STIR - o'tkazib yuboriladi, shartnoma egasi onec_id bo'yicha topiladi.
	code, own := rbacCall(t, "POST", base+"/catalogs/Counterparties", "", map[string]any{"title": "Бета (қўлда)", "tin": "303221478", "onec_id": g(999)})
	if code != http.StatusCreated {
		t.Fatalf("kontragent: %d %v", code, own)
	}
	data.set("Catalog_Контрагенты",
		el1C(20, "Поставщики", map[string]any{"IsFolder": true, "ИНН": "", "ПИНФЛ": ""}),
		el1C(21, "Альфа", map[string]any{"IsFolder": false, "ИНН": "302114567", "ПИНФЛ": ""}),
		el1C(22, "ЯТТ Каримов", map[string]any{"IsFolder": false, "ИНН": "", "ПИНФЛ": "31205870140025"}),
		el1C(23, "Гамма", map[string]any{"IsFolder": false, "ИНН": "12345", "ПИНФЛ": ""}),
		el1C(24, "Бета", map[string]any{"IsFolder": false, "ИНН": "303221478", "ПИНФЛ": ""}),
	)
	data.set("Catalog_ДоговорыКонтрагентов",
		el1C(30, "Договор № П-01/26", map[string]any{"IsFolder": false, "Owner_Key": g(21), "Номер": "П-01/26", "Дата": "2026-01-05T00:00:00", "СрокДействия": "0001-01-01T00:00:00"}),
		el1C(31, "Договор Беты", map[string]any{"IsFolder": false, "Owner_Key": g(24), "Номер": "1", "Дата": "2026-02-01T00:00:00", "СрокДействия": "2026-12-31T00:00:00"}),
	)
	code, b = rbacCall(t, "POST", base+"/catalogs/Contracts/onec-sync", "", nil)
	if code != http.StatusOK {
		t.Fatalf("Contracts sync: %d %v", code, b)
	}
	cp := report(b, "Counterparties")
	if got := counts(cp); got != "read=4 created=3 updated=0 unchanged=0 marked=0 skipped=1" {
		t.Errorf("Counterparties: %s %v", got, cp)
	}
	if s := fmt.Sprint(cp["skipped"], cp["warnings"]); !strings.Contains(s, "noyob") || !strings.Contains(s, "tin:") {
		t.Errorf("kontragent sabablari: %s", s)
	}
	ct := report(b, "Contracts")
	if got := counts(ct); got != "read=2 created=1 updated=0 unchanged=0 marked=0 skipped=1" {
		t.Errorf("Contracts: %s %v", got, ct)
	}
	_, cps := rbacCallArr(t, base+"/catalogs/Counterparties?limit=100", "")
	alpha := ""
	for _, x := range cps {
		m := x.(map[string]any)
		if m["onec_id"] == g(21) {
			alpha = fmt.Sprint(m["id"])
		}
		if m["onec_id"] == g(23) && m["tin"] != "" {
			t.Errorf("noto'g'ri STIR yozildi: %v", m)
		}
	}
	_, cts := rbacCallArr(t, base+"/catalogs/Contracts?limit=100", "")
	if len(cts) != 1 || cts[0].(map[string]any)["owner"] != alpha || cts[0].(map[string]any)["number"] != "П-01/26" || cts[0].(map[string]any)["valid_until"] != nil {
		t.Errorf("shartnoma: %v (Альфа %s)", cts, alpha)
	}

	// onec: e'lon qilinmagan ma'lumotnoma - 400.
	if code, b := rbacCall(t, "POST", base+"/catalogs/CashAccounts/onec-sync", "", nil); code != http.StatusBadRequest {
		t.Errorf("onec'siz: %d %v", code, b)
	}
}

// decEq - decimal javob ("12.00") kutilgan son bilan tengmi.
func decEq(v any, want string) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	a, err1 := decimal.NewFromString(s)
	b, err2 := decimal.NewFromString(want)
	return err1 == nil && err2 == nil && a.Equal(b)
}

// Moslanmagan bayroqça (bool) 1C'dan kelgan yangi elementda false (Қ3, O153): optional bool uçun yöq, ustun esa NOT NULL.
func TestOneCSync_BoolField(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"app.yaml": {Data: []byte("kind: app\nonec_sources: [{name: buh}]\n")},
		"catalogs/units.yaml": {Data: []byte(`kind: catalog
name: Units
attributes:
  - {name: title, type: string, length: 50}
  - {name: whole, type: bool}
  - {name: onec_id, type: string, length: 36, optional: true}
indexes: [{fields: [onec_id], unique: true}]
onec: {source: buh, object: Catalog_Units, key: onec_id, fields: {title: Description}}
`)}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	for name, start := range map[string]func(*testing.T, *metadata.SchemaRegistry, func() time.Time, func(*Server)) *httptest.Server{
		"sqlite": testServerSQLiteReg, "postgres": testServerPostgresReg} {
		t.Run(name, func(t *testing.T) {
			ts := start(t, reg, nil, nil)
			data := &fake1CData{rows: map[string][]map[string]any{}}
			data.set("Catalog_Units", el1C(1, "dona", nil))
			rbacCall(t, "PUT", ts.URL+"/api/v1/onec/sources/buh", "", map[string]any{"url": fake1CSync(t, data).URL + "/Buh"})
			if code, b := rbacCall(t, "POST", ts.URL+"/api/v1/catalogs/Units/onec-sync", "", nil); code != http.StatusOK {
				t.Fatalf("sync: %d %v", code, b)
			}
			_, rows := rbacCallArr(t, ts.URL+"/api/v1/catalogs/Units", "")
			if len(rows) != 1 || rows[0].(map[string]any)["whole"] != false {
				t.Errorf("element: %v", rows)
			}
		})
	}
}
