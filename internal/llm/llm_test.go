package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func echoTool(calls *[]string) Tool {
	return Tool{Name: "lookup", Description: "test", Schema: map[string]any{"type": "object",
		"properties": map[string]any{"q": map[string]any{"type": "string"}}, "required": []string{"q"}},
		Run: func(_ context.Context, in json.RawMessage) (string, error) {
			var a struct {
				Q string `json:"q"`
			}
			_ = json.Unmarshal(in, &a)
			*calls = append(*calls, a.Q)
			if a.Q == "xato" {
				return "", errors.New("noto'g'ri so'rov")
			}
			return "natija:" + a.Q, nil
		}}
}

func TestConfig_Validate(t *testing.T) {
	ok := Config{Protocol: ProtocolAnthropic, Model: "claude-opus-5-5"}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Config{
		{Protocol: "x", Model: "m"}, {Protocol: ProtocolAnthropic}, {Protocol: ProtocolOpenAI, Model: "m"},
		{Protocol: ProtocolOpenAI, Model: "m", BaseURL: "ftp://x"},
	} {
		if bad.Validate() == nil {
			t.Errorf("rad etilishi kerak edi: %+v", bad)
		}
	}
	t.Setenv("IRMOQ_TEST_KEY", "sirli")
	if k := (Config{APIKey: "${env:IRMOQ_TEST_KEY}"}).ResolvedKey(); k != "sirli" {
		t.Errorf("env kalit: %q", k)
	}
}

// OpenAI-mos protokol: asbob chaqiruvi -> natija -> yakuniy javob; xato natija modelga qaytadi.
func TestOpenAI_ToolLoop(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer k" {
			http.Error(w, `{"error":{"message":"yo'q"}}`, 401)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var b map[string]any
		_ = json.Unmarshal(raw, &b)
		bodies = append(bodies, b)
		switch len(bodies) {
		case 1:
			io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":null,"tool_calls":[
				{"id":"c1","type":"function","function":{"name":"lookup","arguments":"{\"q\":\"xato\"}"}},
				{"id":"c2","type":"function","function":{"name":"lookup","arguments":"{\"q\":\"olma\"}"}}]},"finish_reason":"tool_calls"}],
				"usage":{"prompt_tokens":10,"completion_tokens":5}}`)
		default:
			io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"Javob: olma"},"finish_reason":"stop"}],"usage":{"prompt_tokens":20,"completion_tokens":7}}`)
		}
	}))
	defer srv.Close()
	c, err := New(Config{Protocol: ProtocolOpenAI, BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	res, err := c.Run(context.Background(), Request{System: "tizim", Messages: []Message{{Role: "user", Text: "salom"}}, Tools: []Tool{echoTool(&calls)}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Javob: olma" || len(res.Steps) != 2 || res.Steps[0].Error == "" || res.Steps[1].Output != "natija:olma" {
		t.Fatalf("natija: %+v", res)
	}
	if res.InputTokens != 30 || res.OutputTokens != 12 || strings.Join(calls, ",") != "xato,olma" {
		t.Fatalf("hisob: %+v %v", res, calls)
	}
	// Ikkinchi so'rovda tarix: system, user, assistant(tool_calls), tool, tool.
	msgs := bodies[1]["messages"].([]any)
	if len(msgs) != 5 || msgs[3].(map[string]any)["role"] != "tool" || msgs[3].(map[string]any)["tool_call_id"] != "c1" {
		t.Fatalf("tarix: %v", msgs)
	}
}

func TestOpenAI_ErrorsAndStepLimit(t *testing.T) {
	status := 401
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != 200 {
			w.Header().Set("Retry-After-Ms", "1") // 429 va 500 takrorlanadi (retry_test.go)
			w.WriteHeader(status)
			io.WriteString(w, `{"error":{"message":"sk-maxfiy kalit xato"}}`)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"","tool_calls":[{"id":"c","type":"function","function":{"name":"lookup","arguments":"{\"q\":\"a\"}"}}]},"finish_reason":"tool_calls"}]}`)
	}))
	defer srv.Close()
	c, _ := New(Config{Protocol: ProtocolOpenAI, BaseURL: srv.URL, Model: "m"})
	req := Request{Messages: []Message{{Role: "user", Text: "s"}}}
	var le *Error
	for code, kind := range map[int]string{401: "auth", 429: "rate_limit", 500: "unavailable", 404: "bad_request"} {
		status = code
		_, err := c.Run(context.Background(), req)
		if !errors.As(err, &le) || le.Kind != kind {
			t.Errorf("%d: %v", code, err)
		}
	}
	status = 401
	if _, err := c.Run(context.Background(), req); err == nil || strings.Contains(err.Error(), "sk-maxfiy") {
		t.Errorf("401 xabarida provayder matni bo'lmasligi kerak: %v", err)
	}
	// Model to'xtovsiz asbob chaqirsa - qadam chegarasida to'xtaydi.
	status = 200
	var calls []string
	req.Tools, req.MaxSteps = []Tool{echoTool(&calls)}, 3
	res, err := c.Run(context.Background(), req)
	if err != nil || !res.Truncated || len(calls) != 2 {
		t.Fatalf("qadam chegarasi: %v %+v %v", err, res, calls)
	}
	// Tarix foydalanuvchi xabari bilan tugashi shart.
	if _, err := c.Run(context.Background(), Request{Messages: []Message{{Role: "assistant", Text: "x"}}}); err == nil {
		t.Error("noto'g'ri tarix rad etilishi kerak")
	}
}

// Anthropic protokoli (rasmiy SDK) - soxta server bilan: tool_use -> tool_result -> end_turn.
func TestAnthropic_ToolLoop(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// SDK kalitni API versiyasiga qarab X-Api-Key yoki Authorization: Bearer bilan yuboradi.
		if !strings.HasSuffix(r.URL.Path, "/v1/messages") || (r.Header.Get("X-Api-Key") != "k" && r.Header.Get("Authorization") != "Bearer k") {
			w.WriteHeader(401)
			io.WriteString(w, `{"type":"error","error":{"type":"authentication_error","message":"yo'q"}}`)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var b map[string]any
		_ = json.Unmarshal(raw, &b)
		bodies = append(bodies, b)
		w.Header().Set("Content-Type", "application/json")
		if len(bodies) == 1 {
			io.WriteString(w, `{"id":"m1","type":"message","role":"assistant","model":"x","content":[
				{"type":"text","text":"Qarayman."},{"type":"tool_use","id":"t1","name":"lookup","input":{"q":"olma"}}],
				"stop_reason":"tool_use","usage":{"input_tokens":11,"output_tokens":4}}`)
			return
		}
		io.WriteString(w, `{"id":"m2","type":"message","role":"assistant","model":"x","content":[{"type":"text","text":"Javob: olma"}],
			"stop_reason":"end_turn","usage":{"input_tokens":21,"output_tokens":6}}`)
	}))
	defer srv.Close()
	c, err := New(Config{Protocol: ProtocolAnthropic, BaseURL: srv.URL, APIKey: "k", Model: "claude-opus-5-5"})
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	res, err := c.Run(context.Background(), Request{System: "tizim", Messages: []Message{{Role: "user", Text: "salom"}}, Tools: []Tool{echoTool(&calls)}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Javob: olma" || len(res.Steps) != 1 || res.Steps[0].Output != "natija:olma" || res.InputTokens != 32 || res.OutputTokens != 10 {
		t.Fatalf("natija: %+v", res)
	}
	// Birinchi so'rov: model, system, tools (input_schema), max_tokens.
	b := bodies[0]
	tool := b["tools"].([]any)[0].(map[string]any)
	if b["model"] != "claude-opus-5-5" || b["max_tokens"] == nil || tool["name"] != "lookup" || tool["input_schema"].(map[string]any)["properties"] == nil {
		t.Fatalf("so'rov: %v", b)
	}
	// O'zga manzilda zaxira (fallbacks) parametri yuborilmaydi.
	if _, has := b["fallbacks"]; has {
		t.Error("o'zga manzilda fallbacks yuborilmasligi kerak")
	}
	// Ikkinchi so'rov: user, assistant (tool_use), user (tool_result).
	msgs := bodies[1]["messages"].([]any)
	last := msgs[len(msgs)-1].(map[string]any)["content"].([]any)[0].(map[string]any)
	if len(msgs) != 3 || last["type"] != "tool_result" || last["tool_use_id"] != "t1" {
		t.Fatalf("tarix: %v", msgs)
	}
	// Noto'g'ri kalit - "auth".
	bad, _ := New(Config{Protocol: ProtocolAnthropic, BaseURL: srv.URL, APIKey: "boshqa", Model: "claude-opus-5-5"})
	var le *Error
	if _, err := bad.Run(context.Background(), Request{Messages: []Message{{Role: "user", Text: "s"}}}); !errors.As(err, &le) || le.Kind != "auth" {
		t.Fatalf("auth xatosi kutilgan edi: %v", err)
	}
}
