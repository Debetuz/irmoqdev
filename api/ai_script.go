package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/internal/llm"
)

// Skriptdagi ai.ask / ai.extract (2026-12-08, IRMOQ 0.29; businesslogic/ai.go): sozlangan SI yordamchi orqali.
// SI o'chiq yoki sozlanmagan bo'lsa nil qaytariladi - skript aniq xato oladi. Asboblar berilmaydi (SI bazani
// o'qimaydi), faqat skript bergan matn va fayllar ketadi.

const aiScriptTimeout = 2 * time.Minute

type aiScriptRunner struct {
	s   *Server
	ctx context.Context
	cfg llm.Config
}

func (s *Server) scriptAI(ctx context.Context) businesslogic.AIRunner {
	cfg, err := s.aiConfig(ctx)
	if err != nil || !cfg.Enabled || cfg.Validate() != nil {
		return nil
	}
	return &aiScriptRunner{s: s, ctx: ctx, cfg: cfg}
}

func (r *aiScriptRunner) run(system string, req businesslogic.AIRequest) (string, error) {
	client, err := r.s.aiClient(r.cfg)
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(req.Instruction)
	if req.Text != "" {
		text += "\n\n<input>\n" + req.Text + "\n</input>"
	}
	msg := llm.Message{Role: "user", Text: text}
	for _, f := range req.Files {
		msg.Attachments = append(msg.Attachments, llm.Attachment{Name: f.Name, MIME: f.MIME, Data: f.Data})
	}
	ctx := r.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, aiScriptTimeout)
	defer cancel()
	res, err := client.Run(ctx, llm.Request{System: system, Messages: []llm.Message{msg}, MaxSteps: 1})
	if err != nil {
		return "", aiProviderError(err)
	}
	return strings.TrimSpace(res.Text), nil
}

func (r *aiScriptRunner) Ask(req businesslogic.AIRequest) (string, error) {
	system := "You are a function inside a business application. Answer the instruction about the given input briefly and precisely, " +
		"without greetings or explanations. Never invent figures that are not in the input."
	if len(req.Choices) > 0 {
		system += " Answer with exactly one of these values and nothing else: " + strings.Join(req.Choices, " | ") + "."
	}
	return r.run(system, req)
}

func (r *aiScriptRunner) Extract(req businesslogic.AIRequest, fields map[string]string, many bool) ([]map[string]any, error) {
	var keys []string
	for k, t := range fields {
		keys = append(keys, fmt.Sprintf("%q: %s", k, t))
	}
	shape := "one JSON object"
	if many {
		shape = "a JSON array of objects (one per item found; [] if none)"
	}
	system := "You extract structured data from the input (text, image, PDF or audio) for a business application. " +
		"Return ONLY " + shape + " with exactly these keys and types: {" + strings.Join(keys, ", ") + "}. " +
		"decimal: a string with a dot and no thousands separators (\"1500.50\"); int: an integer; bool: true/false; " +
		"date: \"YYYY-MM-DD\"; timestamp: RFC3339. Use null when the value is not present - never guess. No markdown, no comments."
	if req.Instruction == "" {
		req.Instruction = "Extract the data."
	}
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		out, err := r.run(system, req)
		if err != nil {
			return nil, err
		}
		rows, err := parseAIExtract(out, fields, many)
		if err == nil {
			return rows, nil
		}
		lastErr = err
		req.Instruction += "\n\nYour previous answer was not valid JSON of the required shape (" + err.Error() + "). Return only the JSON."
	}
	return nil, fmt.Errorf("SI javobi kutilgan shaklda emas: %v", lastErr)
}

// parseAIExtract — model javobidan JSON (``` belgilari, oldi-orqa matn bo'lsa ham) va schema bo'yicha qiymatlar.
func parseAIExtract(out string, fields map[string]string, many bool) ([]map[string]any, error) {
	start := strings.IndexAny(out, "[{")
	end := strings.LastIndexAny(out, "]}")
	if start < 0 || end < start {
		return nil, fmt.Errorf("JSON topilmadi")
	}
	dec := json.NewDecoder(strings.NewReader(out[start : end+1]))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var items []any
	switch x := v.(type) {
	case []any:
		items = x
	case map[string]any:
		items = []any{x}
	default:
		return nil, fmt.Errorf("obyekt yoki ro'yxat kutilgan")
	}
	if !many && len(items) > 1 {
		items = items[:1]
	}
	rows := make([]map[string]any, 0, len(items))
	for i, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%d-element obyekt emas", i)
		}
		row := make(map[string]any, len(fields))
		for k, t := range fields {
			val, err := aiExtractValue(t, m[k])
			if err != nil {
				return nil, fmt.Errorf("%d-element %q: %v", i, k, err)
			}
			row[k] = val
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func aiExtractValue(typ string, v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	str := func() (string, bool) {
		switch x := v.(type) {
		case string:
			return strings.TrimSpace(x), true
		case json.Number:
			return x.String(), true
		}
		return "", false
	}
	switch typ {
	case "string":
		switch x := v.(type) {
		case string:
			return strings.TrimSpace(x), nil
		case json.Number:
			return x.String(), nil
		case bool:
			return fmt.Sprint(x), nil
		}
		return nil, fmt.Errorf("matn kutilgan")
	case "int":
		s, ok := str()
		if !ok || s == "" {
			return nil, fmt.Errorf("butun son kutilgan")
		}
		s = strings.NewReplacer(" ", "", " ", "").Replace(s)
		n, err := json.Number(s).Int64()
		if err != nil {
			return nil, fmt.Errorf("butun son emas: %q", s)
		}
		return n, nil
	case "decimal":
		s, ok := str()
		if !ok || s == "" {
			return nil, fmt.Errorf("son kutilgan")
		}
		s = strings.NewReplacer(" ", "", " ", "", "'", "").Replace(s)
		if strings.Contains(s, ",") && !strings.Contains(s, ".") {
			s = strings.Replace(s, ",", ".", 1)
		}
		d, err := decimal.NewFromString(s)
		if err != nil {
			return nil, fmt.Errorf("son emas: %q", s)
		}
		return d, nil
	case "bool":
		if b, ok := v.(bool); ok {
			return b, nil
		}
		return nil, fmt.Errorf("true/false kutilgan")
	case "date":
		s, _ := str()
		if t, err := time.Parse("2006-01-02", s); err == nil {
			return t.Format("2006-01-02"), nil
		}
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t.Format("2006-01-02"), nil
		}
		return nil, fmt.Errorf("sana YYYY-MM-DD kutilgan: %q", s)
	case "timestamp":
		s, _ := str()
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t.UTC().Format(time.RFC3339), nil
		}
		if t, err := time.Parse("2006-01-02", s); err == nil {
			return t.Format(time.RFC3339), nil
		}
		return nil, fmt.Errorf("RFC3339 vaqt kutilgan: %q", s)
	}
	return nil, fmt.Errorf("noma'lum tur %q", typ)
}
