package businesslogic

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/d5/tengo/v2"

	"github.com/Debetuz/irmoqdev/metadata"
)

// testRegistry — businesslogic testlari uchun minimal, lekin Dimensions/
// Resources/Attributes'ning barcha muhim holatlarini (ref, decimal, enum)
// qamrab oladigan sxema. metadata paketining o'z test konventsiyasiga mos
// (qarang: metadata/loader_test.go, minimalFS()) — fstest.MapFS + LoadFS.
func testRegistry(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	fsys := fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 100\n",
		)},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte(
			"kind: register\n" +
				"name: Stock\n" +
				"type: balance\n" +
				"dimensions:\n" +
				"  - name: item\n" +
				"    type: ref\n" +
				"    ref: Catalog.Items\n" +
				"lock_order: [item]\n" +
				"resources:\n" +
				"  - name: quantity\n" +
				"    type: decimal\n" +
				"    precision: 18\n" +
				"    scale: 3\n" +
				"attributes:\n" +
				"  - name: direction\n" +
				"    type: enum\n" +
				"    values: [in, out]\n",
		)},
	}
	reg, err := metadata.LoadFS(fsys, ".")
	if err != nil {
		t.Fatalf("test sxemasi yuklanmadi: %v", err)
	}
	return reg
}

// ---------------------------------------------------------------------------
// decimal — tabiiy operatorlar
// ---------------------------------------------------------------------------

func TestDecimal_NaturalOperators(t *testing.T) {
	s := tengo.NewScript([]byte(`
sum := decimal("10.50") + decimal("5.25")
diff := sum - decimal("0.75")
prod := diff * 2
quot := prod / decimal("3")
negd := quot.neg()
rounded := decimal("1.2399").round(2)
withInt := decimal(5) + decimal("1.5")
isLess := decimal("1.00") < decimal("2.00")
isZero := decimal("0").is_zero()
cmpResult := decimal("1.00").cmp(decimal("2.00"))
eq := decimal("1.10") == decimal("1.1")
`))
	if err := s.Add("decimal", NewDecimalConstructor()); err != nil {
		t.Fatalf("decimal konstruktorini qo'shib bo'lmadi: %v", err)
	}
	compiled, err := s.Run()
	if err != nil {
		t.Fatalf("skript ijrosida xato: %v", err)
	}

	check := func(name, want string) {
		t.Helper()
		got := compiled.Get(name).String()
		if got != want {
			t.Errorf("%s = %q, kutilgan %q", name, got, want)
		}
	}
	check("sum", "15.75")
	check("diff", "15")
	check("prod", "30")
	check("quot", "10")
	check("negd", "-10")
	check("rounded", "1.24")
	check("withInt", "6.5")

	if !compiled.Get("isLess").Bool() {
		t.Error("isLess = false, kutilgan true (1.00 < 2.00)")
	}
	if !compiled.Get("isZero").Bool() {
		t.Error("isZero = false, kutilgan true")
	}
	if got := compiled.Get("cmpResult").Int(); got != -1 {
		t.Errorf("cmpResult = %d, kutilgan -1", got)
	}
	if !compiled.Get("eq").Bool() {
		t.Error("eq = false, kutilgan true (1.10 == 1.1 decimal ma'noda)")
	}
}

func TestDecimal_LeftOperandRule(t *testing.T) {
	// Tengo VM cheklovi (qarang: decimal.go, Decimal.BinaryOp izohi):
	// operator DOIM chap operandning BinaryOp metodi orqali hal qilinadi.
	// "decimal chapda" ishlaydi:
	if _, err := runDecimalScript(`x := decimal("5") * 2`); err != nil {
		t.Errorf("decimal(\"5\") * 2 xato bermasligi kerak edi: %v", err)
	}
	// "decimal o'ngda, oddiy Int chapda" ISHLAMAYDI — bu ATAYLAB
	// hujjatlashtirilgan VM cheklovi, bug emas.
	if _, err := runDecimalScript(`x := 2 * decimal("5")`); err == nil {
		t.Error("2 * decimal(\"5\") uchun xato kutilgan edi (Tengo VM cheklovi), lekin xato yo'q")
	}
}

func runDecimalScript(script string) (*tengo.Compiled, error) {
	s := tengo.NewScript([]byte(script))
	if err := s.Add("decimal", NewDecimalConstructor()); err != nil {
		return nil, err
	}
	return s.Run()
}

func TestDecimal_DivisionByZero(t *testing.T) {
	_, err := runDecimalScript(`x := decimal("10") / decimal("0")`)
	if err == nil {
		t.Fatal("nolga bo'lishda xato kutilgan edi, lekin xato yo'q")
	}
	if !strings.Contains(err.Error(), "nolga bo'lish") {
		t.Errorf("xato matni kutilganidek emas: %v", err)
	}
}

func TestDecimal_FloatRejected(t *testing.T) {
	_, err := runDecimalScript(`x := decimal(1.5)`)
	if err == nil {
		t.Fatal("float argument uchun xato kutilgan edi, lekin xato yo'q")
	}
	if !strings.Contains(err.Error(), "float") {
		t.Errorf("xato matni kutilganidek emas: %v", err)
	}
}

func TestDecimal_MalformedString(t *testing.T) {
	if _, err := runDecimalScript(`x := decimal("abc")`); err == nil {
		t.Fatal("noto'g'ri decimal matn uchun xato kutilgan edi")
	}
}

func TestDecimal_UnknownMethod(t *testing.T) {
	if _, err := runDecimalScript(`x := decimal("5").frobnicate()`); err == nil {
		t.Fatal("noma'lum metod uchun xato kutilgan edi")
	}
}

// ---------------------------------------------------------------------------
// movements.<Register>.add() / Run()
// ---------------------------------------------------------------------------

func TestRun_MovementsAdd_Valid(t *testing.T) {
	reg := testRegistry(t)
	script := `
movements.Stock.add({movement_kind: "receipt", item: header.item_id, quantity: "5.5", direction: "in"})
for row in rows {
    qty := decimal(row.qty) * 2
    movements.Stock.add({movement_kind: "receipt", item: row.item_id, quantity: qty, direction: "out"})
}
`
	res, err := Run(reg, script, ScriptContext{
		Header: map[string]interface{}{"item_id": "11111111-1111-1111-1111-111111111111"},
		Sections: map[string][]map[string]interface{}{
			"rows": {
				{"item_id": "22222222-2222-2222-2222-222222222222", "qty": "2.25"},
			},
		},
	})
	if err != nil {
		t.Fatalf("Run xato qaytardi: %v", err)
	}
	if len(res.Movements) != 2 {
		t.Fatalf("2 ta Movement kutilgan edi, %d ta keldi", len(res.Movements))
	}
	if res.Movements[0].Fields["quantity"] != "5.5" {
		t.Errorf("birinchi movement quantity = %v, kutilgan \"5.5\"", res.Movements[0].Fields["quantity"])
	}
	// decimal(row.qty) * 2 => "2.25" * 2 = "4.5" (shopspring/decimal Mul
	// natijaviy eksponentni soddalashtiradi).
	if res.Movements[1].Fields["quantity"] != "4.5" {
		t.Errorf("ikkinchi movement quantity = %v, kutilgan \"4.5\"", res.Movements[1].Fields["quantity"])
	}
	if res.Movements[1].Fields["item"] != "22222222-2222-2222-2222-222222222222" {
		t.Errorf("ikkinchi movement item = %v", res.Movements[1].Fields["item"])
	}
}

func TestRun_MovementsAdd_MissingDimension(t *testing.T) {
	reg := testRegistry(t)
	_, err := Run(reg, `movements.Stock.add({movement_kind: "receipt", quantity: "1"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "o'lchov") {
		t.Fatalf("o'lchov yo'qligi haqida xato kutilgan edi, olindi: %v", err)
	}
}

func TestRun_MovementsAdd_MissingResource(t *testing.T) {
	reg := testRegistry(t)
	_, err := Run(reg, `movements.Stock.add({movement_kind: "receipt", item: "11111111-1111-1111-1111-111111111111"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "resurs") {
		t.Fatalf("resurs yo'qligi haqida xato kutilgan edi, olindi: %v", err)
	}
}

func TestRun_MovementsAdd_UnknownField(t *testing.T) {
	reg := testRegistry(t)
	_, err := Run(reg, `movements.Stock.add({movement_kind: "receipt", item: "x", quantity: "1", nosuch: "y"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "nosuch") {
		t.Fatalf("noma'lum maydon haqida xato kutilgan edi, olindi: %v", err)
	}
}

func TestRun_MovementsAdd_EngineImplicitFieldRejected(t *testing.T) {
	reg := testRegistry(t)
	_, err := Run(reg, `movements.Stock.add({movement_kind: "receipt", item: "x", quantity: "1", recorder_id: "y"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "recorder_id") {
		t.Fatalf("recorder_id rad etilishi kutilgan edi, olindi: %v", err)
	}
}

func TestRun_MovementsAdd_UnknownRegister(t *testing.T) {
	reg := testRegistry(t)
	_, err := Run(reg, `movements.NoSuchRegister.add({movement_kind: "receipt", a: "1"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "noma'lum registr") {
		t.Fatalf("noma'lum registr haqida xato kutilgan edi, olindi: %v", err)
	}
}

func TestRun_MovementsAdd_UnknownMethodOnHandle(t *testing.T) {
	reg := testRegistry(t)
	_, err := Run(reg, `movements.Stock.remove({item: "x"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "noma'lum metod") {
		t.Fatalf("noma'lum metod haqida xato kutilgan edi, olindi: %v", err)
	}
}

func TestRun_MovementsAdd_FloatResourceRejected(t *testing.T) {
	reg := testRegistry(t)
	_, err := Run(reg, `movements.Stock.add({movement_kind: "receipt", item: "x", quantity: 1.5})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "quantity") {
		t.Fatalf("float resurs qiymati rad etilishi kutilgan edi, olindi: %v", err)
	}
}

func TestRun_MovementsAdd_EnumValidation(t *testing.T) {
	reg := testRegistry(t)
	if _, err := Run(reg, `movements.Stock.add({movement_kind: "receipt", item: "x", quantity: "1", direction: "sideways"})`, ScriptContext{}); err == nil {
		t.Fatal("noto'g'ri enum qiymati uchun xato kutilgan edi")
	}
	if _, err := Run(reg, `movements.Stock.add({movement_kind: "receipt", item: "x", quantity: "1", direction: "in"})`, ScriptContext{}); err != nil {
		t.Fatalf("to'g'ri enum qiymati bilan xato bo'lmasligi kerak edi: %v", err)
	}
}

func TestRun_HeaderAndSectionsGlobals(t *testing.T) {
	reg := testRegistry(t)
	script := `
customer := header.customer
firstItem := rows[0].item
total := decimal(rows[0].qty) + decimal(rows[1].qty)
`
	compiled, err := runAndCompile(t, reg, script, ScriptContext{
		Header: map[string]interface{}{"customer": "ACME"},
		Sections: map[string][]map[string]interface{}{
			"rows": {
				{"item": "widget", "qty": "3"},
				{"item": "gadget", "qty": "4"},
			},
		},
	})
	if err != nil {
		t.Fatalf("Run xato qaytardi: %v", err)
	}
	if got := compiled["customer"]; got != "ACME" {
		t.Errorf("customer = %v", got)
	}
	if got := compiled["firstItem"]; got != "widget" {
		t.Errorf("firstItem = %v", got)
	}
	if got := compiled["total"]; got != "7" {
		t.Errorf("total = %v", got)
	}
}

func TestRun_NilRegistryRejected(t *testing.T) {
	if _, err := Run(nil, `x := 1`, ScriptContext{}); err == nil {
		t.Fatal("nil registry uchun xato kutilgan edi")
	}
}

func TestRun_PartialResultDiscardedOnError(t *testing.T) {
	reg := testRegistry(t)
	// Birinchi chaqiruv muvaffaqiyatli bo'ladi (Movement to'planadi), lekin
	// keyingi qatorda skript xato bilan to'xtaydi — RunResult UMUMAN
	// qaytmasligi kerak (qisman natija oqib o'tmasligi).
	script := `
movements.Stock.add({movement_kind: "receipt", item: "x", quantity: "1"})
movements.Stock.add({movement_kind: "receipt", item: "y"})
`
	res, err := Run(reg, script, ScriptContext{})
	if err == nil {
		t.Fatal("ikkinchi chaqiruv resurssiz bo'lgani uchun xato kutilgan edi")
	}
	if res != nil {
		t.Fatalf("xato holatida RunResult nil bo'lishi kerak edi, olindi: %+v", res)
	}
}

// ---------------------------------------------------------------------------
// reject() — skriptning o'zi business xatoni bildirishi (2026-09-05,
// PostDocument orkestratsiyasi bilan bir vaqtda qo'shilgan)
// ---------------------------------------------------------------------------

func TestReject_HaltsScriptAndPropagatesError(t *testing.T) {
	reg := testRegistry(t)
	_, err := Run(reg, `reject("qoldiq yetarli emas")`, ScriptContext{})
	if err == nil {
		t.Fatal("reject() chaqirilganda Run() xato qaytarishi kerak edi")
	}
	if !strings.Contains(err.Error(), "qoldiq yetarli emas") {
		t.Fatalf("xato reject() xabarini o'z ichiga olishi kerak edi, olindi: %v", err)
	}
}

// TestPlainErrorBuiltin_DoesNotHaltScript — REGRESSIYA QARShI TEST: Tengo'ning
// O'Z `error(msg)` builtin'i shunchaki Error QIYMATI yaratadi, ijroni
// TO'XTATMAYDI (bu ATAYLAB SINAB ko'rilgan haqiqiy VM xulqi, qarang:
// adapter.go, newRejectFunction'ning doc-izohi). Bu test shu farqni
// qattiq mustahkamlaydi — agar kimdir kelajakda "business xatoni error()
// bilan ham bildirsa bo'ladi" deb noto'g'ri taxmin qilsa, shu test darhol
// buzilishi kerak.
func TestPlainErrorBuiltin_DoesNotHaltScript(t *testing.T) {
	reg := testRegistry(t)
	script := `
error("bu FAQAT qiymat, hech narsani to'xtatmaydi")
movements.Stock.add({movement_kind: "receipt", item: "x", quantity: "1"})
`
	res, err := Run(reg, script, ScriptContext{})
	if err != nil {
		t.Fatalf("kutilmagan xato (error() ijroni to'xtatmasligi kerak edi): %v", err)
	}
	if len(res.Movements) != 1 {
		t.Fatalf("Movements soni = %d, kutilgan 1 (error() dan keyingi qator bajarilishi kerak edi)", len(res.Movements))
	}
}

func TestReject_WrongArgCount(t *testing.T) {
	reg := testRegistry(t)
	for _, script := range []string{`reject()`, `reject("a", "b")`} {
		if _, err := Run(reg, script, ScriptContext{}); err == nil {
			t.Fatalf("noto'g'ri argument soni uchun xato kutilgan edi: %q", script)
		}
	}
}

func TestReject_NonStringArg(t *testing.T) {
	reg := testRegistry(t)
	if _, err := Run(reg, `reject(123)`, ScriptContext{}); err == nil {
		t.Fatal("matn bo'lmagan argument uchun xato kutilgan edi")
	}
}

func TestReject_AfterMovementsAdd_DiscardsPartialResult(t *testing.T) {
	reg := testRegistry(t)
	script := `
movements.Stock.add({movement_kind: "receipt", item: "x", quantity: "1"})
reject("baribir rad etildi")
`
	res, err := Run(reg, script, ScriptContext{})
	if err == nil {
		t.Fatal("reject() chaqirilgani uchun xato kutilgan edi")
	}
	if res != nil {
		t.Fatalf("xato holatida RunResult nil bo'lishi kerak edi (qisman natija oqib o'tmasligi), olindi: %+v", res)
	}
}

// ---------------------------------------------------------------------------
// Engine interfeysi (Decoupled Engine)
// ---------------------------------------------------------------------------

func TestTengoEngine_SatisfiesEngineInterface(t *testing.T) {
	var _ Engine = NewTengoEngine()
}

// runAndCompile — TestRun_HeaderAndSectionsGlobals uchun yordamchi: Run()
// businesslogic.RunResult'ni qaytaradi, lekin skriptdagi oddiy o'zgaruvchi
// qiymatlarini emas — shuning uchun shu bitta testda to'g'ridan-to'g'ri
// tengo.Script ishlatiladi (TengoEngine.Run() bilan bir xil global qo'shish
// tartibida), natijani map[string]interface{} sifatida qaytaradi.
func runAndCompile(t *testing.T, reg *metadata.SchemaRegistry, script string, ctx ScriptContext) (map[string]interface{}, error) {
	t.Helper()
	s := tengo.NewScript([]byte(script))
	header := ctx.Header
	if header == nil {
		header = map[string]interface{}{}
	}
	if err := s.Add("header", header); err != nil {
		return nil, err
	}
	for name, rows := range ctx.Sections {
		rowsIface := make([]interface{}, len(rows))
		for i, row := range rows {
			rowsIface[i] = row
		}
		if err := s.Add(name, rowsIface); err != nil {
			return nil, err
		}
	}
	if err := s.Add("prefetch", map[string]interface{}{}); err != nil {
		return nil, err
	}
	if err := s.Add("decimal", NewDecimalConstructor()); err != nil {
		return nil, err
	}
	var movements []Movement
	if err := s.Add("movements", newMovementsGlobal(reg, &movements)); err != nil {
		return nil, err
	}
	compiled, err := s.Run()
	if err != nil {
		return nil, err
	}
	out := map[string]interface{}{
		"customer":  compiled.Get("customer").Value(),
		"firstItem": compiled.Get("firstItem").Value(),
		// total — *Decimal obyekti (decimal(...) + decimal(...) natijasi);
		// .Value() (ToInterface) buni tanimay object'ning o'zini qaytarardi,
		// shuning uchun ATAYLAB .String() (ToString, umumiy .String()
		// metodiga tayanadi) ishlatiladi.
		"total": compiled.Get("total").String(),
	}
	return out, nil
}

// movement_kind (2026-09-19): yo'nalish MAJBURIY va faqat receipt/expense.
func TestRun_MovementsAdd_MovementKind(t *testing.T) {
	reg := testRegistry(t)
	const dims = `item: "11111111-1111-1111-1111-111111111111", quantity: "2"`
	res, err := Run(reg, `movements.Stock.add({movement_kind: "expense", `+dims+`})`, ScriptContext{})
	if err != nil || len(res.Movements) != 1 || res.Movements[0].Fields["movement_kind"] != "expense" {
		t.Fatalf("expense: res=%+v err=%v", res, err)
	}
	for name, script := range map[string]string{
		"berilmagan":        `movements.Stock.add({` + dims + `})`,
		"noto'g'ri qiymat":  `movements.Stock.add({movement_kind: "in", ` + dims + `})`,
		"katta-kichik harf": `movements.Stock.add({movement_kind: "Receipt", ` + dims + `})`,
		"bo'sh joy":         `movements.Stock.add({movement_kind: "receipt ", ` + dims + `})`,
		"butun son":         `movements.Stock.add({movement_kind: 1, ` + dims + `})`,
		"rus so'zi (eski)":  `movements.Stock.add({movement_kind: "Приход", ` + dims + `})`,
	} {
		if _, err := Run(reg, script, ScriptContext{}); err == nil || !strings.Contains(err.Error(), "movement_kind") {
			t.Errorf("%s: movement_kind haqida xato kutilgan edi, olindi: %v", name, err)
		}
	}
}
