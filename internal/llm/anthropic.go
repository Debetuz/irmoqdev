package llm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// fallbackModels - rad etilgan so'rovni (stop_reason: refusal) server tomonda zaxira modelga yo'naltirishni
// qo'llab-quvvatlaydigan modellar (faqat Anthropic'ning o'z manzilida).
var fallbackModels = map[string]bool{
	"claude-fable-5-2": true, "claude-fable-5-1": true, "claude-opus-5-5": true, "claude-opus-5": true, "claude-sonnet-5-5": true,
}

const fallbackBeta = "server-side-fallback-2026-07-01"

type anthropicClient struct {
	cfg    Config
	client anthropic.Client
}

func newAnthropic(cfg Config) *anthropicClient {
	opts := []option.RequestOption{option.WithAPIKey(cfg.ResolvedKey()), option.WithRequestTimeout(RequestTimeout)}
	if cfg.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(cfg.BaseURL))
	}
	return &anthropicClient{cfg: cfg, client: anthropic.NewClient(opts...)}
}

func (c *anthropicClient) Run(ctx context.Context, req Request) (*Result, error) {
	if err := req.validate(); err != nil {
		return nil, err
	}
	tools := make([]anthropic.ToolUnionParam, 0, len(req.Tools))
	for _, t := range req.Tools {
		tp := anthropic.ToolParam{Name: t.Name, Description: anthropic.String(t.Description)}
		if props, ok := t.Schema["properties"].(map[string]any); ok {
			tp.InputSchema.Properties = props
		}
		if reqd, ok := t.Schema["required"].([]string); ok {
			tp.InputSchema.Required = reqd
		}
		tools = append(tools, anthropic.ToolUnionParam{OfTool: &tp})
	}
	messages := make([]anthropic.MessageParam, 0, len(req.Messages))
	for _, m := range req.Messages {
		if m.Role == "assistant" {
			messages = append(messages, anthropic.NewAssistantMessage(anthropic.NewTextBlock(m.Text)))
			continue
		}
		blocks := make([]anthropic.ContentBlockParamUnion, 0, len(m.Attachments)+1)
		for _, a := range m.Attachments {
			data := base64.StdEncoding.EncodeToString(a.Data)
			switch a.Kind() {
			case "image":
				blocks = append(blocks, anthropic.NewImageBlockBase64(a.MIME, data))
			case "pdf":
				blocks = append(blocks, anthropic.NewDocumentBlock(anthropic.Base64PDFSourceParam{Data: data}))
			default:
				return nil, errAttachment(ProtocolAnthropic, a)
			}
		}
		blocks = append(blocks, anthropic.NewTextBlock(m.Text))
		messages = append(messages, anthropic.NewUserMessage(blocks...))
	}
	// Rad etilganda zaxira model (server-side fallbacks): faqat Anthropic'ning o'z manzili va mos modellarda.
	useFallback := c.cfg.BaseURL == "" && fallbackModels[c.cfg.Model]

	res := &Result{}
	for step := 0; ; step++ {
		params := anthropic.MessageNewParams{
			Model:     c.cfg.Model,
			MaxTokens: DefaultMaxTokens,
			Messages:  messages,
			Tools:     tools,
		}
		if req.System != "" {
			params.System = []anthropic.TextBlockParam{{Text: req.System}}
		}
		var ropts []option.RequestOption
		if useFallback {
			ropts = append(ropts, option.WithHeaderAdd("anthropic-beta", fallbackBeta), option.WithJSONSet("fallbacks", "default"))
		}
		resp, err := c.client.Messages.New(ctx, params, ropts...)
		if err != nil && useFallback && isBadRequest(err) {
			// Zaxira parametri bu hisobda qabul qilinmasa - usiz qayta urinamiz (keyingi qadamlarda ham).
			useFallback = false
			resp, err = c.client.Messages.New(ctx, params)
		}
		if err != nil {
			return nil, anthropicError(err)
		}
		res.InputTokens += resp.Usage.InputTokens
		res.OutputTokens += resp.Usage.OutputTokens
		messages = append(messages, resp.ToParam())

		var results []anthropic.ContentBlockParamUnion
		var text strings.Builder
		for _, block := range resp.Content {
			switch v := block.AsAny().(type) {
			case anthropic.TextBlock:
				text.WriteString(v.Text)
			case anthropic.ToolUseBlock:
				if resp.StopReason != anthropic.StopReasonToolUse {
					continue // max_tokens/refusal bilan uzilgan chaqiruv bajarilmaydi
				}
				out, isErr := runTool(ctx, req.Tools, v.Name, json.RawMessage(v.JSON.Input.Raw()), res)
				results = append(results, anthropic.NewToolResultBlock(v.ID, out, isErr))
			}
		}
		switch resp.StopReason {
		case anthropic.StopReasonToolUse:
			if step+1 >= req.steps() {
				res.Text, res.Truncated = text.String(), true
				return res, nil
			}
			messages = append(messages, anthropic.NewUserMessage(results...))
			continue
		case anthropic.StopReasonRefusal:
			return nil, &Error{Kind: "refusal", Message: "model bu so'rovga javob berishni rad etdi"}
		case anthropic.StopReasonMaxTokens:
			res.Truncated = true
		}
		res.Text = text.String()
		return res, nil
	}
}

func isBadRequest(err error) bool {
	var apierr *anthropic.Error
	return errors.As(err, &apierr) && apierr.StatusCode == 400
}

// anthropicError - SDK xatosini foydalanuvchiga tushunarli sababga aylantiradi (kalit matni hech qachon chiqmaydi).
func anthropicError(err error) error {
	var apierr *anthropic.Error
	if errors.As(err, &apierr) {
		switch {
		case apierr.StatusCode == 401 || apierr.StatusCode == 403:
			return &Error{Kind: "auth", Message: "API kaliti qabul qilinmadi (kalit va ruxsatlarni tekshiring)"}
		case apierr.StatusCode == 429:
			return &Error{Kind: "rate_limit", Message: "so'rovlar chegarasiga yetildi, birozdan keyin urinib ko'ring"}
		case apierr.StatusCode == 404:
			return &Error{Kind: "bad_request", Message: "model yoki manzil topilmadi (model nomi va base_url ni tekshiring)"}
		case apierr.StatusCode >= 500:
			return &Error{Kind: "unavailable", Message: "SI xizmati vaqtincha ishlamayapti, keyinroq urinib ko'ring"}
		default:
			return &Error{Kind: "bad_request", Message: "SI xizmati so'rovni qabul qilmadi: " + apierr.Error()}
		}
	}
	var nerr net.Error
	if errors.As(err, &nerr) || errors.Is(err, context.DeadlineExceeded) {
		return &Error{Kind: "network", Message: "SI xizmatiga ulanib bo'lmadi (internet yoki manzilni tekshiring)"}
	}
	return &Error{Kind: "network", Message: "SI xizmatiga murojaat xatosi: " + err.Error()}
}
