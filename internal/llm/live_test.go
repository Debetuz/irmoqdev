package llm_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/llm"
	"github.com/Debetuz/irmoqdev/internal/llm/livetest"
)

const liveKey = "maxfiy+kalit/1"

func TestLiveSession(t *testing.T) {
	f := livetest.New(t)
	f.NoLang = true // özbekça nutq kodi rad etiladi - kodsiz qayta ulanadi
	ctx := context.Background()
	g, err := llm.DialLive(ctx, llm.LiveConfig{APIKey: liveKey, Language: "uz-UZ", System: "Salom", BaseURL: f.WS(),
		Tools: []llm.Tool{{Name: "Find", Description: "Topiş", Schema: map[string]any{"type": "object"}}}})
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	s := f.Accept(t)
	setups := f.Setups()
	if len(setups) != 2 {
		t.Fatalf("ulanişlar: %d", len(setups))
	}
	b, _ := json.Marshal(setups[1])
	for _, want := range []string{`"models/gemini-live-1"`, `"Kore"`, `"Salom"`, `"Find"`, `"inputAudioTranscription"`, `"outputAudioTranscription"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("sozlamada %s yöq: %s", want, b)
		}
	}
	if err := g.SendAudio(ctx, []int16{1, -2, 300}); err != nil {
		t.Fatal(err)
	}
	g.SendText(ctx, "boşla")
	if m := s.Next(t); m["realtimeInput"].(map[string]any)["text"] != "boşla" {
		t.Errorf("matn: %v", m)
	}
	if h := s.Heard(); !reflect.DeepEqual(h, []int16{1, -2, 300}) {
		t.Errorf("ovoz: %v", h)
	}
	read := func() *llm.LiveEvent {
		t.Helper()
		e, err := g.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	s.Say("Assalomu alaykum", []int16{5, -6})
	if e := read(); !reflect.DeepEqual(e.Audio, []int16{5, -6}) {
		t.Errorf("robot ovozi: %v", e.Audio)
	}
	if e := read(); e.RobotText != "Assalomu alaykum" {
		t.Errorf("robot matni: %+v", e)
	}
	s.Hear("salom")
	if e := read(); e.UserText != "salom" {
		t.Errorf("mijoz matni: %+v", e)
	}
	s.Done()
	if e := read(); !e.GenerationComplete || e.TurnComplete {
		t.Errorf("gap tayyor: %+v", e)
	}
	if e := read(); !e.TurnComplete {
		t.Errorf("gap tugadi: %+v", e)
	}
	s.Interrupt()
	if e := read(); !e.Interrupted {
		t.Errorf("bölindi: %+v", e)
	}
	s.Usage(100, 20, 50, 5)
	if e := read(); e.Usage == nil || *e.Usage != (llm.LiveUsage{AudioIn: 100, TextIn: 20, AudioOut: 50, TextOut: 5}) {
		t.Errorf("hisob: %+v", e.Usage)
	}
	// Turi aytilmagan token - ovoz (qimmatroq).
	s.Send(map[string]any{"usageMetadata": map[string]any{"promptTokenCount": 7, "responseTokenCount": 3, "thoughtsTokenCount": 2, "toolUsePromptTokenCount": 1}})
	if e := read(); *e.Usage != (llm.LiveUsage{AudioIn: 8, AudioOut: 5}) {
		t.Errorf("turi yöq hisob: %+v", e.Usage)
	}
	id := s.Ask("Find", map[string]any{"q": "g'işt"})
	e := read()
	if len(e.ToolCalls) != 1 || e.ToolCalls[0].ID != id || e.ToolCalls[0].Name != "Find" || !strings.Contains(string(e.ToolCalls[0].Args), "g'işt") {
		t.Fatalf("asbob: %+v", e.ToolCalls)
	}
	g.SendToolResult(ctx, id, "Find", map[string]any{"ok": true})
	r := s.Next(t)["toolResponse"].(map[string]any)["functionResponses"].([]any)[0].(map[string]any)
	if r["id"] != id || r["response"].(map[string]any)["ok"] != true {
		t.Errorf("asbob javobi: %v", r)
	}
	s.Send(map[string]any{"toolCallCancellation": map[string]any{"ids": []string{"x"}}})
	if e := read(); !reflect.DeepEqual(e.CanceledTools, []string{"x"}) {
		t.Errorf("bekor: %+v", e)
	}
	s.Send(map[string]any{"goAway": map[string]any{"timeLeft": "5s"}})
	if e := read(); !e.GoAway {
		t.Errorf("goAway: %+v", e)
	}
	g.Close()
	s.Closed(t)
}

func TestLiveErrors(t *testing.T) {
	ctx := context.Background()
	check := func(cfg llm.LiveConfig, kind string) {
		t.Helper()
		_, err := llm.DialLive(ctx, cfg)
		var e *llm.Error
		if !errors.As(err, &e) || e.Kind != kind {
			t.Fatalf("%q kutilgan edi: %v", kind, err)
		}
		if strings.Contains(err.Error(), liveKey) || strings.Contains(err.Error(), "maxfiy%2Bkalit") {
			t.Errorf("kalit xato matnida: %v", err)
		}
	}
	check(llm.LiveConfig{}, "auth")
	f := livetest.New(t)
	for code, kind := range map[int]string{403: "auth", 429: "rate_limit", 503: "unavailable", 404: "bad_request"} {
		f.Status = code
		check(llm.LiveConfig{APIKey: liveKey, BaseURL: f.WS()}, kind)
	}
	f.Status = 0
	f.Close()
	check(llm.LiveConfig{APIKey: liveKey, BaseURL: f.WS()}, "network")
}
