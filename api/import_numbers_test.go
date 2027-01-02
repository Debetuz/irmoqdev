package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Matn jadvalidagi sonlar (O42): "50,000" ellik ming ham, ellik ham bölişi mumkin. Vazifasi jadvaldagi boşqa sonlardan
// bilinsa - şunday öqiladi, bilinmasa - söraladi. Jimgina 1000 marta kam yozilmaydi.

func numbersReg(t *testing.T) *metadata.SchemaRegistry {
	fields := "  - {name: name, type: string, length: 20, optional: true}\n  - {name: sum, type: decimal, precision: 18, scale: 2, optional: true}\n" +
		"  - {name: qty, type: decimal, precision: 18, scale: 3, optional: true}\n  - {name: pcs, type: int, optional: true}\n"
	return rvLoad(t, fstest.MapFS{
		"catalogs/goods.yaml":              rvFile("kind: catalog\nname: Goods\nattributes:\n" + fields),
		"documents/bill.yaml":              rvFile("kind: document\nname: Bill\nheader:\n  - {name: note, type: string, length: 20, optional: true}\ntabular_sections:\n  rows:\n" + strings.ReplaceAll(fields, "  - ", "    - ")),
		"information_registers/price.yaml": rvFile("kind: information_register\nname: Price\nperiodic: false\ndimensions:\n  - {name: name, type: string, length: 20}\nfields:\n  - {name: sum, type: decimal, precision: 18, scale: 2}\n"),
	})
}

func TestImport_NumberFormats(t *testing.T) {
	ts := testServerSQLiteReg(t, numbersReg(t), nil, nil)
	const ask = "söraladi"
	for _, c := range []struct {
		name  string
		extra string // sörovdagi qöşimça maydonlar
		in    string // "sum;qty;pcs" qatorlari, | bilan ajratilgan
		want  string // şu tartibda; ask - ambiguous_number, "xato: <kod>" - qator xatosi
	}{
		// Buferdan nusxa va CSV: group beriladi.
		{"inglizça Excel, yaxlit summalar", `"group":" "`, "50,000;;|12,000;;", ask},
		{"inglizça interfeysda ham söraladi: 1C nusxasi bölişi mumkin", `"group":","`, "50,000;;", ask},
		{"tiyinli summa bor: nuqta - kasr", `"group":" "`, "50,000;;|12.50;;", "50000;;|12.50;;"},
		{"boşqa ustundagi belgi ham hisobga olinadi", `"group":" "`, "50,000;1.5;", "50000;1.5;"},
		{"bitta sonning özida ikkala belgi", `"group":" "`, "50,000;;|1,234.50;;", "50000;;|1234.50;;"},
		{"million: vergul takrorlangan", `"group":" "`, "50,000;;|1,234,567;;", "50000;;|1234567;;"},
		{"1C: vergul - kasr", `"group":" "`, "1 234,56;2,500;", "1234.56;2.500;"},
		{"1C: minglar böş joy bilan", `"group":","`, "50 000;2,500;", "50000;2.500;"},
		{"noldan boşlansa kasr", `"group":","`, ";0,500;|;1,250;", ";0.500;|;1.250;"},
		{"apostrof", `"group":" "`, "50'000;1.250;", "50000;1.250;"},
		{"nuqta minglar, vergul kasr", `"group":" "`, "1.234,50;;|50.000;;", "1234.50;;|50000;;"},
		{"nuqta takrorlangan", `"group":" "`, "1.234.567;;|50.000;;", "1234567;;|50000;;"},
		{"yolg'iz nuqta odatda kasr", `"group":" "`, ";1.234;", ";1.234;"},
		{"ekranda minglar nuqta bilan: söraladi", `"group":"."`, "50.000;;", ask},
		{"ekranda nuqta bölsa ham, minglar böş joy bilan: nuqta - kasr", `"group":"."`, "50 000;1.250;", "50000;1.250;"},
		{"belgilar bir-biriga zid", `"group":" "`, "12.5;;|12,5;;|50,000;;", ask},
		{"zid, lekin ikki xil öqiladigan son yöq", `"group":" "`, "12.5;;|12,5;;", "12.5;;|12.5;;"},
		{"butun son maydoni", `"group":" "`, "10.50;;5,000", "10.50;;5000"},
		{"butun son, 1C miqdori", `"group":" "`, "10,50;;5,000", "10.50;;5"},
		{"manfiy", `"group":" "`, "-50,000;;|-1.5;;", "-50000;;|-1.5;;"},
		{"matn ustuni va son emas narsa belgi emas", `"group":" "`, "abc;;|50,000;;", ask},
		{"buxgalteriya formatidagi manfiy: böş joy minglarni ajratmaydi", `"group":" "`, "-  50,000 ;;", ask},
		{"buxgalteriya formati, dalil bor", `"group":" "`, "-  50,000 ;;| 1,234.50 ;;", "-50000;;|1234.50;;"},
		{"yaroqsiz son dalil emas", `"group":" "`, "50,000;1,2,3;", ask},
		{"sana dalil emas", `"group":" "`, "50,000;01.02.2026;", ask},
		// Foydalanuvçining javobi.
		{"javob: vergul - minglar", `"group":" ","decimal":"."`, "50,000;1,234;", "50000;1234;"},
		{"javob: vergul - kasr", `"group":" ","decimal":","`, "50,000;1,234;", "50.000;1.234;"},
		{"javob boşqa sonlarni buzmaydi", `"group":" ","decimal":"."`, "12,5;0,500;", "12.5;0.500;"},
		{"javob: nuqta - minglar", `"group":".","decimal":","`, "50.000;;", "50000;;"},
		{"javob: nuqta - kasr", `"group":".","decimal":"."`, ";1.234;", ";1.234;"},
		// group berilmagan: xlsx katagi yoki API - nuqta doim kasr va vergul haqida heç narsa aytmaydi.
		{"API: nuqta - kasr", ``, "50.000;1.234;", "50.000;1.234;"},
		{"API: vergul söraladi", ``, "50,000;1.5;", ask},
		{"API: vergul kasr ekani matndan bilinadi", ``, "12,5;1,234;", "12.5;1.234;"},
		{"API: javob nuqtaga tegmaydi", `"decimal":","`, "50,000;1.234;", "50.000;1.234;"},
		{"xlsx: matn katak nuqta minglar ekanini aytsa ham sonli katak özgarmaydi", ``, "1.234,50;1.234;", "1234.50;1.234;"},
		// Eksponentali yozuv (O183): xom qiymatda aniq yoyiladi; ekran matnida u yaxlitlangan (Excel "1,23E+05" deb körsatadi) - olinmaydi.
		{"API: eksponentali son", ``, "1.2E3;1.2E-2;1E+2", "1200;0.012;100"},
		{"API: eksponentali son dalil emas", ``, "50,000;1.2E-2;", ask},
		{"API: eksponentali kasr butun maydonda", ``, ";;1.5E0", "xato: not_integer"},
		{"buferdan nusxa: yaxlitlangan son", `"group":" "`, "1.23E+05;;", "xato: not_number"},
		{"API: eksponenta emas", ``, "E5;;", "xato: not_number"},
		// Yaroqsiz körinişlar.
		{"guruh notöğri", `"group":" "`, "12,34.5;;", "xato: not_number"},
		{"guruh notöğri, takror", `"group":" "`, "1,2,3;;", "xato: not_number"},
		{"butun son maydonida kasr", `"group":" "`, ";;2.5", "xato: not_integer"},
		{"butun son maydonida plyusli son 1000 marta kamaymaydi", `"group":" "`, ";;+50,000", "xato: not_integer"},
		{"plyusli son, javob bor", `"group":" ","decimal":"."`, ";;+50,000", "xato: not_integer"},
		{"plyusli son, API", ``, ";;+50.000", "xato: not_integer"},
		{"plyusli butun son", `"group":" "`, ";;+5|;;+5.0|;;+5,00|;;+1 234.0", ";;5|;;5|;;5|;;1234"},
		{"plyusli butun son, API", ``, ";;+5.0", ";;5"},
		{"plyus yolğiz", `"group":" "`, ";;+.0|;;+-5.0", "xato: not_integer"},
		{"plyusli kasr", `"group":" "`, ";;+5.5", "xato: not_integer"},
		{"plyusli kasr maydoni", `"group":" "`, "+50,000;;", "xato: not_number"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var rows []string
			for _, line := range strings.Split(c.in, "|") {
				f := strings.Split(line, ";")
				rows = append(rows, fmt.Sprintf(`{"name":"5,5","sum":%q,"qty":%q,"pcs":%q}`, f[0], f[1], f[2]))
			}
			extra := c.extra
			if extra != "" {
				extra = "," + extra
			}
			resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Bill/import-rows", json.RawMessage(`{"section":"rows","partial":true,"rows":[`+strings.Join(rows, ",")+`]`+extra+`}`))
			got := ""
			if b["code"] == "ambiguous_number" {
				got = ask
				if info, _ := b["info"].(map[string]any); resp.StatusCode != 400 || !strings.Contains(c.in, fmt.Sprint(info["number"])) {
					t.Errorf("javob: %d %v", resp.StatusCode, b)
				}
			} else if errs, _ := b["errors"].([]any); len(errs) > 0 {
				got = "xato: " + fmt.Sprint(errs[0].(map[string]any)["code"])
			} else {
				var out []string
				list, _ := b["rows"].([]any)
				for _, r := range list {
					var f []string
					for _, n := range []string{"sum", "qty", "pcs"} {
						v, _ := r.(map[string]any)[n].(string)
						f = append(f, v)
					}
					out = append(out, strings.Join(f, ";"))
				}
				got = strings.Join(out, "|")
			}
			if got != c.want {
				t.Errorf("%s: %q, kutilgan %q (%d)", c.in, got, c.want, resp.StatusCode)
			}
		})
	}
}

// Maʼlumotnoma va registrga yozadigan import ham söraydi va heç narsa yozmaydi; javob bilan töğri son yoziladi.
func TestImport_NumbersAskedBeforeWrite(t *testing.T) {
	ts := testServerSQLiteReg(t, numbersReg(t), nil, nil)
	for path, field := range map[string]string{"catalogs/Goods": "sum", "info-registers/Price": "sum"} {
		url := ts.URL + "/api/v1/" + path
		rows := []any{map[string]string{"name": "Olma", "sum": "50,000"}}
		stored := func() string {
			_, list := doJSONArray(t, http.MethodGet, url, nil)
			if len(list) == 0 {
				return ""
			}
			return fmt.Sprint(list[0][field])
		}
		for _, dry := range []bool{true, false} {
			if resp, b := doJSON(t, http.MethodPost, url+"/import", map[string]any{"rows": rows, "dry_run": dry}); resp.StatusCode != 400 || b["code"] != "ambiguous_number" || stored() != "" {
				t.Errorf("%s dry_run=%v: %d %v, yozilgan %q", path, dry, resp.StatusCode, b, stored())
			}
		}
		if resp, b := doJSON(t, http.MethodPost, url+"/import", map[string]any{"rows": rows, "decimal": "."}); resp.StatusCode != 200 || stored() != "50000.00" {
			t.Errorf("%s javob bilan: %d %v, yozilgan %q", path, resp.StatusCode, b, stored())
		}
		if resp, b := doJSON(t, http.MethodPost, url+"/import", map[string]any{"rows": rows, "decimal": ";"}); resp.StatusCode != 400 || b["code"] != "invalid_request" {
			t.Errorf("%s notöğri decimal: %d %v", path, resp.StatusCode, b)
		}
	}
}

// Fayl turi: CSV'dagi son - ekran matni, xlsx katagidagi son - xom qiymat.
func TestImport_ParseTellsFormatted(t *testing.T) {
	ts := testServerSQLiteReg(t, numbersReg(t), nil, nil)
	var buf bytes.Buffer
	if err := xlsx.Write(&buf, "T", []string{"sum"}, [][]xlsx.Cell{{{Text: "50,000"}}}); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		data []byte
		want bool
	}{"xlsx": {buf.Bytes(), false}, "csv": {[]byte("name,sum\nOlma,\"50,000\"\n"), true}} {
		if code, b := importParse(t, ts, c.data); code != 200 || b["formatted"] != c.want {
			t.Errorf("%s: %d %v", name, code, b)
		}
	}
}
