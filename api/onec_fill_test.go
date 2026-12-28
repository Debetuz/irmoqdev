package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 1C hujjatidan to'ldirish (4-bosqich) - sun'iy OData va Savdo konfiguratsiyasi ustida (ikkala backend).

func TestSQLite_OneCFill(t *testing.T) { runOneCFill(t, testServerSQLiteSavdo(t)) }

func TestPostgres_OneCFill(t *testing.T) { runOneCFill(t, testServerPostgresSavdo(t)) }

func num(s string) json.Number { return json.Number(s) }

func runOneCFill(t *testing.T, ts *httptest.Server) {
	data := &fake1CData{rows: map[string][]map[string]any{}}
	one := fake1CSync(t, data)
	base := ts.URL + "/api/v1"
	if code, b := rbacCall(t, "PUT", base+"/onec/sources/buh", "", map[string]any{"url": one.URL + "/Buh"}); code != http.StatusOK {
		t.Fatalf("ulanish: %d %v", code, b)
	}
	saleEnt, buyEnt, bankEnt := "Document_РеализацияТоваровУслуг", "Document_ПоступлениеТоваровУслуг", "Document_ПоступлениеНаРасчетныйСчет"
	data.set("Catalog_КлассификаторЕдиницИзмерения", el1C(1, "шт", nil), el1C(2, "кг", nil))
	data.set("Catalog_Номенклатура",
		el1C(11, "Холодильник", map[string]any{"IsFolder": false, "Parent_Key": g(0), "Артикул": "HL-300", "ЕдиницаИзмерения_Key": g(1), "СтавкаНДС": "НДС12"}),
		el1C(12, "Пакет", map[string]any{"IsFolder": false, "Parent_Key": g(0), "Артикул": "", "ЕдиницаИзмерения_Key": g(2), "СтавкаНДС": "БезНДС"}),
		el1C(13, "Телевизор", map[string]any{"IsFolder": false, "Parent_Key": g(0), "Артикул": "TV-43", "ЕдиницаИзмерения_Key": g(1), "СтавкаНДС": "НДС12"}),
		el1C(14, "Без единицы", map[string]any{"IsFolder": false, "Parent_Key": g(0), "Артикул": "NU-1", "ЕдиницаИзмерения_Key": g(99), "СтавкаНДС": "НДС12"}),
	)
	data.set("Catalog_Контрагенты",
		el1C(20, "ООО Бухоро Савдо", map[string]any{"IsFolder": false, "ИНН": "200000001", "ПИНФЛ": ""}),
		el1C(21, "ООО Тошкент Электро", map[string]any{"IsFolder": false, "ИНН": "300000002", "ПИНФЛ": ""}))
	data.set("Catalog_Склады", el1C(30, "Основной склад", map[string]any{"IsFolder": false}))
	data.set("Catalog_ДоговорыКонтрагентов", el1C(40, "Договор Р-01", map[string]any{"IsFolder": false, "Owner_Key": g(20), "Номер": "Р-01", "Дата": "2026-01-10T00:00:00", "СрокДействия": "0001-01-01T00:00:00"}))
	row := func(item int, qty, price, sum, rate, vat string) map[string]any {
		return map[string]any{"Номенклатура_Key": g(item), "Количество": num(qty), "Цена": num(price), "Сумма": num(sum), "СтавкаНДС": rate, "СуммаНДС": num(vat)}
	}
	data.set(saleEnt,
		map[string]any{"Ref_Key": g(100), "Number": "0000-000000000001", "Date": "2026-03-10T15:00:00", "Posted": true, "DeletionMark": false,
			"Контрагент_Key": g(20), "Склад_Key": g(30), "ДоговорКонтрагента_Key": g(40), "СуммаВключаетНДС": true, "СуммаДокумента": num("42400038"),
			"Контрагент": map[string]any{"Description": "ООО Бухоро Савдо"}, "Комментарий": "demo-R1",
			"Товары": []any{row(11, "8", "5300000", "42400000", "НДС12", "4542857.14"), row(12, "2.5", "15.2", "38", "БезНДС", "0")}},
		map[string]any{"Ref_Key": g(101), "Number": "0000-000000000002", "Date": "2026-03-11T10:00:00", "Posted": false, "DeletionMark": false,
			"Контрагент_Key": g(20), "Склад_Key": g(30), "СуммаВключаетНДС": true, "СуммаДокумента": num("1"), "Товары": []any{}},
	)
	data.set(buyEnt,
		map[string]any{"Ref_Key": g(200), "Number": "0000-000001", "Date": "2026-02-05T09:00:00", "Posted": true, "DeletionMark": false,
			"Контрагент_Key": g(21), "Склад_Key": g(30), "ДоговорКонтрагента_Key": g(0), "СуммаВключаетНДС": false, "СуммаДокумента": num("1120"),
			"Товары": []any{row(13, "10", "100", "1000", "НДС12", "120"), row(14, "1", "5", "5", "НДС12", "0.6")}},
	)
	data.set(bankEnt,
		map[string]any{"Ref_Key": g(300), "Number": "0000-000000000001", "Date": "2026-02-01T15:00:00", "Posted": true, "DeletionMark": false,
			"Контрагент": g(20), "Контрагент_Type": "StandardODATA.Catalog_Контрагенты", "СуммаДокумента": num("300000000"), "НазначениеПлатежа": "Оплата по счету 1"},
	)

	// Kontragentlar oldindan sinxronlangan (onec_ref ularni topadi), qolganlari IRMOQ'da yo'q.
	if code, b := rbacCall(t, "POST", base+"/catalogs/Counterparties/onec-sync", "", nil); code != http.StatusOK {
		t.Fatalf("kontragent sync: %d %v", code, b)
	}
	_, cps := rbacCallArr(t, base+"/catalogs/Counterparties?limit=100", "")
	cpID := map[string]string{}
	for _, x := range cps {
		m := x.(map[string]any)
		cpID[fmt.Sprint(m["onec_id"])] = fmt.Sprint(m["id"])
	}
	count := func(cat string) int {
		_, arr := rbacCallArr(t, base+"/catalogs/"+cat+"?limit=100", "")
		return len(arr)
	}

	// /metadata: hujjatda 1C manbalari.
	_, meta := rbacCall(t, "GET", base+"/metadata", "", nil)
	found := false
	for _, d := range meta["documents"].([]any) {
		if dm := d.(map[string]any); dm["name"] == "Sale" {
			for _, o := range dm["onec_based_on"].([]any) {
				if om := o.(map[string]any); om["object"] == saleEnt && om["missing"] == "ask" && om["key"] == "onec_id" {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatalf("/metadata: Sale.onec_based_on yo'q")
	}

	// Tanlash oynasi: faqat o'tkazilgan, $expand qilingan kontragent nomi, son - aniq matn.
	ch := base + "/documents/Sale/onec-choices?onec=buh&object=" + saleEnt
	code, b := rbacCall(t, "GET", ch, "", nil)
	if code != http.StatusOK {
		t.Fatalf("choices: %d %v", code, b)
	}
	rows := b["rows"].([]any)
	if len(rows) != 1 {
		t.Fatalf("choices: o'tkazilgani 1 ta kutilgandi: %v", b)
	}
	r0 := rows[0].(map[string]any)
	vals := r0["values"].(map[string]any)
	if r0["key"] != g(100) || vals["counterparty"] != "ООО Бухоро Савдо" || vals["amount"] != "42400038" || vals["date"] != "2026-03-10T15:00:00Z" || r0["imported"] != nil {
		t.Errorf("choices qatori: %v", r0)
	}
	if code, b := rbacCall(t, "GET", ch+"&q=999", "", nil); code != http.StatusOK || len(b["rows"].([]any)) != 0 {
		t.Errorf("q filtri: %d %v", code, b)
	}
	if code, _ := rbacCall(t, "GET", base+"/documents/Sale/onec-choices?onec=buh&object=Document_Нет", "", nil); code != http.StatusBadRequest {
		t.Errorf("e'lon qilinmagan obyekt: %d", code)
	}

	// Qoralama (ask): kontragent topildi, ombor, shartnoma va tovarlar - pending; hech narsa yozilmadi.
	fill := func(doc, obj, key string) map[string]any {
		t.Helper()
		code, b := rbacCall(t, "POST", base+"/documents/"+doc+"/based-on", "", map[string]any{"onec": "buh", "object": obj, "key": key})
		if code != http.StatusOK {
			t.Fatalf("based-on %s: %d %v", doc, code, b)
		}
		return b
	}
	b = fill("Sale", saleEnt, g(100))
	h := b["header"].(map[string]any)
	pend := b["pending"].([]any)
	pid := map[string]string{} // catalog/guid -> qoralama id
	for _, x := range pend {
		m := x.(map[string]any)
		pid[fmt.Sprint(m["catalog"], "/", m["guid"])] = fmt.Sprint(m["id"])
		if m["title"] == "" || m["title"] == nil {
			t.Errorf("pending nomi bo'sh: %v", m)
		}
	}
	if len(pend) != 4 || pid["Warehouses/"+g(30)] == "" || pid["Contracts/"+g(40)] == "" || pid["Items/"+g(11)] == "" || pid["Items/"+g(12)] == "" {
		t.Fatalf("pending: %v", pend)
	}
	if h["customer"] != cpID[g(20)] || h["warehouse"] != pid["Warehouses/"+g(30)] || h["onec_id"] != g(100) || h["date"] != "2026-03-10T15:00:00Z" || b["missing_policy"] != "ask" {
		t.Errorf("sarlavha: %v", b)
	}
	srows := b["sections"].(map[string]any)["rows"].([]any)
	l0, l1 := srows[0].(map[string]any), srows[1].(map[string]any)
	if l0["item"] != pid["Items/"+g(11)] || l0["quantity"] != "8" || l0["price"] != "5300000" || l0["amount"] != "42400000" || l0["vat_rate"] != "12" || l0["vat_amount"] != "4542857.14" {
		t.Errorf("1-qator: %v", l0)
	}
	if l1["quantity"] != "2.5" || l1["price"] != "15.2" || l1["amount"] != "38" || l1["vat_rate"] != "0" || l1["vat_amount"] != "0" {
		t.Errorf("2-qator (QQSsiz): %v", l1)
	}
	if count("Items") != 0 || count("Warehouses") != 0 {
		t.Fatalf("qoralama ma'lumotnomaga yozdi")
	}

	// Saqlash: topilmagan elementlar (va ular havola qilgan birliklar) hujjat bilan bitta tranzaksiyada.
	body := map[string]any{"header": h, "sections": b["sections"], "onec_create": pend}
	code, created := rbacCall(t, "POST", base+"/documents/Sale", "", body)
	if code != http.StatusCreated {
		t.Fatalf("saqlash: %d %v", code, created)
	}
	if count("Items") != 2 || count("Units") != 2 || count("Warehouses") != 1 || count("Contracts") != 1 {
		t.Errorf("yaratilganlar: items=%d units=%d wh=%d contracts=%d", count("Items"), count("Units"), count("Warehouses"), count("Contracts"))
	}
	code, saved := rbacCall(t, "GET", base+"/documents/Sale/"+fmt.Sprint(created["id"]), "", nil)
	if code != http.StatusOK || saved["header"].(map[string]any)["warehouse"] != pid["Warehouses/"+g(30)] {
		t.Errorf("hujjat qoralama id bilan saqlanmadi: %v", saved)
	}

	// Takror: endi hammasi topiladi, avval olingan hujjat haqida ogohlantirish.
	b = fill("Sale", saleEnt, g(100))
	if len(b["pending"].([]any)) != 0 || len(b["duplicates"].([]any)) != 1 {
		t.Errorf("takror: pending=%v duplicates=%v", b["pending"], b["duplicates"])
	}
	_, b = rbacCall(t, "GET", ch, "", nil)
	if im := b["rows"].([]any)[0].(map[string]any)["imported"]; im == nil {
		t.Errorf("choices: avval olingan belgisi yo'q: %v", b)
	}

	// 1C'da yo'q element bilan saqlash - aniq xato, hech narsa yozilmaydi.
	h2 := map[string]any{"customer": cpID[g(20)], "warehouse": "01900000-0000-7000-8000-000000000001"}
	code, eb := rbacCall(t, "POST", base+"/documents/Sale", "", map[string]any{"header": h2, "sections": map[string]any{"rows": []any{}},
		"onec_create": []any{map[string]any{"catalog": "Warehouses", "guid": g(39), "id": "01900000-0000-7000-8000-000000000001"}}})
	if code != http.StatusBadRequest || !strings.Contains(fmt.Sprint(eb), "1C'da topilmadi") {
		t.Errorf("yo'q element: %d %v", code, eb)
	}
	if count("Warehouses") != 1 {
		t.Errorf("xatoda yozildi")
	}

	// sync: avval ma'lumotnoma sinxronlanadi; birligi yo'q tovar - missing (aniq sabab), QQSsiz summa + QQS.
	b = fill("Purchase", buyEnt, g(200))
	if len(b["pending"].([]any)) != 0 || b["synced"] == nil {
		t.Errorf("sync: %v", b)
	}
	miss := fmt.Sprint(b["missing"])
	if !strings.Contains(miss, g(14)) || strings.Contains(miss, g(13)) {
		t.Errorf("sync missing: %s", miss)
	}
	pr := b["sections"].(map[string]any)["rows"].([]any)
	if len(pr) != 2 || pr[0].(map[string]any)["amount"] != "1120" || pr[0].(map[string]any)["price"] != "112" || pr[0].(map[string]any)["item"] == nil || pr[1].(map[string]any)["item"] != nil {
		t.Errorf("sync qatorlari: %v", pr)
	}
	if h := b["header"].(map[string]any); h["supplier"] != cpID[g(21)] || h["contract"] != nil {
		t.Errorf("sync sarlavha: %v", h)
	}

	// Bank hujjati (tarkibiy "Контрагент") -> pul kirimi.
	b = fill("CashIn", bankEnt, g(300))
	if h := b["header"].(map[string]any); h["counterparty"] != cpID[g(20)] || h["amount"] != "300000000" || h["comment"] != "Оплата по счету 1" || b["missing_policy"] != "auto" {
		t.Errorf("CashIn: %v", b)
	}

	// Noto'g'ri so'rovlar.
	if code, _ := rbacCall(t, "POST", base+"/documents/Sale/based-on", "", map[string]any{"onec": "buh", "object": saleEnt, "key": "x"}); code != http.StatusBadRequest {
		t.Errorf("GUID emas: %d", code)
	}
	if code, _ := rbacCall(t, "POST", base+"/documents/Sale/based-on", "", map[string]any{"onec": "buh", "object": saleEnt, "key": g(199)}); code != http.StatusNotFound {
		t.Errorf("1C'da yo'q hujjat: %d", code)
	}
}
