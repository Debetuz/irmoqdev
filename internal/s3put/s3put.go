// Package s3put - zaxira nusxani S3 (yoki S3 bilan mos: MinIO, Yandex Object Storage, Cloudflare R2 ...)
// omboriga yuklash (2026-12-07, B77). Tashqi kutubxonasiz: bitta PUT so'rovi, AWS Signature Version 4.
package s3put

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

// Config - ombor sozlamasi. Endpoint - masalan https://s3.amazonaws.com yoki https://storage.yandexcloud.net;
// PathStyle - manzil `endpoint/bucket/key` (MinIO va ko'p mos omborlar), aks holda `bucket.endpoint/key`.
type Config struct {
	Endpoint  string `json:"endpoint"`
	Region    string `json:"region"`
	Bucket    string `json:"bucket"`
	Prefix    string `json:"prefix"`
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key,omitempty"`
	PathStyle bool   `json:"path_style"`
}

// MaxObject - bitta PUT chegarasi (S3 talabi 5 GB).
const MaxObject = 5 << 30

// Validate - majburiy maydonlar.
func (c Config) Validate() error {
	u, err := url.Parse(c.Endpoint)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("S3: endpoint http(s) manzil bo'lishi kerak")
	}
	if c.Bucket == "" || c.AccessKey == "" || c.SecretKey == "" {
		return errors.New("S3: bucket, access_key va secret_key majburiy")
	}
	return nil
}

func (c Config) region() string {
	if c.Region == "" {
		return "us-east-1"
	}
	return c.Region
}

// objectURL - obyekt manzili (host va yo'l).
func (c Config) objectURL(key string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimRight(c.Endpoint, "/"))
	if err != nil {
		return nil, err
	}
	if c.PathStyle {
		u.Path = u.Path + "/" + c.Bucket + "/" + key
	} else {
		u.Host = c.Bucket + "." + u.Host
		u.Path = u.Path + "/" + key
	}
	return u, nil
}

// Key - obyekt nomi: prefiks + fayl nomi.
func (c Config) Key(name string) string {
	p := strings.Trim(c.Prefix, "/")
	if p == "" {
		return name
	}
	return p + "/" + name
}

// PutFile - faylni yuklaydi (SHA256 oldindan hisoblanadi, imzoga kiradi).
func PutFile(ctx context.Context, cl *http.Client, c Config, key, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if st.Size() > MaxObject {
		return fmt.Errorf("S3: fayl 5 GB dan katta (%d bayt) - bitta so'rov bilan yuklanmaydi", st.Size())
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return put(ctx, cl, c, key, f, st.Size(), hex.EncodeToString(h.Sum(nil)), time.Now().UTC())
}

// PutBytes - kichik obyekt (ulanishni tekshirish uchun).
func PutBytes(ctx context.Context, cl *http.Client, c Config, key string, data []byte) error {
	sum := sha256.Sum256(data)
	return put(ctx, cl, c, key, strings.NewReader(string(data)), int64(len(data)), hex.EncodeToString(sum[:]), time.Now().UTC())
}

func put(ctx context.Context, cl *http.Client, c Config, key string, body io.Reader, size int64, payloadHash string, now time.Time) error {
	if err := c.Validate(); err != nil {
		return err
	}
	u, err := c.objectURL(key)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, u.String(), body)
	if err != nil {
		return err
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", "application/octet-stream")
	SignV4(req, c.AccessKey, c.SecretKey, c.region(), "s3", payloadHash, now, []string{"content-type"})
	if cl == nil {
		cl = &http.Client{Timeout: 2 * time.Hour}
	}
	resp, err := cl.Do(req)
	if err != nil {
		return fmt.Errorf("S3: ulanib bo'lmadi: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("S3: %d %s", resp.StatusCode, s3Error(string(msg)))
	}
	return nil
}

// s3Error - XML javobdan Code va Message.
func s3Error(body string) string {
	pick := func(tag string) string {
		i := strings.Index(body, "<"+tag+">")
		j := strings.Index(body, "</"+tag+">")
		if i < 0 || j < i {
			return ""
		}
		return body[i+len(tag)+2 : j]
	}
	if code := pick("Code"); code != "" {
		return strings.TrimSpace(code + ": " + pick("Message"))
	}
	return strings.TrimSpace(body)
}

// SignV4 - so'rovga AWS Signature Version 4 sarlavhalarini qo'yadi. extra - imzoga kiradigan qo'shimcha
// sarlavhalar (kichik harfda; so'rovda mavjud bo'lsa).
func SignV4(req *http.Request, accessKey, secretKey, region, service, payloadHash string, now time.Time, extra []string) {
	amzDate := now.Format("20060102T150405Z")
	date := now.Format("20060102")
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	host := req.Host
	if host == "" {
		host = req.URL.Host
	}
	headers := map[string]string{"host": host, "x-amz-date": amzDate, "x-amz-content-sha256": payloadHash}
	for _, h := range extra {
		if v := req.Header.Get(h); v != "" {
			headers[strings.ToLower(h)] = strings.TrimSpace(v)
		}
	}
	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	var ch strings.Builder
	for _, k := range names {
		ch.WriteString(k + ":" + headers[k] + "\n")
	}
	signed := strings.Join(names, ";")
	canonical := strings.Join([]string{req.Method, encodePath(req.URL.EscapedPath()), canonicalQuery(req.URL.Query()), ch.String(), signed, payloadHash}, "\n")
	scope := date + "/" + region + "/" + service + "/aws4_request"
	sum := sha256.Sum256([]byte(canonical))
	toSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hex.EncodeToString(sum[:])
	k := hmacSHA([]byte("AWS4"+secretKey), date)
	k = hmacSHA(k, region)
	k = hmacSHA(k, service)
	k = hmacSHA(k, "aws4_request")
	sig := hex.EncodeToString(hmacSHA(k, toSign))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+accessKey+"/"+scope+",SignedHeaders="+signed+",Signature="+sig)
}

func hmacSHA(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}

// encodePath - har segment RFC 3986 bo'yicha (S3: qo'sh kodlash yo'q).
func encodePath(escaped string) string {
	p, err := url.PathUnescape(escaped)
	if err != nil {
		p = escaped
	}
	if p == "" {
		return "/"
	}
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = uriEncode(s)
	}
	return strings.Join(segs, "/")
}

func canonicalQuery(q url.Values) string {
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		vs := append([]string{}, q[k]...)
		sort.Strings(vs)
		for _, v := range vs {
			parts = append(parts, uriEncode(k)+"="+uriEncode(v))
		}
	}
	return strings.Join(parts, "&")
}

func uriEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
