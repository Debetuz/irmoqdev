package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// ---------------------------------------------------------------------------
// Happy path — haqiqiy testdata katalogi
// ---------------------------------------------------------------------------

func TestLoadDir_HappyPath(t *testing.T) {
	reg, err := LoadDir("testdata/schema")
	if err != nil {
		t.Fatalf("yuklashda kutilmagan xato:\n%v", err)
	}

	if got, want := len(reg.Catalogs), 4; got != want {
		t.Errorf("Catalogs soni = %d, kutilgani %d", got, want)
	}
	if got, want := len(reg.Registers), 2; got != want {
		t.Errorf("Registers soni = %d, kutilgani %d", got, want)
	}
	if got, want := len(reg.Documents), 2; got != want {
		t.Errorf("Documents soni = %d, kutilgani %d", got, want)
	}
	if got, want := len(reg.InformationRegisters), 3; got != want {
		t.Errorf("InformationRegisters soni = %d, kutilgani %d", got, want)
	}
	if got, want := len(reg.ChartsOfCharacteristics), 1; got != want {
		t.Errorf("ChartsOfCharacteristics soni = %d, kutilgani %d", got, want)
	}
	if got, want := len(reg.Processors), 1; got != want {
		t.Errorf("Processors soni = %d, kutilgani %d", got, want)
	}
	if got, want := len(reg.Tasks), 1; got != want {
		t.Errorf("Tasks soni = %d, kutilgani %d", got, want)
	}
	if got, want := len(reg.ChartsOfCalculations), 1; got != want {
		t.Errorf("ChartsOfCalculations soni = %d, kutilgani %d", got, want)
	}
	if got, want := len(reg.CalculationRegisters), 1; got != want {
		t.Errorf("CalculationRegisters soni = %d, kutilgani %d", got, want)
	}
	if reg.Version == "" {
		t.Error("Version bo'sh")
	}
}

func TestLink_RefsResolveToPointers(t *testing.T) {
	reg := mustLoadTestdata(t)

	items, ok := reg.Catalog("Items")
	if !ok {
		t.Fatal("Catalog.Items topilmadi")
	}
	unit, ok := items.Attr("unit")
	if !ok {
		t.Fatal("Items.unit topilmadi")
	}
	units, ok := unit.RefCatalog()
	if !ok {
		t.Fatalf("Items.unit spravochnikka bog'lanmagan, resolved = %T", unit.Resolved())
	}
	if units != reg.Catalogs["Units"] {
		t.Error("Items.unit boshqa obyektga bog'langan — pointer aynan Catalog.Units bo'lishi kerak")
	}

	sale, _ := reg.Document("Sale")
	base, ok := sale.Header("base_doc")
	if !ok {
		t.Fatal("Sale.base_doc topilmadi")
	}
	gr, ok := base.RefDocument()
	if !ok {
		t.Fatalf("Sale.base_doc hujjatga bog'lanmagan, resolved = %T", base.Resolved())
	}
	if gr != reg.Documents["GoodsReceipt"] {
		t.Error("Sale.base_doc noto'g'ri hujjatga bog'langan")
	}
}

// Bu test aynan "map qiymat nusxasini saqlaydi" tuzog'ini qo'riqlaydi:
// agar lookup map'lar Link'dan OLDIN qurilsa, map ichidagi FieldDef nusxalarida
// resolved nil bo'lib qoladi va xato faqat runtime'da chiqadi.
func TestFinalize_MapCopiesCarryResolvedPointer(t *testing.T) {
	reg := mustLoadTestdata(t)

	// Slice orqali
	items := reg.Catalogs["Items"]
	var fromSlice any
	for _, f := range items.Attributes {
		if f.Name == "unit" {
			fromSlice = f.Resolved()
		}
	}
	// Map orqali
	fromMap, _ := items.Attr("unit")

	if fromSlice == nil {
		t.Fatal("slice'dagi FieldDef.resolved nil")
	}
	if fromMap.Resolved() == nil {
		t.Fatal("map'dagi FieldDef nusxasida resolved nil — lookup map Link'dan oldin qurilgan")
	}
	if fromSlice != fromMap.Resolved() {
		t.Error("slice va map bir xil obyektga ishora qilmayapti")
	}

	sale := reg.Documents["Sale"]
	prod, ok := sale.TableField("items", "product")
	if !ok {
		t.Fatal("Sale.items.product topilmadi")
	}
	if _, ok := prod.RefCatalog(); !ok {
		t.Error("tabel qismidagi ref map nusxasida bog'lanmagan")
	}
}

func TestLink_PostRegisters(t *testing.T) {
	reg := mustLoadTestdata(t)
	sale := reg.Documents["Sale"]

	defs := sale.PostRegisterDefs()
	if len(defs) != 2 {
		t.Fatalf("Sale.PostRegisterDefs soni = %d, kutilgani 2", len(defs))
	}
	if defs[0] != reg.Registers["Stock"] || defs[1] != reg.Registers["Sales"] {
		t.Error("post_registers tartibi yoki pointerlari noto'g'ri")
	}
	if sale.TengoScript == "" {
		t.Error("Tengo skripti yuklanmagan")
	}
	if !strings.Contains(sale.TengoScript, "get_balance") {
		t.Error("Tengo skripti mazmuni kutilganidek emas")
	}
}

func TestLink_PostLedgers(t *testing.T) {
	fsys := fstest.MapFS{
		"charts/main.yaml": &fstest.MapFile{Data: []byte(
			"kind: chart_of_accounts\nname: Main\naccounts:\n  - name: acc_51\n    code: \"51\"\n    title: \"Kassa\"\n",
		)},
		"accounting_registers/journal.yaml": &fstest.MapFile{Data: []byte(
			"kind: accounting_register\nname: JournalEntry\nchart: Main\nresources:\n  - name: amount\n    type: decimal\n    precision: 18\n    scale: 2\n",
		)},
		"documents/d.yaml": &fstest.MapFile{Data: []byte(
			"kind: document\nname: D\nheader:\n  - name: number\n    type: string\n    length: 20\npost_ledgers: [JournalEntry]\nscript_inline: \"x := 1\"\n",
		)},
	}
	reg, err := LoadFS(fsys, ".")
	if err != nil {
		t.Fatalf("yuklashda kutilmagan xato: %v", err)
	}
	d := reg.Documents["D"]
	defs := d.PostLedgerDefs()
	if len(defs) != 1 || defs[0] != reg.AccountingRegisters["JournalEntry"] {
		t.Fatalf("D.PostLedgerDefs() = %v, kutilgani [JournalEntry pointer]", defs)
	}
}

func TestRegister_KindAndLockOrder(t *testing.T) {
	reg := mustLoadTestdata(t)

	stock := reg.Registers["Stock"]
	if stock.Kind != KindBalance {
		t.Errorf("Stock.Kind = %v, kutilgani balance", stock.Kind)
	}
	if got := strings.Join(stock.LockDimensionOrder, ","); got != "warehouse,product" {
		t.Errorf("Stock.LockDimensionOrder = %q", got)
	}

	sales := reg.Registers["Sales"]
	if sales.Kind != KindTurnover {
		t.Errorf("Sales.Kind = %v, kutilgani turnover", sales.Kind)
	}
	if len(sales.LockDimensionOrder) != 0 {
		t.Error("turnover registrda lock_order bo'lmasligi kerak")
	}

	if _, ok := stock.Dim("warehouse"); !ok {
		t.Error("Stock.Dim(warehouse) topilmadi")
	}
	if _, ok := stock.Res("quantity"); !ok {
		t.Error("Stock.Res(quantity) topilmadi")
	}
	if _, ok := stock.Dim("quantity"); ok {
		t.Error("resurs o'lchov sifatida topilmasligi kerak")
	}
}

// Ruxsat etilgan barcha diskret tiplar o'lchov (dimension) sifatida ishlashi kerak:
// uuid, int, string, timestamp, bool, ref. Faqat decimal taqiqlangan (2026-08-20
// qarori — DataType.IsDimensionable() izohiga qarang).
func TestRegister_AllowedDimensionTypes(t *testing.T) {
	fsys := fstest.MapFS{
		"catalogs/c.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: C\nattributes:\n  - name: x\n    type: bool\n")},
		"registers/r.yaml": &fstest.MapFile{Data: []byte(
			"kind: register\n" +
				"name: R\n" +
				"type: turnover\n" +
				"dimensions:\n" +
				"  - name: a\n    type: uuid\n" +
				"  - name: b\n    type: int\n" +
				"  - name: c\n    type: string\n    length: 10\n" +
				"  - name: d\n    type: timestamp\n" +
				"  - name: e\n    type: bool\n" +
				"  - name: f\n    type: ref\n    ref: Catalog.C\n" +
				"resources:\n" +
				"  - name: q\n    type: int\n")},
	}
	if _, err := LoadFS(fsys, "."); err != nil {
		t.Fatalf("diskret dimension tiplari rad etildi:\n%v", err)
	}
}

// ---------------------------------------------------------------------------
// Version — deterministik hash
// ---------------------------------------------------------------------------

func TestVersion_IsDeterministicAndContentSensitive(t *testing.T) {
	a := mustLoadTestdata(t)
	b := mustLoadTestdata(t)
	if a.Version != b.Version {
		t.Fatalf("bir xil sxema uchun har xil Version: %s != %s", a.Version, b.Version)
	}

	base := minimalFS()
	r1, err := LoadFS(base, ".")
	if err != nil {
		t.Fatalf("kutilmagan xato: %v", err)
	}

	changed := minimalFS()
	changed["catalogs/items.yaml"] = &fstest.MapFile{Data: []byte(
		"kind: catalog\nname: Items\nattributes:\n  - name: code\n    type: string\n    length: 30\n")}
	r2, err := LoadFS(changed, ".")
	if err != nil {
		t.Fatalf("kutilmagan xato: %v", err)
	}
	if r1.Version == r2.Version {
		t.Error("sxema o'zgardi, lekin Version o'zgarmadi")
	}
}

func TestVersion_ChangesWhenScriptChanges(t *testing.T) {
	a := minimalFS()
	r1, err := LoadFS(a, ".")
	if err != nil {
		t.Fatalf("kutilmagan xato: %v", err)
	}

	b := minimalFS()
	b["scripts/x.tengo"] = &fstest.MapFile{Data: []byte("// boshqa skript\n")}
	r2, err := LoadFS(b, ".")
	if err != nil {
		t.Fatalf("kutilmagan xato: %v", err)
	}
	if r1.Version == r2.Version {
		t.Error("Tengo skripti o'zgardi, lekin Version o'zgarmadi")
	}
}

// ---------------------------------------------------------------------------
// Fail-fast validatsiya
// ---------------------------------------------------------------------------

func TestValidation(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			name:  "topilmagan ref",
			files: map[string]string{"catalogs/a.yaml": "kind: catalog\nname: A\nattributes:\n  - name: x\n    type: ref\n    ref: Catalog.Yoq\n"},
			want:  "Catalog.Yoq topilmadi",
		},
		{
			name:  "ref formati noto'g'ri",
			files: map[string]string{"catalogs/a.yaml": "kind: catalog\nname: A\nattributes:\n  - name: x\n    type: ref\n    ref: Items\n"},
			want:  "ref formati noto'g'ri",
		},
		{
			name:  "ref turi noma'lum",
			files: map[string]string{"catalogs/a.yaml": "kind: catalog\nname: A\nattributes:\n  - name: x\n    type: ref\n    ref: Registr.Stock\n"},
			want:  "ref turi noma'lum",
		},
		{
			name:  "ref'siz ref tipi",
			files: map[string]string{"catalogs/a.yaml": "kind: catalog\nname: A\nattributes:\n  - name: x\n    type: ref\n"},
			want:  "ref majburiy",
		},
		{
			name:  "ortiqcha ref",
			files: map[string]string{"catalogs/a.yaml": "kind: catalog\nname: A\nattributes:\n  - name: x\n    type: string\n    ref: Catalog.A\n"},
			want:  "ref faqat type: ref uchun",
		},
		{
			name:  "noma'lum tip",
			files: map[string]string{"catalogs/a.yaml": "kind: catalog\nname: A\nattributes:\n  - name: x\n    type: money\n"},
			want:  "noma'lum tip",
		},
		{
			name:  "tip ko'rsatilmagan",
			files: map[string]string{"catalogs/a.yaml": "kind: catalog\nname: A\nattributes:\n  - name: x\n"},
			want:  "tip ko'rsatilmagan",
		},
		{
			name:  "decimal precision yo'q",
			files: map[string]string{"catalogs/a.yaml": "kind: catalog\nname: A\nattributes:\n  - name: x\n    type: decimal\n"},
			want:  "precision > 0",
		},
		{
			name:  "scale precision'dan katta",
			files: map[string]string{"catalogs/a.yaml": "kind: catalog\nname: A\nattributes:\n  - name: x\n    type: decimal\n    precision: 4\n    scale: 6\n"},
			want:  "precision'dan",
		},
		{
			name:  "length faqat string uchun",
			files: map[string]string{"catalogs/a.yaml": "kind: catalog\nname: A\nattributes:\n  - name: x\n    type: bool\n    length: 5\n"},
			want:  "length faqat type: string",
		},
		{
			name:  "maydon nomi takrorlangan",
			files: map[string]string{"catalogs/a.yaml": "kind: catalog\nname: A\nattributes:\n  - name: x\n    type: bool\n  - name: X\n    type: bool\n"},
			want:  "takrorlanmoqda",
		},
		{
			name:  "zaxiralangan maydon nomi",
			files: map[string]string{"catalogs/a.yaml": "kind: catalog\nname: A\nattributes:\n  - name: id\n    type: string\n"},
			want:  "xizmat ustuni",
		},
		{
			name:  "maydon nomi identifikator emas",
			files: map[string]string{"catalogs/a.yaml": "kind: catalog\nname: A\nattributes:\n  - name: \"2x\"\n    type: bool\n"},
			want:  "identifikator bo'lishi kerak",
		},
		{
			name: "obyekt nomi takrorlangan",
			files: map[string]string{
				"catalogs/a.yaml": "kind: catalog\nname: A\nattributes:\n  - name: x\n    type: bool\n",
				"catalogs/b.yaml": "kind: catalog\nname: a\nattributes:\n  - name: x\n    type: bool\n",
			},
			want: "takrorlanmoqda",
		},
		{
			name:  "noma'lum YAML kaliti",
			files: map[string]string{"catalogs/a.yaml": "kind: catalog\nname: A\nattribute:\n  - name: x\n    type: bool\n"},
			want:  "YAML xatosi",
		},
		{
			name:  "noma'lum kind",
			files: map[string]string{"other/a.yaml": "kind: enum\nname: A\n"},
			want:  "noma'lum kind",
		},
		{
			name:  "kind aniqlanmadi",
			files: map[string]string{"other/a.yaml": "name: A\n"},
			want:  "kind ko'rsatilmagan",
		},
		{
			name:  "registr turi noto'g'ri",
			files: map[string]string{"registers/r.yaml": "kind: register\nname: R\ntype: остаток\ndimensions:\n  - name: d\n    type: string\nresources:\n  - name: q\n    type: int\n"},
			want:  "noma'lum tur",
		},
		{
			name:  "resurs son emas",
			files: map[string]string{"registers/r.yaml": "kind: register\nname: R\ntype: turnover\ndimensions:\n  - name: d\n    type: string\nresources:\n  - name: q\n    type: string\n"},
			want:  "resurs faqat son",
		},
		{
			name:  "o'lchovsiz registr",
			files: map[string]string{"registers/r.yaml": "kind: register\nname: R\ntype: turnover\nresources:\n  - name: q\n    type: int\n"},
			want:  "kamida bitta o'lchov",
		},
		{
			name:  "resurssiz registr",
			files: map[string]string{"registers/r.yaml": "kind: register\nname: R\ntype: turnover\ndimensions:\n  - name: d\n    type: string\n"},
			want:  "kamida bitta resurs",
		},
		{
			name:  "balance registrda lock_order yo'q",
			files: map[string]string{"registers/r.yaml": "kind: register\nname: R\ntype: balance\ndimensions:\n  - name: d\n    type: string\nresources:\n  - name: q\n    type: int\n"},
			want:  "lock_order majburiy",
		},
		{
			name:  "lock_order to'liq emas",
			files: map[string]string{"registers/r.yaml": "kind: register\nname: R\ntype: balance\ndimensions:\n  - name: d1\n    type: string\n  - name: d2\n    type: string\nresources:\n  - name: q\n    type: int\nlock_order: [d1]\n"},
			want:  "lock_order'da ko'rsatilmagan",
		},
		{
			name:  "lock_order'da begona nom",
			files: map[string]string{"registers/r.yaml": "kind: register\nname: R\ntype: balance\ndimensions:\n  - name: d1\n    type: string\nresources:\n  - name: q\n    type: int\nlock_order: [d1, q]\n"},
			want:  "o'lchovlar orasida yo'q",
		},
		{
			name:  "o'lchov va resurs nomi to'qnashdi",
			files: map[string]string{"registers/r.yaml": "kind: register\nname: R\ntype: turnover\ndimensions:\n  - name: q\n    type: string\nresources:\n  - name: q\n    type: int\n"},
			want:  "ustunlari to'qnashadi",
		},
		{
			name:  "decimal turdagi o'lchov taqiqlangan",
			files: map[string]string{"registers/r.yaml": "kind: register\nname: R\ntype: turnover\ndimensions:\n  - name: d\n    type: decimal\n    precision: 10\n    scale: 2\nresources:\n  - name: q\n    type: int\n"},
			want:  "o'lchov faqat diskret tip",
		},
		{
			name:  "Processor skriptsiz",
			files: map[string]string{"processors/p.yaml": "kind: processor\nname: P\n"},
			want:  "Tengo skripti (script yoki script_inline) majburiy",
		},
		{
			name:  "Processor script va script_inline birga",
			files: map[string]string{"processors/p.yaml": "kind: processor\nname: P\nscript: a.tengo\nscript_inline: \"x := 1\"\n"},
			want:  "birga berilmaydi",
		},
		{
			name:  "Processor skript fayli yo'q",
			files: map[string]string{"processors/p.yaml": "kind: processor\nname: P\nscript: scripts/yoq.tengo\n"},
			want:  "skript fayli o'qilmadi",
		},
		{
			name:  "ПВР bo'sh",
			files: map[string]string{"charts_of_calculations/c.yaml": "kind: chart_of_calculations\nname: C\n"},
			want:  "kamida bitta hisob-kitob turi",
		},
		{
			name:  "ПВР turi o'zini o'zi siqib chiqaradi",
			files: map[string]string{"charts_of_calculations/c.yaml": "kind: chart_of_calculations\nname: C\ntypes:\n  - name: A\n    displaces: [A]\n"},
			want:  "o'zini o'zi siqib chiqara olmaydi",
		},
		{
			name:  "ПВР turi takrorlangan",
			files: map[string]string{"charts_of_calculations/c.yaml": "kind: chart_of_calculations\nname: C\ntypes:\n  - name: A\n  - name: A\n"},
			want:  "takrorlangan",
		},
		{
			name:  "ПВР displaces topilmadi",
			files: map[string]string{"charts_of_calculations/c.yaml": "kind: chart_of_calculations\nname: C\ntypes:\n  - name: A\n    displaces: [Yoq]\n"},
			want:  "CalculationType.Yoq topilmadi",
		},
		{
			name:  "ПВР displaces grafida to'g'ridan-to'g'ri sikl (A<->B)",
			files: map[string]string{"charts_of_calculations/c.yaml": "kind: chart_of_calculations\nname: C\ntypes:\n  - name: A\n    displaces: [B]\n  - name: B\n    displaces: [A]\n"},
			want:  "siqib chiqarish grafida sikl bor",
		},
		{
			name:  "ПВР displaces grafida bilvosita sikl (A->B->C->A)",
			files: map[string]string{"charts_of_calculations/c.yaml": "kind: chart_of_calculations\nname: C\ntypes:\n  - name: A\n    displaces: [B]\n  - name: B\n    displaces: [C]\n  - name: C\n    displaces: [A]\n"},
			want:  "siqib chiqarish grafida sikl bor",
		},
		{
			name:  "ПВР turi uchun script va script_inline birga",
			files: map[string]string{"charts_of_calculations/c.yaml": "kind: chart_of_calculations\nname: C\ntypes:\n  - name: A\n    script: scripts/a.tengo\n    script_inline: \"x := 1\"\n"},
			want:  "script va script_inline birga berilmaydi",
		},
		{
			name:  "ПВР turi skript fayli topilmadi",
			files: map[string]string{"charts_of_calculations/c.yaml": "kind: chart_of_calculations\nname: C\ntypes:\n  - name: A\n    script: scripts/yoq.tengo\n"},
			want:  "skript fayli o'qilmadi",
		},
		{
			name:  "CalculationRegister chart yo'q",
			files: map[string]string{"calculation_registers/r.yaml": "kind: calculation_register\nname: R\nresources:\n  - name: amount\n    type: decimal\n    precision: 10\n    scale: 2\n"},
			want:  "chart ko'rsatilmagan",
		},
		{
			name:  "CalculationRegister chart topilmadi",
			files: map[string]string{"calculation_registers/r.yaml": "kind: calculation_register\nname: R\nchart: Yoq\nresources:\n  - name: amount\n    type: decimal\n    precision: 10\n    scale: 2\n"},
			want:  "ChartOfCalculations.Yoq topilmadi",
		},
		{
			name:  "CalculationRegister resurssiz",
			files: map[string]string{"calculation_registers/r.yaml": "kind: calculation_register\nname: R\nchart: Yoq\n"},
			want:  "kamida bitta resurs",
		},
		{
			name:  "CalculationRegister implicit ustun bilan to'qnashuv",
			files: map[string]string{"calculation_registers/r.yaml": "kind: calculation_register\nname: R\nchart: Yoq\nresources:\n  - name: amount\n    type: decimal\n    precision: 10\n    scale: 2\nattributes:\n  - name: calculation_type\n    type: string\n"},
			want:  "engine'ning implicit ustuni",
		},
		{
			name:  "ПВХ xususiyatsiz",
			files: map[string]string{"charts_of_characteristics/c.yaml": "kind: chart_of_characteristics\nname: C\n"},
			want:  "kamida bitta xususiyat",
		},
		{
			name:  "ПВХ xususiyat nomi takrorlangan",
			files: map[string]string{"charts_of_characteristics/c.yaml": "kind: chart_of_characteristics\nname: C\ncharacteristics:\n  - name: x\n    type: string\n  - name: X\n    type: bool\n"},
			want:  "takrorlanmoqda",
		},
		{
			name:  "ПВХ xususiyat ref topilmadi",
			files: map[string]string{"charts_of_characteristics/c.yaml": "kind: chart_of_characteristics\nname: C\ncharacteristics:\n  - name: x\n    type: ref\n    ref: Catalog.Yoq\n"},
			want:  "Catalog.Yoq topilmadi",
		},
		{
			name:  "ChartOfCharacteristics ref topilmadi",
			files: map[string]string{"catalogs/a.yaml": "kind: catalog\nname: A\nattributes:\n  - name: x\n    type: ref\n    ref: ChartOfCharacteristics.Yoq\n"},
			want:  "ChartOfCharacteristics.Yoq topilmadi",
		},
		{
			name:  "ma'lumot registri o'lchovsiz",
			files: map[string]string{"information_registers/p.yaml": "kind: information_register\nname: P\nfields:\n  - name: v\n    type: string\n"},
			want:  "kamida bitta o'lchov",
		},
		{
			name:  "ma'lumot registri maydonsiz",
			files: map[string]string{"information_registers/p.yaml": "kind: information_register\nname: P\ndimensions:\n  - name: d\n    type: string\n"},
			want:  "kamida bitta maydon",
		},
		{
			name:  "ma'lumot registri o'lchovi decimal taqiqlangan",
			files: map[string]string{"information_registers/p.yaml": "kind: information_register\nname: P\ndimensions:\n  - name: d\n    type: decimal\n    precision: 10\n    scale: 2\nfields:\n  - name: v\n    type: string\n"},
			want:  "o'lchov faqat diskret tip",
		},
		{
			name:  "ma'lumot registri maydon nomi to'qnashdi",
			files: map[string]string{"information_registers/p.yaml": "kind: information_register\nname: P\ndimensions:\n  - name: v\n    type: string\nfields:\n  - name: v\n    type: string\n"},
			want:  "ustunlari to'qnashadi",
		},
		{
			name:  "hujjat holati takrorlangan",
			files: map[string]string{"documents/d.yaml": "kind: document\nname: D\nheader:\n  - name: n\n    type: string\nstates: [Draft, Draft]\n"},
			want:  "takrorlangan",
		},
		{
			name:  "hujjat holati noto'g'ri identifikator",
			files: map[string]string{"documents/d.yaml": "kind: document\nname: D\nheader:\n  - name: n\n    type: string\nstates: [\"Not A Valid Name\"]\n"},
			want:  "identifikator bo'lishi kerak",
		},
		{
			name:  "enum values bo'sh",
			files: map[string]string{"catalogs/c.yaml": "kind: catalog\nname: C\nattributes:\n  - name: x\n    type: enum\n"},
			want:  "values majburiy",
		},
		{
			name:  "enum values takrorlangan",
			files: map[string]string{"catalogs/c.yaml": "kind: catalog\nname: C\nattributes:\n  - name: x\n    type: enum\n    values: [A, A]\n"},
			want:  "takrorlangan",
		},
		{
			name:  "enum qiymati identifikator emas",
			files: map[string]string{"catalogs/c.yaml": "kind: catalog\nname: C\nattributes:\n  - name: x\n    type: enum\n    values: [\"not valid\"]\n"},
			want:  "identifikator bo'lishi kerak",
		},
		{
			name:  "values faqat enum uchun",
			files: map[string]string{"catalogs/c.yaml": "kind: catalog\nname: C\nattributes:\n  - name: x\n    type: string\n    values: [A]\n"},
			want:  "values faqat type: enum uchun",
		},
		{
			name:  "task sarlavhasi bo'sh",
			files: map[string]string{"tasks/t.yaml": "kind: task\nname: T\n"},
			want:  "sarlavha maydonlari bo'sh",
		},
		{
			name:  "task havolasi topilmadi",
			files: map[string]string{"tasks/t.yaml": "kind: task\nname: T\nheader:\n  - name: doc\n    type: ref\n    ref: Document.Yoq\n"},
			want:  "Document.Yoq topilmadi",
		},
		{
			name:  "audit_trail periodik registrda taqiqlangan",
			files: map[string]string{"information_registers/p.yaml": "kind: information_register\nname: P\naudit_trail: true\ndimensions:\n  - name: d\n    type: string\nfields:\n  - name: v\n    type: string\n"},
			want:  "audit_trail faqat periodic: false bilan birga",
		},
		{
			name:  "based_on source bo'sh",
			files: map[string]string{"documents/d.yaml": "kind: document\nname: D\nheader:\n  - name: number\n    type: string\nbased_on:\n  - script_inline: \"x := 1\"\n"},
			want:  "based_on[0].source bo'sh",
		},
		{
			name:  "based_on manba takrorlangan",
			files: map[string]string{"documents/d.yaml": "kind: document\nname: D\nheader:\n  - name: number\n    type: string\nbased_on:\n  - source: D\n    script_inline: \"a\"\n  - source: D\n    script_inline: \"b\"\n"},
			want:  "based_on manbasi",
		},
		{
			name:  "based_on script va script_inline birga",
			files: map[string]string{"documents/d.yaml": "kind: document\nname: D\nheader:\n  - name: number\n    type: string\nbased_on:\n  - source: D\n    script: a.tengo\n    script_inline: \"x := 1\"\n"},
			want:  "birga berilmaydi",
		},
		{
			name:  "based_on skript yo'q",
			files: map[string]string{"documents/d.yaml": "kind: document\nname: D\nheader:\n  - name: number\n    type: string\nbased_on:\n  - source: D\n"},
			want:  "to'ldirish skripti",
		},
		{
			name:  "based_on manba topilmadi",
			files: map[string]string{"documents/d.yaml": "kind: document\nname: D\nheader:\n  - name: number\n    type: string\nbased_on:\n  - source: Yoq\n    script_inline: \"x := 1\"\n"},
			want:  "manba sifatida ko'rsatilgan Document.Yoq topilmadi",
		},
		{
			name:  "hujjat registri topilmadi",
			files: map[string]string{"documents/d.yaml": "kind: document\nname: D\nheader:\n  - name: number\n    type: string\npost_registers: [Yoq]\nscript_inline: \"x := 1\"\n"},
			want:  "Register.Yoq topilmadi",
		},
		{
			name:  "post_registers bor, skript yo'q",
			files: map[string]string{"documents/d.yaml": "kind: document\nname: D\nheader:\n  - name: number\n    type: string\npost_registers: [R]\n"},
			want:  "Tengo skripti yo'q",
		},
		{
			name:  "script va script_inline birga",
			files: map[string]string{"documents/d.yaml": "kind: document\nname: D\nheader:\n  - name: number\n    type: string\nscript: a.tengo\nscript_inline: \"x := 1\"\n"},
			want:  "birga berilmaydi",
		},
		{
			name:  "skript fayli yo'q",
			files: map[string]string{"documents/d.yaml": "kind: document\nname: D\nheader:\n  - name: number\n    type: string\nscript: scripts/yoq.tengo\n"},
			want:  "skript fayli o'qilmadi",
		},
		{
			name:  "bo'sh tabel qismi",
			files: map[string]string{"documents/d.yaml": "kind: document\nname: D\nheader:\n  - name: number\n    type: string\ntabular_sections:\n  items: []\n"},
			want:  "tabel qismi bo'sh",
		},
		{
			name:  "sarlavha bo'sh",
			files: map[string]string{"documents/d.yaml": "kind: document\nname: D\nheader: []\n"},
			want:  "sarlavha maydonlari bo'sh",
		},
		{
			name:  "post_registers takrorlangan",
			files: map[string]string{"documents/d.yaml": "kind: document\nname: D\nheader:\n  - name: number\n    type: string\npost_registers: [R, R]\nscript_inline: \"x := 1\"\n"},
			want:  "takrorlangan",
		},
		{
			name:  "hujjat AccountingRegister topilmadi",
			files: map[string]string{"documents/d.yaml": "kind: document\nname: D\nheader:\n  - name: number\n    type: string\npost_ledgers: [Yoq]\nscript_inline: \"x := 1\"\n"},
			want:  "AccountingRegister.Yoq topilmadi",
		},
		{
			name:  "post_ledgers bor, skript yo'q",
			files: map[string]string{"documents/d.yaml": "kind: document\nname: D\nheader:\n  - name: number\n    type: string\npost_ledgers: [L]\n"},
			want:  "Tengo skripti yo'q",
		},
		{
			name:  "YAML sintaksis xatosi",
			files: map[string]string{"catalogs/a.yaml": "kind: catalog\nname: [A\n"},
			want:  "YAML",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fsys := fstest.MapFS{}
			for p, c := range tc.files {
				fsys[p] = &fstest.MapFile{Data: []byte(c)}
			}
			reg, err := LoadFS(fsys, ".")
			if err == nil {
				t.Fatalf("xato kutilgandi (%q), lekin sxema muvaffaqiyatli yuklandi", tc.want)
			}
			if reg != nil {
				t.Error("xato holatida registry nil bo'lishi kerak")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("xato xabarida %q yo'q.\nOlingan:\n%v", tc.want, err)
			}
		})
	}
}

func TestValidation_ErrorsAreAccumulated(t *testing.T) {
	fsys := fstest.MapFS{
		"catalogs/a.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: A\nattributes:\n  - name: x\n    type: money\n  - name: y\n    type: decimal\n  - name: id\n    type: bool\n")},
	}
	_, err := LoadFS(fsys, ".")
	if err == nil {
		t.Fatal("xato kutilgandi")
	}
	var errs SchemaErrors
	if !asSchemaErrors(err, &errs) {
		t.Fatalf("SchemaErrors kutilgandi, olingani %T", err)
	}
	if len(errs) < 3 {
		t.Errorf("uchala xato ham yig'ilishi kerak edi, olingani %d:\n%v", len(errs), err)
	}
	for _, e := range errs {
		if e.File != "catalogs/a.yaml" {
			t.Errorf("xatoda fayl nomi noto'g'ri: %q", e.File)
		}
		if e.Path == "" {
			t.Errorf("xatoda manzil (path) yo'q: %v", e)
		}
	}
}

func TestLoad_EmptyDirIsError(t *testing.T) {
	_, err := LoadFS(fstest.MapFS{"readme.txt": &fstest.MapFile{Data: []byte("hi")}}, ".")
	if err == nil || !strings.Contains(err.Error(), "topilmadi") {
		t.Fatalf("bo'sh sxema uchun xato kutilgandi, olingani: %v", err)
	}
}

// ---------------------------------------------------------------------------
// kind'ni papkadan aniqlash
// ---------------------------------------------------------------------------

func TestInferKindFromDirectory(t *testing.T) {
	fsys := fstest.MapFS{
		"catalogs/units.yaml": &fstest.MapFile{Data: []byte(
			"name: Units\nattributes:\n  - name: code\n    type: string\n    length: 10\n")},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte(
			"name: Stock\ntype: turnover\ndimensions:\n  - name: unit\n    type: ref\n    ref: Catalog.Units\nresources:\n  - name: qty\n    type: int\n")},
		"documents/d.yaml": &fstest.MapFile{Data: []byte(
			"name: D\nheader:\n  - name: number\n    type: string\n")},
	}
	reg, err := LoadFS(fsys, ".")
	if err != nil {
		t.Fatalf("kutilmagan xato:\n%v", err)
	}
	if _, ok := reg.Catalog("Units"); !ok {
		t.Error("catalog papkadan aniqlanmadi")
	}
	if _, ok := reg.Register("Stock"); !ok {
		t.Error("register papkadan aniqlanmadi")
	}
	if _, ok := reg.Document("D"); !ok {
		t.Error("document papkadan aniqlanmadi")
	}
}

// ---------------------------------------------------------------------------
// Yordamchilar
// ---------------------------------------------------------------------------

func mustLoadTestdata(t *testing.T) *SchemaRegistry {
	t.Helper()
	reg, err := LoadDir("testdata/schema")
	if err != nil {
		t.Fatalf("testdata yuklanmadi:\n%v", err)
	}
	return reg
}

func minimalFS() fstest.MapFS {
	return fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: Items\nattributes:\n  - name: code\n    type: string\n    length: 20\n")},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte(
			"kind: register\nname: Stock\ntype: balance\ndimensions:\n  - name: product\n    type: ref\n    ref: Catalog.Items\nresources:\n  - name: qty\n    type: decimal\n    precision: 18\n    scale: 3\nlock_order: [product]\n")},
		"documents/x.yaml": &fstest.MapFile{Data: []byte(
			"kind: document\nname: X\nheader:\n  - name: number\n    type: string\n    length: 20\npost_registers: [Stock]\nscript: scripts/x.tengo\n")},
		"scripts/x.tengo": &fstest.MapFile{Data: []byte("// bo'sh\n")},
	}
}

func asSchemaErrors(err error, out *SchemaErrors) bool {
	es, ok := err.(SchemaErrors)
	if ok {
		*out = es
	}
	return ok
}
