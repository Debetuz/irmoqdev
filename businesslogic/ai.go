package businesslogic

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/d5/tengo/v2"
	"github.com/shopspring/decimal"
)

// Skriptda SI (2026-12-08, IRMOQ 0.29): `ai.ask(...)` va `ai.extract(...)` - faqat ishlov skriptlarida.
//
//	answer := ai.ask("Mijoz xabarini turkumla", {text: message.text, choices: ["payment", "support", "sales"]})
//	rows := ai.extract(params.file, {instruction: "Serverlar narxlari", many: true,
//	    fields: {provider: "string", cores: "int", ram_gb: "int", price: "decimal", currency: "string"}})
//
// businesslogic tarmoqni va SI sozlamasini bilmaydi: so'rovni chaqiruvchi (api) AIRunner orqali bajaradi.
// ai.extract javobi SCHEMA bo'yicha tekshiriladi: faqat e'lon qilingan kalitlar, turlar mos (decimal - aniq,
// float orqali emas), aniqlanmagan qiymat - undefined. Natija odatda `result.add` ga beriladi - foydalanuvchi
// ko'rib, belgilab, "Выполнить" bilan yozadi (SI javobi tekshirilmasdan bazaga tushmasin).

// AIFile — SI'ga beriladigan fayl (rasm, PDF, ovoz).
type AIFile struct {
	Name string
	MIME string
	Data []byte
}

// AIRequest — bitta SI so'rovi.
type AIRequest struct {
	Instruction string
	Text        string
	Files       []AIFile
	Choices     []string
}

// AIRunner — sozlangan SI bilan so'rov (api amalga oshiradi).
type AIRunner interface {
	Ask(req AIRequest) (string, error)
	// Extract — fields: nom -> tur (string | int | decimal | bool | date | timestamp). many - ro'yxat qaytaradi.
	// Qaytgan qiymatlar: string, int64, decimal.Decimal, bool, nil.
	Extract(req AIRequest, fields map[string]string, many bool) ([]map[string]any, error)
}

// AIFieldTypes — ai.extract maydon turlari.
var AIFieldTypes = map[string]bool{"string": true, "int": true, "decimal": true, "bool": true, "date": true, "timestamp": true}

const aiMaxCalls = 20 // bitta skript ijrosida eng ko'p SI so'rovi (narx nazorati)

func newAIGlobal(r AIRunner) *tengo.ImmutableMap {
	calls := 0
	guard := func(name string) error {
		if r == nil {
			return fmt.Errorf("ai.%s: SI yordamchi sozlanmagan yoki o'chiq (\"Система -> ИИ-помощник\")", name)
		}
		calls++
		if calls > aiMaxCalls {
			return fmt.Errorf("ai.%s: bitta ishlovda %d tadan ortiq SI so'rovi", name, aiMaxCalls)
		}
		return nil
	}
	return &tengo.ImmutableMap{Value: map[string]tengo.Object{
		"ask": &tengo.UserFunction{Name: "ask", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) < 1 || len(args) > 2 {
				return nil, fmt.Errorf("ai.ask(prompt[, {text, file, choices}]) 1-2 argument talab qiladi")
			}
			prompt, ok := tengo.ToString(args[0])
			if !ok || strings.TrimSpace(prompt) == "" {
				return nil, fmt.Errorf("ai.ask: prompt bo'sh bo'lmagan matn bo'lishi kerak")
			}
			req := AIRequest{Instruction: prompt}
			if len(args) == 2 {
				if err := aiOptions(args[1], &req, "text", "file", "files", "choices"); err != nil {
					return nil, fmt.Errorf("ai.ask: %w", err)
				}
			}
			if err := guard("ask"); err != nil {
				return nil, err
			}
			out, err := r.Ask(req)
			if err != nil {
				return nil, fmt.Errorf("ai.ask: %w", err)
			}
			if len(req.Choices) > 0 {
				found := false
				for _, c := range req.Choices {
					if strings.EqualFold(strings.TrimSpace(out), c) {
						out, found = c, true
						break
					}
				}
				if !found {
					return nil, fmt.Errorf("ai.ask: javob %q berilgan variantlardan emas", out)
				}
			}
			return &tengo.String{Value: out}, nil
		}},
		"extract": &tengo.UserFunction{Name: "extract", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 2 {
				return nil, fmt.Errorf("ai.extract(input, {fields, many, instruction}) 2 argument talab qiladi")
			}
			var req AIRequest
			switch v := args[0].(type) {
			case *tengo.String:
				req.Text = v.Value
			default:
				f, err := aiFile(args[0])
				if err != nil {
					return nil, fmt.Errorf("ai.extract: input matn yoki fayl bo'lishi kerak: %w", err)
				}
				req.Files = []AIFile{f}
			}
			opts, ok := args[1].(*tengo.Map)
			var im map[string]tengo.Object
			if ok {
				im = opts.Value
			} else if m, ok2 := args[1].(*tengo.ImmutableMap); ok2 {
				im = m.Value
			} else {
				return nil, fmt.Errorf("ai.extract: 2-argument xarita bo'lishi kerak")
			}
			fields := map[string]string{}
			if fo, ok := im["fields"]; ok {
				raw := tengo.ToInterface(fo)
				fm, ok := raw.(map[string]interface{})
				if !ok || len(fm) == 0 {
					return nil, fmt.Errorf("ai.extract: fields - {nom: tur} xaritasi bo'lishi kerak")
				}
				for k, v := range fm {
					tn, _ := v.(string)
					if !AIFieldTypes[tn] {
						return nil, fmt.Errorf("ai.extract: %q maydon turi %v noto'g'ri (string, int, decimal, bool, date, timestamp)", k, v)
					}
					fields[k] = tn
				}
			} else {
				return nil, fmt.Errorf("ai.extract: fields majburiy")
			}
			many := false
			if v, ok := im["many"]; ok {
				many = !v.IsFalsy()
			}
			if v, ok := im["instruction"]; ok && v != nil {
				req.Instruction, _ = tengo.ToString(v)
			}
			if err := guard("extract"); err != nil {
				return nil, err
			}
			rows, err := r.Extract(req, fields, many)
			if err != nil {
				return nil, fmt.Errorf("ai.extract: %w", err)
			}
			arr := make([]tengo.Object, 0, len(rows))
			for _, row := range rows {
				m := make(map[string]tengo.Object, len(row))
				for k, v := range row {
					m[k] = aiValueToTengo(v)
				}
				arr = append(arr, &tengo.Map{Value: m})
			}
			if many {
				return &tengo.Array{Value: arr}, nil
			}
			if len(arr) == 0 {
				return tengo.UndefinedValue, nil
			}
			return arr[0], nil
		}},
	}}
}

func aiValueToTengo(v any) tengo.Object {
	switch x := v.(type) {
	case nil:
		return tengo.UndefinedValue
	case decimal.Decimal:
		return &Decimal{Value: x}
	case string:
		return &tengo.String{Value: x}
	case int64:
		return &tengo.Int{Value: x}
	case bool:
		if x {
			return tengo.TrueValue
		}
		return tengo.FalseValue
	}
	o, err := tengo.FromInterface(v)
	if err != nil {
		return tengo.UndefinedValue
	}
	return o
}

// aiOptions — ai.ask ikkinchi argumenti.
func aiOptions(o tengo.Object, req *AIRequest, allowed ...string) error {
	var m map[string]tengo.Object
	switch x := o.(type) {
	case *tengo.Map:
		m = x.Value
	case *tengo.ImmutableMap:
		m = x.Value
	default:
		return fmt.Errorf("2-argument xarita bo'lishi kerak")
	}
	ok := map[string]bool{}
	for _, a := range allowed {
		ok[a] = true
	}
	for k, v := range m {
		if !ok[k] {
			return fmt.Errorf("noma'lum kalit %q", k)
		}
		switch k {
		case "text":
			req.Text, _ = tengo.ToString(v)
		case "file":
			f, err := aiFile(v)
			if err != nil {
				return err
			}
			req.Files = append(req.Files, f)
		case "files":
			arr, isArr := v.(*tengo.Array)
			if !isArr {
				return fmt.Errorf("files - fayllar ro'yxati")
			}
			for _, x := range arr.Value {
				f, err := aiFile(x)
				if err != nil {
					return err
				}
				req.Files = append(req.Files, f)
			}
		case "choices":
			arr, isArr := v.(*tengo.Array)
			if !isArr || len(arr.Value) == 0 {
				return fmt.Errorf("choices - bo'sh bo'lmagan matnlar ro'yxati")
			}
			for _, x := range arr.Value {
				sv, ok := tengo.ToString(x)
				if !ok || sv == "" {
					return fmt.Errorf("choices - bo'sh bo'lmagan matnlar ro'yxati")
				}
				req.Choices = append(req.Choices, sv)
			}
		}
	}
	return nil
}

// aiFile — skriptdagi fayl qiymati ({name, bytes, ...}: ishlov parametri, Telegram fayli) -> AIFile.
func aiFile(o tengo.Object) (AIFile, error) {
	var m map[string]tengo.Object
	switch x := o.(type) {
	case *tengo.Map:
		m = x.Value
	case *tengo.ImmutableMap:
		m = x.Value
	default:
		return AIFile{}, fmt.Errorf("fayl {name, bytes} qiymati kutilgan")
	}
	b, ok := m["bytes"].(*tengo.Bytes)
	if !ok || len(b.Value) == 0 {
		return AIFile{}, fmt.Errorf("faylda mazmun (bytes) yo'q")
	}
	str := func(k string) string {
		if v, ok := m[k]; ok && v != nil {
			if s, ok := tengo.ToString(v); ok {
				return s
			}
		}
		return ""
	}
	name, mime := str("name"), str("mime")
	if mime == "" {
		mime = AIDetectMIME(name, b.Value)
	}
	return AIFile{Name: name, MIME: mime, Data: b.Value}, nil
}

// AIDetectMIME — fayl turi: kengaytma bo'yicha, bo'lmasa mazmun bo'yicha.
func AIDetectMIME(name string, data []byte) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".pdf":
		return "application/pdf"
	case ".ogg", ".oga", ".opus":
		return "audio/ogg"
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	case ".m4a":
		return "audio/mp4"
	case ".txt", ".csv":
		return "text/plain"
	}
	ct := http.DetectContentType(data)
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	return ct
}
