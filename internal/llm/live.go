package llm

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Debetuz/irmoqdev/internal/ws"
)

// Jonli ovozli suhbat (O148): mijoz ovozi modelga oqim bilan ketadi, model ovozi oqim bilan keladi. Hozirça bitta provayder -
// Google Gemini Live; yuqori qatlam faqat LiveSession ni biladi, keyin boşqasi qöşilsa telefon kodi özgarmaydi.

const (
	// DefaultLiveModel - ovozli suhbat modeli.
	DefaultLiveModel = "gemini-live-1"
	// DefaultLiveVoice - robot ovozi.
	DefaultLiveVoice = "Kore"

	liveBase    = "wss://generativelanguage.googleapis.com"
	livePath    = "/ws/google.ai.generativelanguage.v1beta.GenerativeService.BidiGenerateContent"
	liveConnect = 12 * time.Second // qönğiroq qilgan odam bundan uzoq jimlikni kutmaydi
)

// LiveConfig - bitta suhbat sozlamasi. Tools dagi Run çaqirilmaydi: asbobni suhbat egasi bajaradi (rozilik va tartib öşanda).
type LiveConfig struct {
	APIKey   string
	Model    string // böş - DefaultLiveModel
	Voice    string // böş - DefaultLiveVoice
	Language string // nutq kodi, masalan uz-UZ; model rad etsa - kodsiz ulanadi
	System   string
	Tools    []Tool
	BaseURL  string // böş - Google; testlar ws:// beradi
}

// ToolCall - model söragan asbob.
type ToolCall struct {
	ID   string
	Name string
	Args json.RawMessage
}

// LiveUsage - bitta hisob xabari. Har xabar alohida hisoblanadi (jamlanma emas). Turi aytilmagan token ovoz deb olinadi:
// u qimmatroq, hisob haqiqiydan kam çiqmaydi.
type LiveUsage struct {
	AudioIn, TextIn, AudioOut, TextOut int64
}

// Add - yiğindi.
func (u *LiveUsage) Add(x LiveUsage) {
	u.AudioIn += x.AudioIn
	u.TextIn += x.TextIn
	u.AudioOut += x.AudioOut
	u.TextOut += x.TextOut
}

// LiveEvent - modeldan kelgan bitta xabar; töldirilmagan maydon - xabarda bu narsa yöq.
type LiveEvent struct {
	Audio              []int16 // 24 kHz
	UserText           string  // mijoz gapining bölagi
	RobotText          string  // robot gapining bölagi
	Interrupted        bool    // mijoz gapni böldi: yuborilmagan ovoz taşlanadi
	GenerationComplete bool    // gap töliq tayyor (ovozi hali eşittirilmagan bölişi mumkin)
	TurnComplete       bool
	ToolCalls          []ToolCall
	CanceledTools      []string // mijoz böldi: javobi kerak emas
	Usage              *LiveUsage
	GoAway             bool // server ulanişni yaqinda yopadi
}

// LiveSession - bitta qönğiroqning suhbati. Read bitta goroutine'dan; Send* lar bir vaqtda çaqirilişi mumkin.
type LiveSession interface {
	Read(ctx context.Context) (*LiveEvent, error)
	SendAudio(ctx context.Context, pcm16k []int16) error
	SendText(ctx context.Context, text string) error
	SendToolResult(ctx context.Context, id, name string, result any) error
	Close()
}

// DialLive - ulanadi, sozlamani yuboradi va tasdiqni kutadi. Xato - *Error; kalit xato matnida körinmaydi.
func DialLive(ctx context.Context, cfg LiveConfig) (LiveSession, error) {
	key := Config{APIKey: cfg.APIKey}.ResolvedKey()
	if key == "" {
		return nil, &Error{Kind: "auth", Message: "ovozli suhbat kaliti kiritilmagan"}
	}
	if cfg.Model == "" {
		cfg.Model = DefaultLiveModel
	}
	if cfg.Voice == "" {
		cfg.Voice = DefaultLiveVoice
	}
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = liveBase
	}
	ctx, cancel := context.WithTimeout(ctx, liveConnect)
	defer cancel()
	langs := []string{cfg.Language}
	if cfg.Language != "" {
		langs = append(langs, "")
	}
	var err error
	for _, lang := range langs {
		var s *geminiLive
		if s, err = dialGeminiLive(ctx, base, key, geminiSetup(cfg, lang)); err == nil {
			return s, nil
		}
		// Nutq kodi qöllanmasa server 1007 bilan yopadi: özbekça kod rad etilsa ham suhbat işlaydi.
		if ce := (*ws.CloseError)(nil); !errors.As(err, &ce) || ce.Code != ws.CodeBadPayload {
			break
		}
	}
	return nil, liveError(err, key)
}

func geminiSetup(cfg LiveConfig, lang string) map[string]any {
	type obj = map[string]any
	speech := obj{"voiceConfig": obj{"prebuiltVoiceConfig": obj{"voiceName": cfg.Voice}}}
	if lang != "" {
		speech["languageCode"] = lang
	}
	s := obj{
		"model":                    "models/" + cfg.Model,
		"generationConfig":         obj{"responseModalities": []string{"AUDIO"}, "speechConfig": speech},
		"systemInstruction":        obj{"parts": []obj{{"text": cfg.System}}},
		"realtimeInputConfig":      obj{"automaticActivityDetection": obj{"prefixPaddingMs": 100, "silenceDurationMs": 600}},
		"inputAudioTranscription":  obj{},
		"outputAudioTranscription": obj{},
	}
	var decl []obj
	for _, t := range cfg.Tools {
		decl = append(decl, obj{"name": t.Name, "description": t.Description, "parameters": t.Schema, "behavior": "BLOCKING"})
	}
	if len(decl) > 0 {
		s["tools"] = []obj{{"functionDeclarations": decl}}
	}
	return obj{"setup": s}
}

type geminiLive struct {
	c    *ws.Conn
	key  string
	once sync.Once
}

func dialGeminiLive(ctx context.Context, base, key string, setup any) (*geminiLive, error) {
	c, err := ws.Dial(ctx, base+livePath+"?key="+url.QueryEscape(key), http.Header{})
	if err != nil {
		return nil, err
	}
	g := &geminiLive{c: c, key: key}
	if err = g.send(ctx, setup); err == nil {
		for err == nil {
			var m *liveMessage
			if m, err = g.read(ctx); err == nil && m.SetupComplete != nil {
				return g, nil
			}
		}
	}
	c.CloseNow()
	return nil, err
}

// liveError - sabab turi bilan; matnda kalit va manzil yöq (kalit ulaniş manzilida turadi).
func liveError(err error, key string) error {
	if e := (*Error)(nil); errors.As(err, &e) {
		return e
	}
	text := err.Error()
	if key != "" {
		text = strings.ReplaceAll(strings.ReplaceAll(text, url.QueryEscape(key), "***"), key, "***")
	}
	low := strings.ToLower(text)
	has := func(xs ...string) bool {
		for _, x := range xs {
			if strings.Contains(low, x) {
				return true
			}
		}
		return false
	}
	code := 0
	if se := (*ws.StatusError)(nil); errors.As(err, &se) {
		code = se.Code
	}
	ce := (*ws.CloseError)(nil)
	closed := errors.As(err, &ce)
	switch {
	case code == 401 || code == 403 || has("api key", "permission", "unauthenticated"):
		return &Error{Kind: "auth", Message: "ovozli suhbat kaliti qabul qilinmadi: " + text}
	case code == 429 || has("quota", "exhausted", "billing"):
		return &Error{Kind: "rate_limit", Message: "ovozli suhbat limiti tugagan: " + text}
	case code >= 500:
		return &Error{Kind: "unavailable", Message: fmt.Sprintf("ovozli suhbat xizmati vaqtinça işlamayapti (%d)", code)}
	case code != 0 || closed && (ce.Code == ws.CodeBadPayload || ce.Code == 1008):
		return &Error{Kind: "bad_request", Message: "ovozli suhbat sörovi qabul qilinmadi: " + text}
	}
	return &Error{Kind: "network", Message: "ovozli suhbat xizmati bilan aloqa yöq: " + text}
}

type liveModal struct {
	Modality   string `json:"modality"`
	TokenCount int64  `json:"tokenCount"`
}

func textTokens(d []liveModal) (n int64) {
	for _, m := range d {
		if m.Modality == "TEXT" {
			n += m.TokenCount
		}
	}
	return n
}

type liveText struct {
	Text string `json:"text"`
}

type liveMessage struct {
	SetupComplete *struct{} `json:"setupComplete"`
	ServerContent *struct {
		ModelTurn *struct {
			Parts []struct {
				InlineData *struct {
					Data string `json:"data"`
				} `json:"inlineData"`
			} `json:"parts"`
		} `json:"modelTurn"`
		Interrupted         bool      `json:"interrupted"`
		GenerationComplete  bool      `json:"generationComplete"`
		TurnComplete        bool      `json:"turnComplete"`
		InputTranscription  *liveText `json:"inputTranscription"`
		OutputTranscription *liveText `json:"outputTranscription"`
	} `json:"serverContent"`
	ToolCall *struct {
		FunctionCalls []struct {
			ID   string          `json:"id"`
			Name string          `json:"name"`
			Args json.RawMessage `json:"args"`
		} `json:"functionCalls"`
	} `json:"toolCall"`
	ToolCallCancellation *struct {
		IDs []string `json:"ids"`
	} `json:"toolCallCancellation"`
	GoAway *struct{} `json:"goAway"`
	Usage  *struct {
		Prompt   int64       `json:"promptTokenCount"`
		Response int64       `json:"responseTokenCount"`
		Tool     int64       `json:"toolUsePromptTokenCount"`
		Thoughts int64       `json:"thoughtsTokenCount"`
		In       []liveModal `json:"promptTokensDetails"`
		Out      []liveModal `json:"responseTokensDetails"`
	} `json:"usageMetadata"`
}

func (m *liveMessage) event() *LiveEvent {
	e := &LiveEvent{GoAway: m.GoAway != nil}
	if c := m.ServerContent; c != nil {
		e.Interrupted, e.GenerationComplete, e.TurnComplete = c.Interrupted, c.GenerationComplete, c.TurnComplete
		if c.ModelTurn != nil {
			for _, p := range c.ModelTurn.Parts {
				if p.InlineData != nil {
					e.Audio = append(e.Audio, decodePCM(p.InlineData.Data)...)
				}
			}
		}
		if c.InputTranscription != nil {
			e.UserText = c.InputTranscription.Text
		}
		if c.OutputTranscription != nil {
			e.RobotText = c.OutputTranscription.Text
		}
	}
	if m.ToolCall != nil {
		for _, f := range m.ToolCall.FunctionCalls {
			e.ToolCalls = append(e.ToolCalls, ToolCall{ID: f.ID, Name: f.Name, Args: f.Args})
		}
	}
	if m.ToolCallCancellation != nil {
		e.CanceledTools = m.ToolCallCancellation.IDs
	}
	if u := m.Usage; u != nil {
		ti, to := min(textTokens(u.In), u.Prompt), min(textTokens(u.Out), u.Response)
		e.Usage = &LiveUsage{TextIn: ti, AudioIn: max(0, u.Prompt-ti) + u.Tool, TextOut: to, AudioOut: max(0, u.Response-to) + u.Thoughts}
	}
	return e
}

func decodePCM(s string) []int16 {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil
	}
	out := make([]int16, len(b)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	return out
}

func (g *geminiLive) read(ctx context.Context) (*liveMessage, error) {
	_, b, err := g.c.Read(ctx)
	if err != nil {
		return nil, err
	}
	m := &liveMessage{}
	return m, json.Unmarshal(b, m)
}

func (g *geminiLive) send(ctx context.Context, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return g.c.Write(ctx, true, b)
}

func (g *geminiLive) Read(ctx context.Context) (*LiveEvent, error) {
	m, err := g.read(ctx)
	if err != nil {
		return nil, liveError(err, g.key)
	}
	return m.event(), nil
}

func (g *geminiLive) out(ctx context.Context, v any) error {
	if err := g.send(ctx, v); err != nil {
		return liveError(err, g.key)
	}
	return nil
}

func (g *geminiLive) SendAudio(ctx context.Context, pcm []int16) error {
	b := make([]byte, 2*len(pcm))
	for i, s := range pcm {
		binary.LittleEndian.PutUint16(b[2*i:], uint16(s))
	}
	return g.out(ctx, map[string]any{"realtimeInput": map[string]any{"audio": map[string]any{"data": base64.StdEncoding.EncodeToString(b), "mimeType": "audio/pcm;rate=16000"}}})
}

func (g *geminiLive) SendText(ctx context.Context, t string) error {
	return g.out(ctx, map[string]any{"realtimeInput": map[string]any{"text": t}})
}

func (g *geminiLive) SendToolResult(ctx context.Context, id, name string, result any) error {
	return g.out(ctx, map[string]any{"toolResponse": map[string]any{"functionResponses": []any{map[string]any{"id": id, "name": name, "response": result}}}})
}

func (g *geminiLive) Close() { g.once.Do(func() { g.c.Close(ws.CodeNormal, "") }) }
