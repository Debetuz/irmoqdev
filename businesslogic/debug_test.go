package businesslogic

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

type recDebugger struct {
	lines []int
	vars  map[int][]DebugVar
	evals map[int]string
	stop  int
}

func (r *recDebugger) Hit(f DebugFrame) error {
	r.lines = append(r.lines, f.Line)
	if r.vars == nil {
		r.vars = map[int][]DebugVar{}
		r.evals = map[int]string{}
	}
	r.vars[f.Line] = f.Vars
	if f.Line == 8 {
		v, truthy, err := f.Eval(`qty * 2`)
		if err != nil || !truthy {
			r.evals[f.Line] = "XATO: " + func() string {
				if err != nil {
					return err.Error()
				}
				return "falsy"
			}()
		} else {
			r.evals[f.Line] = v.Value
		}
	}
	if r.stop != 0 && f.Line == r.stop {
		return errors.New("foydalanuvchi to'xtatdi")
	}
	return nil
}

const debugScript = `double := func(x) {
    y := x * 2
    return y
}
total := decimal("0")
for i, row in rows {
    qty := decimal(row.qty)
    total = total + double(qty)
    movements.Stock.add({movement_kind: "receipt", item: row.item_id, quantity: qty, direction: "in"})
}
if total.is_zero() { reject("bo'sh") } else { total = total.round(2) }
`

func debugCtx(d Debugger) ScriptContext {
	return ScriptContext{
		Header: map[string]interface{}{"item_id": "11111111-1111-1111-1111-111111111111"},
		Sections: map[string][]map[string]interface{}{"rows": {
			{"item_id": "22222222-2222-2222-2222-222222222222", "qty": "2.25"},
			{"item_id": "33333333-3333-3333-3333-333333333333", "qty": "1"},
		}},
		Debug: d,
	}
}

// B53: asboblangan skript natijasi oddiy ijro bilan bir xil, har bayonotda to'xtash nuqtasi chaqiriladi.
func TestDebug_InstrumentedRun(t *testing.T) {
	reg := testRegistry(t)
	plain, err := Run(reg, debugScript, debugCtx(nil))
	if err != nil {
		t.Fatal(err)
	}
	d := &recDebugger{}
	dbg, err := Run(reg, debugScript, debugCtx(d))
	if err != nil {
		t.Fatalf("otladka ijrosi: %v\n%s", err, InstrumentDebug(debugScript, []string{"header", "rows"}))
	}
	if len(dbg.Movements) != len(plain.Movements) || dbg.Movements[1].Fields["quantity"] != plain.Movements[1].Fields["quantity"] {
		t.Fatalf("natija farq qildi: %v / %v", dbg.Movements, plain.Movements)
	}
	want := "1 5 6 7 8 2 3 9 7 8 2 3 9 11 11"
	parts := make([]string, len(d.lines))
	for i, l := range d.lines {
		parts[i] = strconv.Itoa(l)
	}
	got := strings.Join(parts, " ")
	if got != want {
		t.Errorf("qatorlar: %s, kutilgan %s", got, want)
	}
	names := func(vs []DebugVar) string {
		s := make([]string, len(vs))
		for i, v := range vs {
			s[i] = v.Name
		}
		return strings.Join(s, ",")
	}
	// 8-qatorda: tashqi e'lonlar, sikl o'zgaruvchilari va ma'lumot global'lari; funksiya global'lari yo'q.
	if n := names(d.vars[8]); n != "constants,document_id,double,header,i,operative,period,prefetch,qty,row,rows,total" {
		t.Errorf("8-qator o'zgaruvchilari: %s", n)
	}
	// Funksiya ichida parametr ko'rinadi, keyin e'lon qilingan `total` esa yo'q.
	if n := names(d.vars[2]); !strings.Contains(n, "x") || strings.Contains(n, "total") {
		t.Errorf("funksiya ichi: %s", n)
	}
	if d.evals[8] != "2" {
		t.Errorf("Eval(qty * 2) = %q", d.evals[8])
	}
}

// Hit xato qaytarsa skript to'xtaydi va natija qaytmaydi.
func TestDebug_StopAborts(t *testing.T) {
	reg := testRegistry(t)
	_, err := Run(reg, debugScript, debugCtx(&recDebugger{stop: 9}))
	if err == nil || !strings.Contains(err.Error(), "foydalanuvchi to'xtatdi") {
		t.Fatalf("to'xtash xatosi kutilgan edi: %v", err)
	}
}

// Asboblash qator raqamlarini o'zgartirmaydi: xato asl qatorni ko'rsatadi.
func TestDebug_LinesPreserved(t *testing.T) {
	src := "a := 1\nb := a +\n  2\nc := undefined_name\n"
	out := InstrumentDebug(src, nil)
	if strings.Count(out, "\n") != strings.Count(src, "\n") {
		t.Fatalf("qatorlar soni o'zgardi:\n%s", out)
	}
	if InstrumentDebug("a := (", nil) != "a := (" {
		t.Fatal("tahlil qilinmagan matn o'zgarmasligi kerak")
	}
}

func TestDebug_EvalRejectsStatements(t *testing.T) {
	if _, _, err := debugEval("a := 1; b", nil); err == nil {
		t.Fatal("bir nechta bayonot rad etilishi kerak")
	}
}
