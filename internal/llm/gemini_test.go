package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Gemini (2026-12-08): asbob chaqiruvi -> functionResponse -> javob; model qismlari (fikrlash imzosi)
// o'zgarishsiz qaytariladi; kalit sarlavhada; ilovalar inlineData.
func TestGemini_ToolLoopAndAttachments(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1beta/models/gemini-x:generateContent" || r.Header.Get("x-goog-api-key") != "k" || r.URL.RawQuery != "" {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":{"message":"kalit"}}`))
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var b map[string]any
		_ = json.Unmarshal(raw, &b)
		bodies = append(bodies, b)
		w.Header().Set("Content-Type", "application/json")
		if len(bodies) == 1 {
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"role":"model","parts":[{"text":"o'ylayman","thought":true},{"functionCall":{"name":"lookup","args":{"q":"narx"}},"thoughtSignature":"SIG1"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":3,"thoughtsTokenCount":50}}`))
			return
		}
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"role":"model","parts":[{"text":"Javob: natija"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":20,"candidatesTokenCount":4}}`))
	}))
	defer srv.Close()
	c, err := New(Config{Protocol: ProtocolGemini, BaseURL: srv.URL, Model: "gemini-x", APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	res, err := c.Run(context.Background(), Request{System: "tizim", Tools: []Tool{echoTool(&calls)},
		Messages: []Message{{Role: "user", Text: "savol", Attachments: []Attachment{{Name: "a.ogg", MIME: "audio/ogg", Data: []byte("OGG")}}}}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Javob: natija" || len(calls) != 1 || calls[0] != "narx" || res.InputTokens != 30 || res.OutputTokens != 57 || len(res.Steps) != 1 {
		t.Fatalf("natija: %+v %v", res, calls)
	}
	first, _ := json.Marshal(bodies[0])
	if !strings.Contains(string(first), `"inlineData":{"data":"T0dH","mimeType":"audio/ogg"}`) || !strings.Contains(string(first), `"systemInstruction"`) ||
		!strings.Contains(string(first), `"parametersJsonSchema"`) {
		t.Fatalf("1-so'rov: %s", first)
	}
	second, _ := json.Marshal(bodies[1])
	if !strings.Contains(string(second), `"thoughtSignature":"SIG1"`) || !strings.Contains(string(second), `"functionResponse":{"name":"lookup","response":{"content":"natija:narx"}}`) {
		t.Fatalf("2-so'rov: %s", second)
	}
	// Noto'g'ri kalit - auth xatosi; kalit matni xabarda yo'q.
	bad, _ := New(Config{Protocol: ProtocolGemini, BaseURL: srv.URL, Model: "gemini-x", APIKey: "yomon"})
	if _, err := bad.Run(context.Background(), Request{Messages: []Message{{Role: "user", Text: "x"}}}); err == nil || strings.Contains(err.Error(), "yomon") {
		t.Fatalf("auth: %v", err)
	}
}

// Ilovani qo'llamaydigan protokol aniq xato beradi.
func TestAttachments_Unsupported(t *testing.T) {
	c, _ := New(Config{Protocol: ProtocolOpenAI, BaseURL: "http://127.0.0.1:1/v1", Model: "m"})
	_, err := c.Run(context.Background(), Request{Messages: []Message{{Role: "user", Text: "x", Attachments: []Attachment{{Name: "v.ogg", MIME: "audio/ogg", Data: []byte("1")}}}}})
	if err == nil || !strings.Contains(err.Error(), "ilovasini qabul qilmaydi") {
		t.Fatalf("openai ogg: %v", err)
	}
	a, _ := New(Config{Protocol: ProtocolAnthropic, BaseURL: "http://127.0.0.1:1", Model: "m", APIKey: "k"})
	_, err = a.Run(context.Background(), Request{Messages: []Message{{Role: "user", Text: "x", Attachments: []Attachment{{Name: "v.ogg", MIME: "audio/ogg", Data: []byte("1")}}}}})
	if err == nil || !strings.Contains(err.Error(), "ilovasini qabul qilmaydi") {
		t.Fatalf("anthropic ogg: %v", err)
	}
}
