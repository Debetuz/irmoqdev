package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
)

// internalCall — server ichidan foydalanuvchi nomidan API chaqiruvi (2026-12-08, IRMOQ 0.29).
//
// SI tayyorlagan va foydalanuvchi tasdiqlagan amal, Telegram boti buyrug'i - odatdagi HTTP marshruti orqali bajariladi:
// ruxsat (rol), qator cheklovi, yashirin maydonlar, before_write, tarix, jonli xabarlar va jurnal - brauzerdan
// bosilgandagi bilan bir xil. Kirish yoqilgan bo'lsa foydalanuvchi uchun qisqa muddatli ichki sessiya ochiladi va
// chaqiruvdan keyin darhol yopiladi; kirish o'chiq (ochiq rejim) bo'lsa - sessiyasiz.
func (s *Server) internalCall(ctx context.Context, user, method, path string, body any) (int, map[string]any, error) {
	s.internalOnce.Do(func() { s.internal = s.Routes() })
	var rb *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rb = bytes.NewReader(raw)
	} else {
		rb = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rb).WithContext(ctx)
	req.RemoteAddr = "127.0.0.1:0" // ichki chaqiruv - tarmoqdan emas (lanGuard)
	req.Host = "127.0.0.1"         // httptest standarti "example.com" - lanGuard uni tunnel deb hisoblardi
	req.Header.Set("Content-Type", "application/json")
	cfg, err := loadAuthConfig(s.authFile())
	if err != nil {
		return 0, nil, err
	}
	if cfg.enabled() {
		if user == "" {
			return 0, nil, fmt.Errorf("foydalanuvchi aniqlanmagan")
		}
		token, err := sessionManager.CreateSession(user, cfg.Users[user].stamp())
		if err != nil {
			return 0, nil, err
		}
		defer sessionManager.DeleteSession(token)
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	s.internal.ServeHTTP(rec, req)
	out := map[string]any{}
	if rec.Body.Len() > 0 {
		var v any
		if err := json.Unmarshal(rec.Body.Bytes(), &v); err == nil {
			if m, ok := v.(map[string]any); ok {
				out = m
			} else {
				out["result"] = v
			}
		}
	}
	return rec.Code, out, nil
}
