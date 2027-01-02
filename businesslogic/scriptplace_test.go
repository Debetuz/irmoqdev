package businesslogic

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

const placeDocYAML = `kind: document
name: Sale
header:
  - {name: note, type: string, length: 50}
tabular_sections:
  goods:
    - {name: qty, type: int}
`

const placeCalcYAML = `kind: chart_of_calculations
name: Kinds
types:
  - name: Salary
    script_inline: |
      SCRIPT
`

const placeCalcRegYAML = `kind: calculation_register
name: Pay
chart: Kinds
resources:
  - {name: amount, type: decimal, precision: 15, scale: 2}
`

// C-F6: ScriptPlace.Globals (LangRef.Contexts va When) bajaruvçi haqiqatan beradigan nomlar bilan bir xil. Har joyda har
// nom haqiqiy bajaruvçida sinaladi: yöq nomni Tengo kompilyatsiyada "unresolved reference" deb rad etadi.
func TestScriptPlaceMatchesRunners(t *testing.T) {
	schema := func(t *testing.T, calc string) *metadata.SchemaRegistry {
		t.Helper()
		reg, err := metadata.LoadFS(fstest.MapFS{
			"d.yaml": &fstest.MapFile{Data: []byte(placeDocYAML)},
			"k.yaml": &fstest.MapFile{Data: []byte(strings.Replace(placeCalcYAML, "SCRIPT", calc, 1))},
			"r.yaml": &fstest.MapFile{Data: []byte(placeCalcRegYAML)},
		}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return reg
	}
	reg := schema(t, "x := 1")
	doc, _ := reg.Document("Sale")
	rows := map[string][]map[string]interface{}{"goods": {{"qty": int64(1)}}}
	hook := HookContext{Name: "Document.Sale", Fields: doc.HeaderFields, Object: map[string]interface{}{}, SectionDefs: doc.TabularSections, Sections: rows}
	goods := []string{"goods"}
	processor := func(src string, p metadata.ProcessorDef, bot *BotMessage) error {
		p.Name, p.TengoScript = "P", src
		_, err := RunProcessor(reg, ProcessorContext{Processor: &p, Bot: bot})
		return err
	}

	for _, c := range []struct {
		place ScriptPlace
		run   func(src string) error
	}{
		{ScriptPlace{Context: CtxPosting, Sections: goods}, func(src string) error {
			_, err := Run(reg, src, ScriptContext{Sections: rows})
			return err
		}},
		{ScriptPlace{Context: CtxPosting, When: []string{WhenExtension}, Sections: goods}, func(src string) error {
			_, err := Run(reg, src, ScriptContext{Sections: rows, Prior: &RunResult{}})
			return err
		}},
		{ScriptPlace{Context: CtxFill, Sections: goods}, func(src string) error {
			_, err := RunFill(reg, src, FillContext{Target: doc, Sections: rows})
			return err
		}},
		{ScriptPlace{Context: CtxOnChange}, func(src string) error {
			_, err := RunOnChange(reg, src, OnChangeContext{Target: doc, Sections: rows})
			return err
		}},
		{ScriptPlace{Context: CtxProcessor}, func(src string) error { return processor(src, metadata.ProcessorDef{}, nil) }},
		{ScriptPlace{Context: CtxProcessor, When: []string{WhenBot}}, func(src string) error {
			return processor(src, metadata.ProcessorDef{}, &BotMessage{Fields: map[string]interface{}{}})
		}},
		{ScriptPlace{Context: CtxProcessor, When: []string{WhenPhone}}, func(src string) error {
			_, err := RunProcessor(reg, ProcessorContext{Processor: &metadata.ProcessorDef{Name: "P", TengoScript: src}, Call: &PhoneCall{Event: "tool"}})
			return err
		}},
		{ScriptPlace{Context: CtxProcessor, When: []string{WhenResult}}, func(src string) error {
			return processor(src, metadata.ProcessorDef{Result: doc.HeaderFields}, nil)
		}},
		{ScriptPlace{Context: CtxHTTP}, func(src string) error {
			_, err := RunHTTPService(reg, HTTPServiceContext{Service: &metadata.HTTPServiceDef{Name: "H"}, Handler: &metadata.HTTPHandlerDef{TengoScript: src}})
			return err
		}},
		{ScriptPlace{Context: CtxMapping}, func(src string) error {
			_, err := TranslateEntry(mappingSchema(t, src), TranslateInput{Debit: "a1", Credit: "a2"})
			return err
		}},
		{ScriptPlace{Context: CtxFormula}, func(src string) error {
			r := schema(t, src)
			cr, _ := r.CalculationRegister("Pay")
			_, err := EvaluateCalculationWith(r, cr, "Salary", nil)
			return err
		}},
		{ScriptPlace{Context: CtxWrite, Sections: goods}, func(src string) error { _, err := RunBeforeWrite(reg, src, hook); return err }},
		{ScriptPlace{Context: CtxQuestion, Sections: goods}, func(src string) error { _, err := RunPostQuestion(reg, src, hook); return err }},
		{ScriptPlace{Context: CtxDelete, Sections: goods}, func(src string) error { _, err := RunBefore(reg, src, hook); return err }},
		{ScriptPlace{Context: CtxUnpost, Sections: goods}, func(src string) error { _, err := RunBefore(reg, src, hook); return err }},
		{ScriptPlace{Context: CtxOpen}, func(src string) error {
			_, err := RunOnChange(reg, src, OnChangeContext{Target: doc, Sections: rows, Open: true})
			return err
		}},
		{ScriptPlace{Context: CtxPrint, Sections: goods}, func(src string) error {
			_, err := RunPrint(reg, PrintContext{Layout: &metadata.LayoutDef{Script: src}, Sections: rows})
			return err
		}},
		{ScriptPlace{Context: CtxExternal, When: []string{WhenPrepare}, Sections: goods}, func(src string) error {
			_, _, err := RunExternalPrepare(reg, src, hook, nil)
			return err
		}},
		{ScriptPlace{Context: CtxExternal, When: []string{WhenFinish}, Sections: goods}, func(src string) error {
			_, err := RunExternalFinish(reg, src, hook, ExternalResponse{}, nil)
			return err
		}},
		{ScriptPlace{Context: CtxMigration}, func(src string) error {
			return RunMigration(context.Background(), reg, src, MigrationCallbacks{})
		}},
	} {
		t.Run(strings.Join(append([]string{c.place.Context}, c.place.When...), "+"), func(t *testing.T) {
			if err := c.run("irmoq_probe := yoq_nom_1"); err == nil || !strings.Contains(err.Error(), "unresolved reference 'yoq_nom_1'") {
				t.Fatalf("sinov eskirgan, nomaʼlum nom rad etilmadi: %v", err)
			}
			listed := c.place.Globals()
			for _, name := range append(LangGlobals(), "goods") {
				err := c.run("irmoq_probe := " + name)
				real := err == nil || !strings.Contains(err.Error(), "unresolved reference '"+name+"'")
				if want := slices.Contains(listed, name); real != want {
					t.Errorf("%s: bajaruvçida bor=%v, LangRef.Contexts böyiça=%v (businesslogic/langref.go)", name, real, want)
				}
			}
			// Tekşiruvning özi: röyxatdagi nomlar muammosiz, çetdagisi xato.
			if ps := CheckScriptAt(nil, "irmoq_probe := decimal", c.place, goods); len(ps) != 0 {
				t.Errorf("decimal hamma joyda bor: %+v", ps)
			}
		})
	}
	if t.Failed() {
		return
	}
	// Har kontekst sinalgan: yangisi qöşilsa şu jadvalga ham yoziladi.
	if len(everyCtx) != 15 {
		t.Errorf("kontekstlar soni özgardi (%d): bajaruvçilar jadvalini töldiring", len(everyCtx))
	}
}

// Skriptda bir neçta muammo bölsa hammasi körsatiladi; heç qayerda yöq nom - ogohlantiriş.
func TestCheckScriptAt_AllProblems(t *testing.T) {
	src := "period := 1\nx := catalogs\ny := yoq\nfor r in rows { z := r }\nmessage := 2\n"
	ps := CheckScriptAt(nil, src, ScriptPlace{Context: CtxPosting}, []string{"rows"})
	if len(ps) != 4 {
		t.Fatalf("4 ta muammo kutilgan: %+v", ps)
	}
	if ps[0].Line != 1 || ps[0].Warning || ps[1].Line != 2 || ps[1].Warning || !slices.Equal(ps[1].Contexts, []string{CtxProcessor, CtxHTTP}) ||
		ps[2].Line != 3 || !ps[2].Warning || ps[2].Name != "yoq" || ps[3].Line != 4 || ps[3].Warning {
		t.Fatalf("%+v", ps)
	}
}

// Maʼlumotnoma matni: migratsiyada yöq narsa körsatilmaydi, işlov natijasi haqiqiy çaqiruv şaklida.
func TestLangRefText_Migration(t *testing.T) {
	text, err := LangRefText(CtxMigration)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"import(\"irmoq\")", "import(\"json\")", "query.run", "movements.", "catalogs.", "telegram."} {
		if strings.Contains(text, bad) {
			t.Errorf("migratsiyada %s yöq", bad)
		}
	}
	for _, want := range []string{"migrate.fill_null", "decimal(", ".round("} {
		if !strings.Contains(text, want) {
			t.Errorf("%s bölişi kerak", want)
		}
	}
	if text, _ = LangRefText(CtxProcessor); !strings.Contains(text, "result.add(ключ, {поле: значение}") || !strings.Contains(text, "catalogs.") {
		t.Error("işlov maʼlumotnomasi")
	}
}

// "Faqat bularda bor" röyxatida şart ham aytiladi: usiz maslahat ikkinçi xatoga olib borardi.
func TestCheckScriptAt_WhenInHint(t *testing.T) {
	ps := CheckScriptAt(nil, "x := doc_movements", ScriptPlace{Context: CtxFill}, nil)
	if len(ps) != 1 || !slices.Equal(ps[0].Contexts, []string{"posting (document_extension)"}) {
		t.Fatalf("%+v", ps)
	}
	ps = CheckScriptAt(nil, "x := result", ScriptPlace{Context: CtxPosting}, nil)
	if len(ps) != 1 || !slices.Equal(ps[0].Contexts, []string{"post_external", "formula", "processor (result:)"}) {
		t.Fatalf("%+v", ps)
	}
}
