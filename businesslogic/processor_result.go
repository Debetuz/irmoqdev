package businesslogic

import (
	"fmt"
	"slices"

	"github.com/d5/tengo/v2"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Ishlovning natija jadvali (2026-12-08, `result:`): ikki bosqichli ishlov - "o'qish" (preview) va "bajarish".
//
//	preview            - true: faqat o'qish (hech narsa yozilmaydi, selected(...) doim false)
//	result.add(key, {ustun: qiymat, ...}[, {status: "new"|"exists"|"attention"|"error", note: "...", mark: bool}])
//	selected(key)      - bajarishda: foydalanuvchi shu qatorni belgilaganmi
//
// Skript ikkala bosqichda bir xil qatorlarni bir xil kalit bilan qo'shishi kerak (kalit - masalan hujjat raqami
// va sanasi). Holati "error" bo'lgan qator belgilanmaydi: selected(key) shu ishga tushirishda result.add qilingan
// bo'lsa false qaytaradi - shuning uchun avval result.add, keyin selected chaqiriladi.

// processorMaxRows — natija jadvali qatorlari chegarasi.
const processorMaxRows = 10000

// ResultRow — natija jadvali qatori.
type ResultRow struct {
	Key    string                 `json:"key"`
	Status string                 `json:"status"`
	Note   string                 `json:"note,omitempty"`
	Mark   bool                   `json:"mark"`
	Fields map[string]interface{} `json:"fields"`
}

// processorResultTable — skriptdagi `result`, `selected`, `preview` global'lari holati.
type processorResultTable struct {
	p        *metadata.ProcessorDef
	result   *ProcessorResult
	preview  bool
	selected map[string]bool
	index    map[string]int // kalit -> Rows indeksi
}

func (t *processorResultTable) addFunc() *tengo.UserFunction {
	return &tengo.UserFunction{Name: "add", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) < 2 || len(args) > 3 {
			return nil, fmt.Errorf("result.add(key, fields[, opts]) 2 yoki 3 ta argument talab qiladi, berildi %d", len(args))
		}
		key, ok := tengo.ToString(args[0])
		if !ok || key == "" {
			return nil, fmt.Errorf("result.add: kalit bo'sh bo'lmagan matn yoki son bo'lishi kerak")
		}
		if _, dup := t.index[key]; dup {
			return nil, fmt.Errorf("result.add: kalit %q takrorlangan (har qator o'z kaliti bilan)", key)
		}
		if len(t.result.Rows) >= processorMaxRows {
			return nil, fmt.Errorf("result.add: natija jadvali %d qatordan oshmasligi kerak", processorMaxRows)
		}
		raw, err := mapArgToGo(args[1])
		if err != nil {
			return nil, fmt.Errorf("result.add: %w", err)
		}
		fields := make(map[string]interface{}, len(raw))
		for name, v := range raw {
			f, ok := t.p.ResultField(name)
			if !ok {
				return nil, fmt.Errorf("result.add: Processor.%s natija jadvalida %q ustuni yo'q", t.p.Name, name)
			}
			if v == nil {
				fields[name] = nil
				continue
			}
			f.Optional = true // ko'rsatish uchun: bo'sh qiymat xato emas
			cv, err := convertFieldValue(f, v)
			if err != nil {
				return nil, fmt.Errorf("result.add: %s: %w", name, err)
			}
			if s, ok := cv.(string); ok && f.Type == metadata.TypeDecimal {
				// Ko'rsatish uchun ustun shkalasida ("10.5" -> "10.50"), bazadagi kabi.
				if d, err := decimal.NewFromString(s); err == nil {
					cv = d.StringFixed(int32(f.Scale))
				}
			}
			fields[name] = cv
		}
		row := ResultRow{Key: key, Status: metadata.ResultStatusNew, Fields: fields}
		markSet := false
		if len(args) == 3 {
			opts, err := mapArgToGo(args[2])
			if err != nil {
				return nil, fmt.Errorf("result.add: opts: %w", err)
			}
			for k, v := range opts {
				switch k {
				case "status":
					s, ok := v.(string)
					if !ok || !slices.Contains(metadata.ResultStatuses, s) {
						return nil, fmt.Errorf("result.add: status %v - %v dan biri", v, metadata.ResultStatuses)
					}
					row.Status = s
				case "note":
					s, ok := v.(string)
					if !ok {
						return nil, fmt.Errorf("result.add: note matn bo'lishi kerak")
					}
					row.Note = s
				case "mark":
					b, ok := v.(bool)
					if !ok {
						return nil, fmt.Errorf("result.add: mark true yoki false bo'lishi kerak")
					}
					row.Mark, markSet = b, true
				default:
					return nil, fmt.Errorf("result.add: opts'da noma'lum kalit %q (status, note, mark)", k)
				}
			}
		}
		if !markSet {
			row.Mark = row.Status == metadata.ResultStatusNew || row.Status == metadata.ResultStatusAttention
		}
		if row.Status == metadata.ResultStatusError {
			row.Mark = false
		}
		t.index[key] = len(t.result.Rows)
		t.result.Rows = append(t.result.Rows, row)
		return tengo.UndefinedValue, nil
	}}
}

func (t *processorResultTable) selectedFunc() *tengo.UserFunction {
	return &tengo.UserFunction{Name: "selected", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("selected(key) 1 ta argument talab qiladi, berildi %d", len(args))
		}
		key, ok := tengo.ToString(args[0])
		if !ok {
			return nil, fmt.Errorf("selected: kalit matn yoki son bo'lishi kerak")
		}
		if t.preview || !t.selected[key] {
			return tengo.FalseValue, nil
		}
		if i, ok := t.index[key]; ok && t.result.Rows[i].Status == metadata.ResultStatusError {
			return tengo.FalseValue, nil
		}
		return tengo.TrueValue, nil
	}}
}

// addResultGlobals — `result:` e'lon qilingan ishlovda preview, result va selected global'lari.
func addResultGlobals(s interface {
	Add(string, interface{}) error
}, ctx ProcessorContext, result *ProcessorResult) error {
	t := &processorResultTable{p: ctx.Processor, result: result, preview: ctx.Preview, selected: ctx.Selected, index: map[string]int{}}
	result.Rows = []ResultRow{}
	for name, v := range map[string]interface{}{
		"preview":  ctx.Preview,
		"result":   &tengo.ImmutableMap{Value: map[string]tengo.Object{"add": t.addFunc()}},
		"selected": t.selectedFunc(),
	} {
		if err := s.Add(name, v); err != nil {
			return fmt.Errorf("businesslogic: RunProcessor: %s global'ini qo'shib bo'lmadi: %w", name, err)
		}
	}
	return nil
}
