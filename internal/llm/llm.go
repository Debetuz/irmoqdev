// Package llm - katta til modellariga (LLM) murojaat (B33, 2026-12-01): asboblar (tool use) bilan
// agent tsikli. Uch protokol: "anthropic" (rasmiy Go SDK, Claude modellari), "openai"
// (OpenAI-mos /chat/completions: DeepSeek, OpenAI, lokal Ollama / LM Studio) va "gemini" (2026-12-08,
// Google Gemini'ning o'z generateContent protokoli: rasm, PDF va OVOZ ilovalari bilan).
//
// Paket IRMOQ'ning boshqa qatlamlarini bilmaydi: asboblar chaqiruvchi (api) tomonidan beriladi.
// Standart holda SI O'CHIQ - admin sozlamaguncha hech qanday ma'lumot tashqariga ketmaydi.
package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	ProtocolAnthropic = "anthropic"
	ProtocolOpenAI    = "openai"
	ProtocolGemini    = "gemini"

	// DefaultAnthropicModel - Anthropic protokoli uchun standart model.
	DefaultAnthropicModel = "claude-opus-5-5"
	// DefaultMaxTokens - bitta javobning eng ko'p chiqish tokenlari (oqimsiz so'rov uchun xavfsiz qiymat).
	DefaultMaxTokens = 16000
	// DefaultMaxSteps - bitta savolda model necha marta asbob chaqira oladi (keyin to'xtatiladi).
	DefaultMaxSteps = 8
	// RequestTimeout - provayderga bitta so'rovning eng uzun vaqti.
	RequestTimeout = 3 * time.Minute
)

// Config - SI sozlamalari (bazada `irmoq_settings` da saqlanadi, sxemaga va eksportga kirmaydi).
type Config struct {
	Enabled  bool   `json:"enabled"`
	Protocol string `json:"protocol"`           // anthropic | openai | gemini
	BaseURL  string `json:"base_url,omitempty"` // bo'sh - protokolning standart manzili
	APIKey   string `json:"api_key,omitempty"`  // yoki "${env:NOM}" - muhit o'zgaruvchisidan
	Model    string `json:"model"`
}

// Validate - sozlama to'liqligini tekshiradi (Enabled bo'lmasa ham shakl tekshiriladi).
func (c Config) Validate() error {
	switch c.Protocol {
	case ProtocolAnthropic, ProtocolOpenAI, ProtocolGemini:
	default:
		return fmt.Errorf("protokol %q noma'lum (anthropic | openai | gemini)", c.Protocol)
	}
	if strings.TrimSpace(c.Model) == "" {
		return errors.New("model ko'rsatilmagan")
	}
	if c.BaseURL != "" && !strings.HasPrefix(c.BaseURL, "https://") && !strings.HasPrefix(c.BaseURL, "http://") {
		return errors.New("base_url http:// yoki https:// bilan boshlanishi kerak")
	}
	if c.Protocol == ProtocolOpenAI && c.BaseURL == "" {
		return errors.New("openai protokoli uchun base_url majburiy (masalan https://api.deepseek.com/v1 yoki http://localhost:11434/v1)")
	}
	return nil
}

// ResolvedKey - kalit; "${env:NOM}" ko'rinishida bo'lsa muhit o'zgaruvchisidan olinadi.
func (c Config) ResolvedKey() string {
	k := strings.TrimSpace(c.APIKey)
	if strings.HasPrefix(k, "${env:") && strings.HasSuffix(k, "}") {
		return os.Getenv(k[len("${env:") : len(k)-1])
	}
	return k
}

// Message - suhbat tarixidagi bitta xabar (matn; asbob chaqiruvlari tsikl ichida qoladi). Attachments - faqat
// dastur ichidan (skript, bot) beriladi, chat API'sidan JSON orqali kelmaydi.
type Message struct {
	Role        string       `json:"role"` // user | assistant
	Text        string       `json:"text"`
	Attachments []Attachment `json:"-"`
}

// Attachment - xabarga ilova (2026-12-08): rasm, PDF yoki ovoz. Protokol qo'llamaydigan tur - aniq xato.
type Attachment struct {
	Name string
	MIME string // image/png, image/jpeg, image/webp, image/gif, application/pdf, audio/ogg, audio/mpeg, audio/wav ...
	Data []byte
}

// Kind - "image" | "pdf" | "audio" | "" (noma'lum).
func (a Attachment) Kind() string {
	switch {
	case strings.HasPrefix(a.MIME, "image/"):
		return "image"
	case a.MIME == "application/pdf":
		return "pdf"
	case strings.HasPrefix(a.MIME, "audio/"):
		return "audio"
	}
	return ""
}

// errAttachment - protokol bu ilova turini qabul qilmaydi.
func errAttachment(protocol string, a Attachment) error {
	return &Error{Kind: "bad_request", Message: fmt.Sprintf("%s protokoli %q (%s) ilovasini qabul qilmaydi", protocol, a.Name, a.MIME)}
}

// Tool - modelga beriladigan asbob. Run xato qaytarsa, matni modelga is_error natija sifatida beriladi
// (model so'rovni tuzatib qayta urinishi uchun) - tsikl to'xtamaydi.
type Tool struct {
	Name        string
	Description string
	Schema      map[string]any // JSON Schema: {"type":"object","properties":{...},"required":[...]}
	Run         func(ctx context.Context, input json.RawMessage) (string, error)
}

// Step - bajarilgan bitta asbob chaqiruvi (foydalanuvchiga ko'rsatish va audit uchun).
type Step struct {
	Tool   string          `json:"tool"`
	Input  json.RawMessage `json:"input"`
	Output string          `json:"output,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// Result - agent tsikli natijasi.
type Result struct {
	Text         string `json:"text"`
	Steps        []Step `json:"steps"`
	InputTokens  int64  `json:"input_tokens"`
	OutputTokens int64  `json:"output_tokens"`
	// Truncated - qadam chegarasiga yetildi yoki model javobni tugatmadi (max_tokens).
	Truncated bool `json:"truncated,omitempty"`
}

// Request - bitta savol: tizim ko'rsatmasi, tarix (oxirgisi - foydalanuvchi xabari) va asboblar.
type Request struct {
	System   string
	Messages []Message
	Tools    []Tool
	MaxSteps int
}

// Client - protokoldan mustaqil agent.
type Client interface {
	Run(ctx context.Context, req Request) (*Result, error)
}

// Error - provayder xatosi, foydalanuvchiga ko'rsatiladigan sabab bilan.
type Error struct {
	Kind    string // auth | rate_limit | bad_request | refusal | unavailable | network
	Message string
}

func (e *Error) Error() string { return e.Message }

// New - sozlamaga mos mijoz.
func New(cfg Config) (Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	switch cfg.Protocol {
	case ProtocolAnthropic:
		return newAnthropic(cfg), nil
	case ProtocolGemini:
		return newGemini(cfg), nil
	default:
		return newOpenAI(cfg), nil
	}
}

func (r Request) validate() error {
	if len(r.Messages) == 0 || r.Messages[len(r.Messages)-1].Role != "user" {
		return errors.New("suhbat foydalanuvchi xabari bilan tugashi kerak")
	}
	for _, m := range r.Messages {
		if m.Role != "user" && m.Role != "assistant" {
			return fmt.Errorf("xabar roli %q noma'lum (user | assistant)", m.Role)
		}
	}
	return nil
}

func (r Request) steps() int {
	if r.MaxSteps > 0 {
		return r.MaxSteps
	}
	return DefaultMaxSteps
}

// runTool - asbobni nomi bo'yicha bajaradi va qadamni qayd etadi; natija matni va xato belgisi.
func runTool(ctx context.Context, tools []Tool, name string, input json.RawMessage, res *Result) (string, bool) {
	if len(input) == 0 {
		input = json.RawMessage("{}")
	}
	step := Step{Tool: name, Input: input}
	var out string
	var err error
	found := false
	for _, t := range tools {
		if t.Name == name {
			found = true
			out, err = t.Run(ctx, input)
			break
		}
	}
	if !found {
		err = fmt.Errorf("asbob %q mavjud emas", name)
	}
	if err != nil {
		step.Error = err.Error()
		res.Steps = append(res.Steps, step)
		return err.Error(), true
	}
	step.Output = out
	res.Steps = append(res.Steps, step)
	return out, false
}
