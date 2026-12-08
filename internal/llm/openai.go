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

// OpenAI-mos protokol (POST <base_url>/chat/completions, function calling). Anthropic'dan boshqa
// provayderlar uchun: DeepSeek, OpenAI, Gemini'ning mos endpoint'i, lokal Ollama / LM Studio
// (lokal modelda ma'lumot kompyuterdan chiqmaydi). Faqat stdlib.

type openAIClient struct {
	cfg  Config
	http *http.Client
}

func newOpenAI(cfg Config) *openAIClient {
	return &openAIClient{cfg: cfg, http: &http.Client{Timeout: RequestTimeout}}
}

type oaToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type oaMessage struct {
	Role       string       `json:"role"`
	Content    any          `json:"content"` // matn (*string yoki string) yoki ilovali qismlar ro'yxati; null - asbob chaqiruvida
	ToolCalls  []oaToolCall `json:"tool_calls,omitempty"`
	ToolCallID string       `json:"tool_call_id,omitempty"`
}

type oaResponse struct {
	Choices []struct {
		Message      oaMessage `json:"message"`
		FinishReason string    `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int64 `json:"prompt_tokens"`
		CompletionTokens int64 `json:"completion_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func strPtr(s string) *string { return &s }

func (c *openAIClient) Run(ctx context.Context, req Request) (*Result, error) {
	if err := req.validate(); err != nil {
		return nil, err
	}
	var tools []map[string]any
	for _, t := range req.Tools {
		tools = append(tools, map[string]any{"type": "function", "function": map[string]any{
			"name": t.Name, "description": t.Description, "parameters": t.Schema,
		}})
	}
	var messages []oaMessage
	if req.System != "" {
		messages = append(messages, oaMessage{Role: "system", Content: strPtr(req.System)})
	}
	for _, m := range req.Messages {
		if len(m.Attachments) == 0 {
			messages = append(messages, oaMessage{Role: m.Role, Content: strPtr(m.Text)})
			continue
		}
		parts := []map[string]any{}
		for _, a := range m.Attachments {
			data := base64.StdEncoding.EncodeToString(a.Data)
			switch a.Kind() {
			case "image":
				parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]any{"url": "data:" + a.MIME + ";base64," + data}})
			case "pdf":
				parts = append(parts, map[string]any{"type": "file", "file": map[string]any{"filename": a.Name, "file_data": "data:application/pdf;base64," + data}})
			case "audio":
				format := map[string]string{"audio/mpeg": "mp3", "audio/mp3": "mp3", "audio/wav": "wav", "audio/x-wav": "wav"}[a.MIME]
				if format == "" {
					return nil, errAttachment(ProtocolOpenAI, a)
				}
				parts = append(parts, map[string]any{"type": "input_audio", "input_audio": map[string]any{"data": data, "format": format}})
			default:
				return nil, errAttachment(ProtocolOpenAI, a)
			}
		}
		parts = append(parts, map[string]any{"type": "text", "text": m.Text})
		messages = append(messages, oaMessage{Role: m.Role, Content: parts})
	}
	res := &Result{}
	for step := 0; ; step++ {
		body := map[string]any{"model": c.cfg.Model, "messages": messages, "max_tokens": DefaultMaxTokens}
		if len(tools) > 0 {
			body["tools"] = tools
		}
		resp, err := c.call(ctx, body)
		if err != nil {
			return nil, err
		}
		res.InputTokens += resp.Usage.PromptTokens
		res.OutputTokens += resp.Usage.CompletionTokens
		if len(resp.Choices) == 0 {
			return nil, &Error{Kind: "bad_request", Message: "SI xizmati bo'sh javob qaytardi"}
		}
		ch := resp.Choices[0]
		text, _ := ch.Message.Content.(string)
		if len(ch.Message.ToolCalls) == 0 {
			res.Text = text
			res.Truncated = ch.FinishReason == "length"
			return res, nil
		}
		if step+1 >= req.steps() {
			res.Text, res.Truncated = text, true
			return res, nil
		}
		assistant := ch.Message
		assistant.Role = "assistant"
		messages = append(messages, assistant)
		for _, tc := range ch.Message.ToolCalls {
			input := json.RawMessage(tc.Function.Arguments)
			var out string
			if !json.Valid(input) {
				out = "asbob argumentlari JSON emas"
				res.Steps = append(res.Steps, Step{Tool: tc.Function.Name, Input: json.RawMessage("{}"), Error: out})
			} else {
				out, _ = runTool(ctx, req.Tools, tc.Function.Name, input, res)
			}
			messages = append(messages, oaMessage{Role: "tool", ToolCallID: tc.ID, Content: strPtr(out)})
		}
	}
}

func (c *openAIClient) call(ctx context.Context, body map[string]any) (*oaResponse, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	url := strings.TrimRight(c.cfg.BaseURL, "/") + "/chat/completions"
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, &Error{Kind: "bad_request", Message: "base_url noto'g'ri: " + err.Error()}
	}
	hreq.Header.Set("Content-Type", "application/json")
	if key := c.cfg.ResolvedKey(); key != "" {
		hreq.Header.Set("Authorization", "Bearer "+key)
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
	var out oaResponse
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
			return nil, &Error{Kind: "bad_request", Message: "model yoki manzil topilmadi (model nomi va base_url ni tekshiring)" + detail}
		case hresp.StatusCode >= 500:
			return nil, &Error{Kind: "unavailable", Message: "SI xizmati vaqtincha ishlamayapti, keyinroq urinib ko'ring"}
		default:
			return nil, &Error{Kind: "bad_request", Message: fmt.Sprintf("SI xizmati so'rovni qabul qilmadi (%d)%s", hresp.StatusCode, detail)}
		}
	}
	return &out, nil
}
