package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// Hujjat raqami (2026-09-17): YAML tahlili, standart qiymatlar, validatsiya
// va raqam shakli.

func numberingSchema(t *testing.T, numbering string, extraHeader string) (*SchemaRegistry, error) {
	t.Helper()
	doc := "kind: document\nname: Sale\nheader:\n  - name: customer\n    type: string\n    length: 50\n" + extraHeader
	if numbering != "" {
		doc += numbering
	}
	return LoadFS(fstest.MapFS{
		"documents/sale.yaml": &fstest.MapFile{Data: []byte(doc)},
	}, ".")
}

func TestLoadFS_Numbering_Defaults(t *testing.T) {
	reg, err := numberingSchema(t, "numbering:\n  prefix: \"SAL-\"\n", "")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	d, _ := reg.Document("Sale")
	if d.Numbering == nil {
		t.Fatal("Numbering nil")
	}
	if d.Numbering.Prefix != "SAL-" || d.Numbering.Length != defaultNumberingLength || d.Numbering.Period != NumberingYear {
		t.Errorf("standart qiymatlar: %+v", d.Numbering)
	}
}

func TestLoadFS_Numbering_NotDeclared(t *testing.T) {
	// `numbering:` yo'q — hujjatda raqam ham yo'q (pay-as-you-go), va "number"
	// nomli oddiy sarlavha maydoni bemalol ishlatilaveradi.
	reg, err := numberingSchema(t, "", "  - name: number\n    type: string\n    length: 20\n")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	d, _ := reg.Document("Sale")
	if d.Numbering != nil {
		t.Errorf("Numbering nil bo'lishi kerak edi: %+v", d.Numbering)
	}
}

func TestLoadFS_Numbering_Validation(t *testing.T) {
	cases := []struct {
		name      string
		numbering string
		header    string
		want      string
	}{
		{"noma'lum davr", "numbering:\n  period: kunlik\n", "", "numbering.period"},
		{"uzunlik chegarasi", "numbering:\n  length: 25\n", "", "numbering.length"},
		{"manfiy uzunlik", "numbering:\n  length: -2\n", "", "numbering.length"},
		{"prefiksda bo'sh joy", "numbering:\n  prefix: \"SAL \"\n", "", "numbering.prefix"},
		{"uzun prefiks", "numbering:\n  prefix: \"" + strings.Repeat("X", 21) + "\"\n", "", "numbering.prefix"},
		{"number maydoni bilan to'qnashuv", "numbering:\n  prefix: \"S-\"\n", "  - name: number\n    type: string\n    length: 20\n", "nomli sarlavha maydoni"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := numberingSchema(t, c.numbering, c.header)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%q o'z ichiga olgan xato kutilgandi, olingani: %v", c.want, err)
			}
		})
	}
}

func TestNumbering_FormatAndPeriodKey(t *testing.T) {
	ts := time.Date(2026, 9, 17, 14, 30, 0, 0, time.UTC)
	cases := []struct {
		n       NumberingDef
		seq     int64
		wantKey string
		want    string
	}{
		{NumberingDef{Prefix: "SAL-", Length: 6, Period: NumberingYear}, 12, "2026", "SAL-2026-000012"},
		{NumberingDef{Prefix: "SAL-", Length: 4, Period: NumberingMonth}, 7, "2026-09", "SAL-2026-09-0007"},
		{NumberingDef{Prefix: "", Length: 3, Period: NumberingNone}, 999, "", "999"},
	}
	for _, c := range cases {
		if got := c.n.PeriodKey(ts); got != c.wantKey {
			t.Errorf("PeriodKey = %q, %q kutilgandi", got, c.wantKey)
		}
		got, err := c.n.Format(c.seq, ts)
		if err != nil {
			t.Fatalf("Format: %v", err)
		}
		if got != c.want {
			t.Errorf("Format = %q, %q kutilgandi", got, c.want)
		}
		if len(got) != c.n.MaxLen() {
			t.Errorf("MaxLen = %d, haqiqiy uzunlik %d (%q)", c.n.MaxLen(), len(got), got)
		}
	}
}

func TestNumbering_Format_Overflow(t *testing.T) {
	n := NumberingDef{Prefix: "S-", Length: 2, Period: NumberingNone}
	if _, err := n.Format(100, time.Now()); err == nil || !strings.Contains(err.Error(), "numbering.length") {
		t.Errorf("sig'maganda aniq xato kutilgandi: %v", err)
	}
	if _, err := n.Format(0, time.Now()); err == nil {
		t.Error("0 tartib raqami rad etilishi kerak edi")
	}
}

func TestParseNumberingPeriod(t *testing.T) {
	for in, want := range map[string]NumberingPeriod{
		"none": NumberingNone, "never": NumberingNone,
		"year": NumberingYear, "yearly": NumberingYear,
		"month": NumberingMonth, "monthly": NumberingMonth,
	} {
		got, ok := ParseNumberingPeriod(in)
		if !ok || got != want {
			t.Errorf("ParseNumberingPeriod(%q) = %v, %v", in, got, ok)
		}
	}
	if _, ok := ParseNumberingPeriod("hafta"); ok {
		t.Error("noma'lum davr qabul qilindi")
	}
}

func TestLoadFS_Numbering_Assign(t *testing.T) {
	reg, err := numberingSchema(t, "numbering:\n  prefix: \"S-\"\n  assign: post\n", "")
	if err != nil {
		t.Fatal(err)
	}
	if d, _ := reg.Document("Sale"); d.Numbering == nil || !d.Numbering.AssignOnPost {
		t.Errorf("assign: post -> AssignOnPost, olingani %+v", d.Numbering)
	}
	reg, err = numberingSchema(t, "numbering:\n  assign: create\n", "")
	if err != nil || mustDoc(reg).Numbering.AssignOnPost {
		t.Errorf("assign: create standart: %v", err)
	}
	if _, err = numberingSchema(t, "numbering:\n  assign: later\n", ""); err == nil || !strings.Contains(err.Error(), "numbering.assign") {
		t.Errorf("noma'lum assign rad etilishi kerak: %v", err)
	}
}

func mustDoc(reg *SchemaRegistry) *DocumentDef { d, _ := reg.Document("Sale"); return d }
