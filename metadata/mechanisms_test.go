package metadata

import (
	"testing"
	"testing/fstest"
)

// ---------------------------------------------------------------------------
// §7.1 — ChartOfCharacteristicsDef (Plan vidov harakteristik / ПВХ)
// ---------------------------------------------------------------------------

func TestLoadDir_ChartOfCharacteristics(t *testing.T) {
	reg := mustLoadTestdata(t)

	chart, ok := reg.ChartOfCharacteristics("ItemProperties")
	if !ok {
		t.Fatal("ChartOfCharacteristics.ItemProperties topilmadi")
	}

	color, ok := chart.Characteristic("color")
	if !ok {
		t.Fatal("ItemProperties.Characteristic(color) topilmadi")
	}
	if color.Type != TypeString {
		t.Errorf("color.Type = %v, kutilgani string", color.Type)
	}

	weight, ok := chart.Characteristic("weight")
	if !ok {
		t.Fatal("ItemProperties.Characteristic(weight) topilmadi")
	}
	if weight.Type != TypeDecimal {
		t.Errorf("weight.Type = %v, kutilgani decimal", weight.Type)
	}

	pkg, ok := chart.Characteristic("package_unit")
	if !ok {
		t.Fatal("ItemProperties.Characteristic(package_unit) topilmadi")
	}
	units, ok := pkg.RefCatalog()
	if !ok {
		t.Fatalf("package_unit spravochnikka bog'lanmagan, resolved = %T", pkg.Resolved())
	}
	if units != reg.Catalogs["Units"] {
		t.Error("package_unit boshqa obyektga bog'langan")
	}

	// Iste'molchi tomon: Catalog.Items'ning bitta atributi shu ПВХ'ga
	// Ref() orqali bog'lanadi (§7.1 e'lon qilingan yangi ref turi).
	items := reg.Catalogs["Items"]
	f, ok := items.Attr("characteristics_chart")
	if !ok {
		t.Fatal("Items.characteristics_chart topilmadi")
	}
	got, ok := f.RefChartOfCharacteristics()
	if !ok {
		t.Fatalf("Items.characteristics_chart ПВХ'ga bog'lanmagan, resolved = %T", f.Resolved())
	}
	if got != chart {
		t.Error("Items.characteristics_chart noto'g'ri chart'ga bog'langan")
	}
}

// ---------------------------------------------------------------------------
// §8.2 — ProcessorDef (Обработка)
// ---------------------------------------------------------------------------

func TestLoadDir_Processor(t *testing.T) {
	reg := mustLoadTestdata(t)

	p, ok := reg.Processor("BulkPriceUpdate")
	if !ok {
		t.Fatal("Processor.BulkPriceUpdate topilmadi")
	}

	percent, ok := p.Param("percent")
	if !ok {
		t.Fatal("BulkPriceUpdate.Param(percent) topilmadi")
	}
	if percent.Type != TypeDecimal {
		t.Errorf("percent.Type = %v, kutilgani decimal", percent.Type)
	}

	warehouse, ok := p.Param("warehouse")
	if !ok {
		t.Fatal("BulkPriceUpdate.Param(warehouse) topilmadi")
	}
	if _, ok := warehouse.RefCatalog(); !ok {
		t.Errorf("warehouse spravochnikka bog'lanmagan, resolved = %T", warehouse.Resolved())
	}

	if p.TengoScript == "" {
		t.Error("Processor.TengoScript yuklanmagan")
	}
}

// ---------------------------------------------------------------------------
// §9 — ChartOfCalculationsDef / CalculationRegisterDef (ПВР)
// ---------------------------------------------------------------------------

func TestLoadDir_ChartOfCalculations(t *testing.T) {
	reg := mustLoadTestdata(t)

	chart, ok := reg.ChartOfCalculations("Payroll")
	if !ok {
		t.Fatal("ChartOfCalculations.Payroll topilmadi")
	}

	salary, ok := chart.Type("Salary")
	if !ok {
		t.Fatal("Payroll.Type(Salary) topilmadi")
	}
	if len(salary.DisplacesDefs()) != 0 {
		t.Errorf("Salary hech kimni siqib chiqarmasligi kerak, olingani: %v", salary.DisplacesDefs())
	}
	if salary.TengoScript == "" {
		t.Error("Salary.TengoScript fayldan yuklanmagan (script:)")
	}

	sick, ok := chart.Type("SickLeave")
	if !ok {
		t.Fatal("Payroll.Type(SickLeave) topilmadi")
	}
	disp := sick.DisplacesDefs()
	if len(disp) != 1 || disp[0] != salary {
		t.Fatalf("SickLeave.DisplacesDefs() = %v, kutilgani [Salary]", disp)
	}
	if sick.TengoScript == "" {
		t.Error("SickLeave.TengoScript script_inline'dan yuklanmagan")
	}
	if sick.TengoScript == salary.TengoScript {
		t.Error("SickLeave va Salary skriptlari aralashib ketdi")
	}

	vacation, ok := chart.Type("Vacation")
	if !ok {
		t.Fatal("Payroll.Type(Vacation) topilmadi")
	}
	if vacation.TengoScript != "" {
		t.Error("Vacation.TengoScript IXTIYORIY — bo'sh bo'lishi kerak edi (formula hali yozilmagan)")
	}

	if got := len(chart.OrderedTypes()); got != 3 {
		t.Errorf("OrderedTypes() soni = %d, kutilgani 3", got)
	}
}

func TestLoadDir_CalculationRegister(t *testing.T) {
	reg := mustLoadTestdata(t)

	r, ok := reg.CalculationRegister("PayrollEntries")
	if !ok {
		t.Fatal("CalculationRegister.PayrollEntries topilmadi")
	}
	chart, ok := reg.ChartOfCalculations("Payroll")
	if !ok {
		t.Fatal("ChartOfCalculations.Payroll topilmadi")
	}
	if r.Chart() != chart {
		t.Error("PayrollEntries.Chart() noto'g'ri chart'ga bog'langan")
	}
	if _, ok := r.Res("amount"); !ok {
		t.Error("PayrollEntries.Res(amount) topilmadi")
	}
	if _, ok := r.Attr("days_count"); !ok {
		t.Error("PayrollEntries.Attr(days_count) topilmadi")
	}
}

// ---------------------------------------------------------------------------
// §6.3 — InformationRegisterDef (Ma'lumot registrlari, 2026-08-21 qaror:
// PeriodicRegisterDef'ning o'rnini bosadi, Periodic/AuditTrail qo'shildi)
// ---------------------------------------------------------------------------

func TestLoadDir_InformationRegister_Periodic(t *testing.T) {
	reg := mustLoadTestdata(t)

	prices, ok := reg.InformationRegister("Prices")
	if !ok {
		t.Fatal("InformationRegister.Prices topilmadi")
	}
	if !prices.Periodic {
		t.Error("Prices.Periodic = false, kutilgani true (standart, YAML'da ko'rsatilmagan)")
	}
	if prices.AuditTrail {
		t.Error("Prices.AuditTrail = true, kutilgani false (standart)")
	}

	item, ok := prices.Dim("item")
	if !ok {
		t.Fatal("Prices.Dim(item) topilmadi")
	}
	items, ok := item.RefCatalog()
	if !ok {
		t.Fatalf("Prices.item spravochnikka bog'lanmagan, resolved = %T", item.Resolved())
	}
	if items != reg.Catalogs["Items"] {
		t.Error("Prices.item boshqa obyektga bog'langan")
	}

	price, ok := prices.Field("price")
	if !ok {
		t.Fatal("Prices.Field(price) topilmadi")
	}
	if price.Type != TypeDecimal {
		t.Errorf("Prices.price.Type = %v, kutilgani decimal", price.Type)
	}

	currency, ok := prices.Field("currency")
	if !ok {
		t.Fatal("Prices.Field(currency) topilmadi")
	}
	if currency.Type != TypeString {
		t.Errorf("Prices.currency.Type = %v, kutilgani string", currency.Type)
	}

	// Resources'dan farqli — Fields istalgan tipda bo'lishi mumkin (bu yerda
	// currency — string, son emas — va shu baribir qabul qilingan).
	if _, ok := prices.Dim("price"); ok {
		t.Error("maydon o'lchov sifatida topilmasligi kerak")
	}
}

// Nоperiodik rejim — 1С/OneBase'dagi haqiqiy xulqqa mos: periodic: false +
// audit_trail: true birga ishlatilishi mumkin (asosiy jadval UPSERT, tarix
// alohida sys_audit_log'da — StorageEngine, hali qurilmagan).
func TestLoadDir_InformationRegister_NonPeriodic(t *testing.T) {
	reg := mustLoadTestdata(t)

	wh, ok := reg.InformationRegister("ItemDefaultWarehouse")
	if !ok {
		t.Fatal("InformationRegister.ItemDefaultWarehouse topilmadi")
	}
	if wh.Periodic {
		t.Error("ItemDefaultWarehouse.Periodic = true, kutilgani false")
	}
	if !wh.AuditTrail {
		t.Error("ItemDefaultWarehouse.AuditTrail = false, kutilgani true")
	}

	item, ok := wh.Dim("item")
	if !ok {
		t.Fatal("ItemDefaultWarehouse.Dim(item) topilmadi")
	}
	if _, ok := item.RefCatalog(); !ok {
		t.Errorf("item spravochnikka bog'lanmagan, resolved = %T", item.Resolved())
	}

	warehouse, ok := wh.Field("warehouse")
	if !ok {
		t.Fatal("ItemDefaultWarehouse.Field(warehouse) topilmadi")
	}
	whCat, ok := warehouse.RefCatalog()
	if !ok || whCat != reg.Catalogs["Warehouses"] {
		t.Errorf("warehouse Catalog.Warehouses'ga bog'lanmagan, resolved = %T", warehouse.Resolved())
	}
}

// ---------------------------------------------------------------------------
// Multi-valyuta "core" andozasi (CLAUDE.md, "Ochiq ziddiyatlar" #6, 2026-09-05
// hal qilindi): Catalog.Currencies + InformationRegister.ExchangeRates
// (periodik), ISO 4217 konvensiyasi. Yangi Go tipi YO'Q — mavjud Catalog +
// InformationRegisterDef orqali qurilgan namunaviy sxema.
// ---------------------------------------------------------------------------

func TestLoadDir_MultiCurrency_CoreConvention(t *testing.T) {
	reg := mustLoadTestdata(t)

	currencies, ok := reg.Catalog("Currencies")
	if !ok {
		t.Fatal("Catalog.Currencies topilmadi")
	}
	code, ok := currencies.Attr("code")
	if !ok || code.Type != TypeString || code.Length != 3 {
		t.Errorf("Currencies.code = %+v, kutilgani string(3) — ISO 4217 alpha-3", code)
	}
	if _, ok := currencies.Attr("decimal_places"); !ok {
		t.Error("Currencies.decimal_places topilmadi")
	}

	rates, ok := reg.InformationRegister("ExchangeRates")
	if !ok {
		t.Fatal("InformationRegister.ExchangeRates topilmadi")
	}
	if !rates.Periodic {
		t.Error("ExchangeRates.Periodic = false, kutilgani true (standart) — kurs tarixi append-only saqlanishi kerak")
	}

	currency, ok := rates.Dim("currency")
	if !ok {
		t.Fatal("ExchangeRates.Dim(currency) topilmadi")
	}
	currencyCat, ok := currency.RefCatalog()
	if !ok || currencyCat != currencies {
		t.Errorf("ExchangeRates.currency Catalog.Currencies'ga bog'lanmagan, resolved = %T", currency.Resolved())
	}

	rate, ok := rates.Field("rate")
	if !ok || rate.Type != TypeDecimal {
		t.Errorf("ExchangeRates.rate = %+v, kutilgani decimal", rate)
	}
}

// ---------------------------------------------------------------------------
// §10.1 — State Machine (Document.States)
// ---------------------------------------------------------------------------

func TestDocumentDef_States(t *testing.T) {
	reg := mustLoadTestdata(t)
	sale := reg.Documents["Sale"]

	want := []string{"Draft", "ManagerApproval", "ReadyForPayment"}
	if len(sale.States) != len(want) {
		t.Fatalf("Sale.States = %v, kutilgani %v", sale.States, want)
	}
	for i, s := range want {
		if sale.States[i] != s {
			t.Errorf("Sale.States[%d] = %q, kutilgani %q (tartib buzilgan)", i, sale.States[i], s)
		}
	}
	// Birinchi holat — boshlang'ich holat (konvensiya, engine tomonidan
	// tekshirilmaydi, faqat tartib saqlanishi muhim).
	if sale.States[0] != "Draft" {
		t.Errorf("boshlang'ich holat = %q, kutilgani Draft", sale.States[0])
	}
}

// GoodsReceipt'da states umuman yo'q — bu ham to'g'ri (IXTIYORIY xususiyat).
func TestDocumentDef_States_Optional(t *testing.T) {
	reg := mustLoadTestdata(t)
	gr := reg.Documents["GoodsReceipt"]
	if len(gr.States) != 0 {
		t.Errorf("GoodsReceipt.States bo'sh bo'lishi kerak edi, olingani: %v", gr.States)
	}
}

// ---------------------------------------------------------------------------
// §10.2 — TaskDef (Ички Топшириқ)
// ---------------------------------------------------------------------------

func TestLoadDir_Task(t *testing.T) {
	reg := mustLoadTestdata(t)

	task, ok := reg.Task("ManagerApproval")
	if !ok {
		t.Fatal("Task.ManagerApproval topilmadi")
	}

	role, ok := task.Header("assignee_role")
	if !ok {
		t.Fatal("ManagerApproval.Header(assignee_role) topilmadi")
	}
	if role.Type != TypeString {
		t.Errorf("assignee_role.Type = %v, kutilgani string", role.Type)
	}

	saleRef, ok := task.Header("sale")
	if !ok {
		t.Fatal("ManagerApproval.Header(sale) topilmadi")
	}
	doc, ok := saleRef.RefDocument()
	if !ok || doc != reg.Documents["Sale"] {
		t.Errorf("sale Document.Sale'ga bog'lanmagan, resolved = %T", saleRef.Resolved())
	}
}

// ---------------------------------------------------------------------------
// §12.2 — type: enum ("Перечисления")
// ---------------------------------------------------------------------------

func TestFieldDef_Enum(t *testing.T) {
	reg := mustLoadTestdata(t)
	task, ok := reg.Task("ManagerApproval")
	if !ok {
		t.Fatal("Task.ManagerApproval topilmadi")
	}

	priority, ok := task.Header("priority")
	if !ok {
		t.Fatal("ManagerApproval.Header(priority) topilmadi")
	}
	if priority.Type != TypeEnum {
		t.Fatalf("priority.Type = %v, kutilgani enum", priority.Type)
	}
	want := []string{"Low", "Medium", "High"}
	if len(priority.Values) != len(want) {
		t.Fatalf("priority.Values = %v, kutilgani %v", priority.Values, want)
	}
	for i, v := range want {
		if priority.Values[i] != v {
			t.Errorf("priority.Values[%d] = %q, kutilgani %q (tartib buzilgan)", i, priority.Values[i], v)
		}
	}

	// enum — dimensionable (registr o'lchovi bo'la oladi, decimal'dan farqli).
	if !TypeEnum.IsDimensionable() {
		t.Error("TypeEnum.IsDimensionable() = false, kutilgani true")
	}
	if TypeEnum.IsNumeric() {
		t.Error("TypeEnum.IsNumeric() = true, kutilgani false")
	}
}

// ---------------------------------------------------------------------------
// §6.5 — BasedOnDef ("Асосида яратиш")
// ---------------------------------------------------------------------------

func TestLoadDir_BasedOn(t *testing.T) {
	reg := mustLoadTestdata(t)
	sale := reg.Documents["Sale"]

	if len(sale.BasedOn) != 1 {
		t.Fatalf("Sale.BasedOn soni = %d, kutilgani 1", len(sale.BasedOn))
	}
	bo := sale.BasedOn[0]
	if bo.SourceName != "GoodsReceipt" {
		t.Errorf("BasedOn[0].SourceName = %q, kutilgani GoodsReceipt", bo.SourceName)
	}
	src, ok := bo.Source()
	if !ok {
		t.Fatal("BasedOn[0].Source() hal qilinmagan")
	}
	if src != reg.Documents["GoodsReceipt"] {
		t.Error("BasedOn[0].Source() noto'g'ri hujjatga bog'langan")
	}
	if bo.FillScript == "" {
		t.Error("BasedOn[0].FillScript yuklanmagan")
	}

	// based_on fill skripti — post skriptidan (TengoScript) MUSTAQIL, bir-birini
	// bosib yozmasligi kerak.
	if bo.FillScript == sale.TengoScript {
		t.Error("based_on fill skripti post skripti bilan aralashib ketdi")
	}
}

// ---------------------------------------------------------------------------
// §6.4 — Боғланиш дарахти (document dependency graph)
// ---------------------------------------------------------------------------

func TestDocumentDef_DependencyGraph(t *testing.T) {
	reg := mustLoadTestdata(t)
	sale := reg.Documents["Sale"]
	gr := reg.Documents["GoodsReceipt"]

	// Sale.base_doc = Ref(Document.GoodsReceipt) -> Sale GoodsReceipt'ga bog'liq.
	deps := sale.DependsOn()
	if len(deps) != 1 || deps[0] != gr {
		t.Fatalf("Sale.DependsOn() = %v, kutilgani [GoodsReceipt]", deps)
	}

	// Teskari qirra: GoodsReceipt.Dependents() ichida Sale bo'lishi kerak.
	dependents := gr.Dependents()
	found := false
	for _, d := range dependents {
		if d == sale {
			found = true
		}
	}
	if !found {
		t.Errorf("GoodsReceipt.Dependents() ichida Sale yo'q: %v", dependents)
	}

	// GoodsReceipt hech qanday boshqa hujjatga Ref() orqali ishora qilmaydi.
	if len(gr.DependsOn()) != 0 {
		t.Errorf("GoodsReceipt.DependsOn() bo'sh bo'lishi kerak edi, olingani: %v", gr.DependsOn())
	}

	// Sale hech kimga "dependent" emas (hozircha uni hech kim ishora qilmaydi).
	if len(sale.Dependents()) != 0 {
		t.Errorf("Sale.Dependents() bo'sh bo'lishi kerak edi, olingani: %v", sale.Dependents())
	}
}

// O'z-o'ziga ishora (self-loop) dependsOn/dependents ichida paydo bo'lmasligi
// kerak — daraxt aylanma bo'lib qolmasin.
func TestDocumentDef_DependencyGraph_ExcludesSelfLoop(t *testing.T) {
	fsys := fstest.MapFS{
		"documents/d.yaml": &fstest.MapFile{Data: []byte(
			"kind: document\nname: D\nheader:\n  - name: number\n    type: string\n  - name: parent\n    type: ref\n    ref: Document.D\n")},
	}
	reg, err := LoadFS(fsys, ".")
	if err != nil {
		t.Fatalf("kutilmagan xato:\n%v", err)
	}
	d := reg.Documents["D"]
	if len(d.DependsOn()) != 0 {
		t.Errorf("o'z-o'ziga ishora DependsOn()'da bo'lmasligi kerak, olingani: %v", d.DependsOn())
	}
	if len(d.Dependents()) != 0 {
		t.Errorf("o'z-o'ziga ishora Dependents()'da bo'lmasligi kerak, olingani: %v", d.Dependents())
	}
}
