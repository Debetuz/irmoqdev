package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
)

// Skriptdagi user_message(...) xabarlari (2026-12-07, P2): so'rov davomida istalgan joyda (before_write,
// o'tkazish, ishlov, on_change, forma buyrug'i) addUserMessages bilan yig'iladi va javobning
// `X-Irmoq-Messages` sarlavhasida (URL-kodlangan JSON massiv) qaytadi. UI api() yordamchisi ularni
// ko'rsatadi; REST mijozlar uchun o'tkazish va ishlov javobi tanasida ham `messages` bor.

type userMsgKey struct{}

const userMessagesHeader = "X-Irmoq-Messages"

// msgWriter — birinchi WriteHeader'da yig'ilgan xabarlarni sarlavhaga qo'yadi.
type msgWriter struct {
	http.ResponseWriter
	msgs   []string
	wrote  bool
	viewer *errorViewer // xato maʼlumoti kimga körsatiladi (errinfo.go)
}

func (w *msgWriter) WriteHeader(code int) {
	if !w.wrote {
		w.wrote = true
		if len(w.msgs) > 0 {
			if b, err := json.Marshal(fitMessages(w.msgs)); err == nil {
				w.Header().Set(userMessagesHeader, url.QueryEscape(string(b)))
			}
		}
	}
	w.ResponseWriter.WriteHeader(code)
}

// Bitta sörovda minglab yozuv özgaradi va har birining skripti xabar beradi: brauzer 256 KB dan uzun sarlavhali javobni
// butunlay rad etadi. Baytlar - kodlangan holda (kirill harfi - 6 bayt).
const (
	userMessagesMax   = 100
	userMessagesBytes = 64 << 10
)

// fitMessages - sarlavhaga sig'adigan boş qism; qolganlari soni oxirgi xabarda.
func fitMessages(msgs []string) []string {
	size := 0
	for i, m := range msgs {
		size += len(url.QueryEscape(m)) + 8
		if i < userMessagesMax && size <= userMessagesBytes {
			continue
		}
		out := slices.Clone(msgs[:i])
		if i == 0 { // bitta xabarning özi uzun
			r := []rune(m)
			out, i = append(out, string(r[:min(len(r), userMessagesBytes/12)])+"..."), 1
		}
		if i < len(msgs) {
			out = append(out, fmt.Sprintf("... (+%d)", len(msgs)-i))
		}
		return out
	}
	return msgs
}

func (w *msgWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *msgWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// withUserMessages — so'rovga xabar yig'uvchisini ulaydi.
func withUserMessages(w http.ResponseWriter, r *http.Request) (http.ResponseWriter, *http.Request) {
	if _, ok := r.Context().Value(userMsgKey{}).(*msgWriter); ok {
		return w, r
	}
	mw := &msgWriter{ResponseWriter: w}
	return mw, r.WithContext(context.WithValue(r.Context(), userMsgKey{}, mw))
}

// addUserMessages — skript xabarlarini joriy so'rov javobiga qo'shadi (yig'uvchi bo'lmasa - jim).
func addUserMessages(ctx context.Context, msgs []string) {
	if mw, ok := ctx.Value(userMsgKey{}).(*msgWriter); ok && !mw.wrote {
		mw.msgs = append(mw.msgs, msgs...)
	}
}
