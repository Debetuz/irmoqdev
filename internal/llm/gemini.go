package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Google Gemini'ning o'z protokoli (2026-12-08): POST <base>/v1beta/models/<model>:generateContent, kalit
// `x-goog-api-key` sarlavhasida (URL'da emas - jurnalga tushmasin). Asboblar `functionDeclarations`
// (`parametersJsonSchema` - to'liq JSON Schema), ilovalar `inlineData` (rasm, PDF, ovoz). Model javobidagi qismlar
// (shu jumladan fikrlash imzolari) keyingi so'rovga O'ZGARISHSIZ qaytariladi - aks holda asbobli suhbat uziladi.
// Faqat stdlib.

const geminiDefaultBase = "https://generativelanguage.googleapis.com"

type geminiClient struct {
	cfg  Config
	http *http.Client
}

func newGemini(cfg Config) *geminiClient {
	return &geminiClient{cfg: cfg, http: &http.Client{Timeout: RequestTimeout}}
}

type gmContent struct {
	Role  string            `json:"role,omitempty"`
	Parts []json.RawMessage `json:"parts"`
}

type gmResponse struct {
	Candidates []struct {
		Content      gmContent `json:"content"`
		FinishReason string    `json:"finishReason"`
	} `json:"candidates"`
	PromptFeedback *struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
	UsageMetadata struct {
		PromptTokenCount     int64 `json:"promptTokenCount"`
		CandidatesTokenCount int64 `json:"candidatesTokenCount"`
	} `json:"usageMetadata"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

type gmPart struct {
	Text         string `json:"text,omitempty"`
	FunctionCall *struct {
		Name string          `json:"name"`
		Args json.RawMessage `json:"args"`
	} `json:"functionCall,omitempty"`
	Thought bool `json:"thought,omitempty"`
}

func gmRaw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func (c *geminiClient) Run(ctx context.Context, req Request) (*Result, error) {
	if err := req.validate(); err != nil {
		return nil, err
	}
	var contents []gmContent
	for _, m := range req.Messages {
		role := "user"
		if m.Role == "assistant" {
			role = "model"
		}
		var parts []json.RawMessage
		for _, a := range m.Attachments {
			if a.Kind() == "" {
				return nil, errAttachment(ProtocolGemini, a)
			}
			parts = append(parts, gmRaw(map[string]any{"inlineData": map[string]any{"mimeType": a.MIME, "data": base64.StdEncoding.EncodeToString(a.Data)}}))
		}
		parts = append(parts, gmRaw(map[string]any{"text": m.Text}))
		contents = append(contents, gmContent{Role: role, Parts: parts})
	}
	body := map[string]any{"generationConfig": map[string]any{"maxOutputTokens": DefaultMaxTokens}}
	if req.System != "" {
		body["systemInstruction"] = map[string]any{"parts": []map[string]any{{"text": req.System}}}
	}
	if len(req.Tools) > 0 {
		var decls []map[string]any
		for _, t := range req.Tools {
			decls = append(decls, map[string]any{"name": t.Name, "description": t.Description, "parametersJsonSchema": t.Schema})
		}
		body["tools"] = []map[string]any{{"functionDeclarations": decls}}
	}
	res := &Result{}
	for step := 0; ; step++ {
		body["contents"] = contents
		resp, err := c.call(ctx, body)
		if err != nil {
			return nil, err
		}
		res.InputTokens += resp.UsageMetadata.PromptTokenCount
		res.OutputTokens += resp.UsageMetadata.CandidatesTokenCount
		if len(resp.Candidates) == 0 {
			if resp.PromptFeedback != nil && resp.PromptFeedback.BlockReason != "" {
				return nil, &Error{Kind: "refusal", Message: "model bu so'rovga javob berishni rad etdi (" + resp.PromptFeedback.BlockReason + ")"}
			}
			return nil, &Error{Kind: "bad_request", Message: "SI xizmati bo'sh javob qaytardi"}
		}
		cand := resp.Candidates[0]
		var text strings.Builder
		var calls []gmPart
		for _, raw := range cand.Content.Parts {
			var p gmPart
			if json.Unmarshal(raw, &p) != nil {
				continue
			}
			switch {
			case p.FunctionCall != nil:
				calls = append(calls, p)
			case p.Text != "" && !p.Thought:
				text.WriteString(p.Text)
			}
		}
		switch cand.FinishReason {
		case "SAFETY", "RECITATION", "PROHIBITED_CONTENT", "BLOCKLIST", "SPII":
			return nil, &Error{Kind: "refusal", Message: "model bu so'rovga javob berishni rad etdi (" + cand.FinishReason + ")"}
		}
		if len(calls) == 0 {
			res.Text = text.String()
			res.Truncated = cand.FinishReason == "MAX_TOKENS"
			return res, nil
		}
		if step+1 >= req.steps() {
			res.Text, res.Truncated = text.String(), true
			return res, nil
		}
		// Model qismlari (fikrlash imzolari bilan) o'zgarishsiz tarixga.
		contents = append(contents, gmContent{Role: "model", Parts: cand.Content.Parts})
		var answers []json.RawMessage
		for _, p := range calls {
			input := p.FunctionCall.Args
			if len(input) == 0 || string(input) == "null" {
				input = json.RawMessage("{}")
			}
			out, isErr := runTool(ctx, req.Tools, p.FunctionCall.Name, input, res)
			resp := map[string]any{"content": out}
			if isErr {
				resp = map[string]any{"error": out}
			}
			answers = append(answers, gmRaw(map[string]any{"functionResponse": map[string]any{"name": p.FunctionCall.Name, "response": resp}}))
		}
		contents = append(contents, gmContent{Role: "user", Parts: answers})
	}
}

func (c *geminiClient) call(ctx context.Context, body map[string]any) (*gmResponse, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	base := strings.TrimRight(c.cfg.BaseURL, "/")
	if base == "" {
		base = geminiDefaultBase
	}
	url := base + "/v1beta/models/" + c.cfg.Model + ":generateContent"
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, &Error{Kind: "bad_request", Message: "base_url noto'g'ri: " + err.Error()}
	}
	hreq.Header.Set("Content-Type", "application/json")
	if key := c.cfg.ResolvedKey(); key != "" {
		hreq.Header.Set("x-goog-api-key", key)
	}
	hresp, err := c.http.Do(hreq)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, err
		}
		return nil, &Error{Kind: "network", Message: "SI xizmatiga ulanib bo'lmadi (manzil yoki internetni tekshiring)"}
	}
	defer hresp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(hresp.Body, 16<<20))
	if err != nil {
		return nil, &Error{Kind: "network", Message: "SI xizmati javobini o'qib bo'lmadi"}
	}
	var out gmResponse
	_ = json.Unmarshal(data, &out)
	if hresp.StatusCode/100 != 2 {
		detail := ""
		if out.Error != nil {
			detail = ": " + out.Error.Message
		}
		switch {
		case hresp.StatusCode == 401 || hresp.StatusCode == 403:
			return nil, &Error{Kind: "auth", Message: "API kaliti qabul qilinmadi (kalit va ruxsatlarni tekshiring)"}
		case hresp.StatusCode == 429:
			return nil, &Error{Kind: "rate_limit", Message: "so'rovlar chegarasiga yetildi, birozdan keyin urinib ko'ring"}
		case hresp.StatusCode == 404:
			return nil, &Error{Kind: "bad_request", Message: "model topilmadi (model nomini tekshiring)" + detail}
		case hresp.StatusCode >= 500:
			return nil, &Error{Kind: "unavailable", Message: "SI xizmati vaqtincha ishlamayapti, keyinroq urinib ko'ring"}
		default:
			return nil, &Error{Kind: "bad_request", Message: fmt.Sprintf("SI xizmati so'rovni qabul qilmadi (%d)%s", hresp.StatusCode, detail)}
		}
	}
	return &out, nil
}
