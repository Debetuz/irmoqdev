package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Qayta uriniş (O214, 2027-01-02). Provayder serveri bir necha soniya band bölsa yoki aloqa bir lahza uzilsa, sörov özi
// takrorlanadi: ilgari foydalanuvçi darhol "keyinroq urinib köring" xabarini olardi, agent tsiklining oldingi
// qadamlari (pullik tokenlar) ham yöqolardi. Anthropic'da buni SDK'ning özi qiladi, şuning uçun bu yerda faqat Gemini va OpenAI-mos
// protokol. Takrorlanadigani bitta HTTP sörov, butun tsikl emas: bajarilgan asbob ikkinçi marta çaqirilmaydi.

const (
	retryMax     = 2                // birinçi sörovdan keyin yana neça marta
	retryBase    = time.Second      // birinçi kutiş; keyingisi ikki barobar uzun
	retryMaxWait = 10 * time.Second // server bundan uzoq kutişni sörasa, kutilmaydi: foydalanuvçi sababini darhol bilsin
	retryWindow  = 30 * time.Second // şuncha vaqt ötgan bölsa, yangi uriniş yöq: 3 daqiqalik muddat uç barobar çözilmasin
)

// httpReply - provayder javobi (holat kodi xato bölsa ham tanasi bilan).
type httpReply struct {
	status int
	header http.Header
	body   []byte
}

// postJSON - JSON sörovni yuboradi, ötkinçi xatoda takrorlaydi. Xato - faqat aloqa bölmaganda yoki sörovni tuzib bölmaganda;
// xato holat kodini çaqiruvçi tarjima qiladi.
func postJSON(ctx context.Context, client *http.Client, url string, headers map[string]string, body any) (*httpReply, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return nil, &Error{Kind: "bad_request", Message: "base_url noto'g'ri: " + err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	started := time.Now()
	for attempt := 0; ; attempt++ {
		reply, err := postOnce(client, req, raw)
		if errors.Is(err, context.Canceled) {
			return nil, err
		}
		wait, again := retryDelay(reply, attempt, started, time.Now())
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= wait {
			again = false // umumiy muddat kutişga yetmaydi: "muddat tugadi" emas, asl sabab aytiladi
		}
		if !again {
			return reply, err
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			if errors.Is(ctx.Err(), context.Canceled) {
				return nil, ctx.Err()
			}
			return reply, err
		case <-timer.C:
		}
	}
}

func postOnce(client *http.Client, req *http.Request, raw []byte) (*httpReply, error) {
	r := req.Clone(req.Context())
	r.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(raw)), nil } // 307/308 da tana qayta yuboriladi
	r.Body, _ = r.GetBody()
	r.ContentLength = int64(len(raw))
	resp, err := client.Do(r)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, err
		}
		return nil, &Error{Kind: "network", Message: "SI xizmatiga ulanib bo'lmadi (manzil yoki internetni tekshiring)"}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, err
		}
		return nil, &Error{Kind: "network", Message: "SI xizmati javobini o'qib bo'lmadi"}
	}
	return &httpReply{status: resp.StatusCode, header: resp.Header, body: data}, nil
}

// retryDelay - yana urinişdan oldin qança kutiladi; false - takrorlaş foydasiz. reply nil - aloqa uzilgan (javob yöq).
func retryDelay(reply *httpReply, attempt int, started, now time.Time) (time.Duration, bool) {
	if attempt >= retryMax || now.Sub(started) > retryWindow {
		return 0, false
	}
	// Mijozlar bir vaqtda qayta urilib, serverni yana band qilmasin: kutiş 25% gaça qisqaradi.
	wait := retryBase << attempt
	wait -= rand.N(wait / 4)
	if reply == nil {
		return wait, true
	}
	if reply.status/100 == 2 {
		return 0, false
	}
	switch reply.header.Get("X-Should-Retry") { // OpenAI öz javobida ayta oladi
	case "true":
	case "false":
		return 0, false
	default:
		switch {
		case reply.status == http.StatusRequestTimeout, reply.status == http.StatusConflict, reply.status == http.StatusTooManyRequests,
			reply.status >= 500:
		default:
			return 0, false
		}
	}
	asked, known, exhausted := retryHint(reply, now)
	if exhausted || asked > retryMaxWait {
		return 0, false
	}
	if known {
		return asked, true
	}
	return wait, true
}

// retryHint - server özi aytgan kutiş vaqti (sarlavhada yoki Gemini kabi tanada) va limit butunlay tugaganmi. Gemini kunlik
// limit tugaganda ham "31 soniyadan keyin urin" deydi, şuning uçun limit nomi (quotaId) ham qaraladi.
func retryHint(reply *httpReply, now time.Time) (wait time.Duration, known, exhausted bool) {
	var b struct {
		Error struct {
			Code    any    `json:"code"` // OpenAI - matn, Gemini - son
			Type    string `json:"type"`
			Details []struct {
				RetryDelay string `json:"retryDelay"`
				Violations []struct {
					QuotaID string `json:"quotaId"`
				} `json:"violations"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(reply.body, &b) // boşqa şakl (lokal model, proksi) - maʼlumot yöq, sarlavha yetadi
	code, _ := b.Error.Code.(string)
	if b.Error.Type == "insufficient_quota" || code == "insufficient_quota" || code == "credit_balance_exhausted" ||
		strings.HasSuffix(code, "_spend_limit_exceeded") || strings.HasSuffix(code, "_usage_limit_exceeded") {
		return 0, false, true
	}
	for _, d := range b.Error.Details {
		for _, v := range d.Violations {
			if strings.Contains(v.QuotaID, "PerDay") {
				return 0, false, true
			}
		}
		if v, err := time.ParseDuration(d.RetryDelay); err == nil && v >= 0 {
			wait, known = v, true
		}
	}
	if v, ok := headerSeconds(reply.header.Get("Retry-After-Ms"), time.Millisecond); ok {
		return v, true, false
	}
	after := reply.header.Get("Retry-After")
	if v, ok := headerSeconds(after, time.Second); ok {
		return v, true, false
	}
	if at, err := http.ParseTime(after); err == nil {
		return max(0, at.Sub(now)), true, false
	}
	return wait, known, false
}

// headerSeconds - sarlavhadagi son (manfiy va tuşunarsizi hisobga olinmaydi, juda kattasi bir soatga tenglaştiriladi).
func headerSeconds(s string, unit time.Duration) (time.Duration, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || !(v >= 0) { // NaN ham
		return 0, false
	}
	return time.Duration(min(v, float64(time.Hour/unit)) * float64(unit)), true
}
