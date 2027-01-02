package api

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// Interfeys fayllarining uzatilişi (T4, O169): siqilgan nusxa va ETag bir marta tayyorlanadi, özgarmagan faylga 304 qaytadi.
// Wi-Fi yoki uzoq serverda birinçi oçiliş ~1 MB örniga ~300 KB, keyingilari fayl matnisiz. API javoblari va jonli xabarlar
// oqimi (/api/v1/events) siqilmaydi: oqimdagi xabar bufer tölguniça kutib qolardi.

type asset struct {
	data, gz []byte
	etag     string
}

func newAsset(data []byte) *asset {
	sum := sha256.Sum256(data)
	a := &asset{data: data, etag: `W/"` + hex.EncodeToString(sum[:12]) + `"`} // W/: siqilgan va oddiy nusxaga bitta belgi
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	_, _ = zw.Write(data) // xotiraga yoziş xato bermaydi
	_ = zw.Close()
	a.gz = b.Bytes()
	return a
}

func (a *asset) serve(w http.ResponseWriter, r *http.Request, ctype string) {
	h := w.Header()
	h.Set("Cache-Control", "no-cache") // har safar söraladi: dastur yangilansa brauzer eski skriptda qolmaydi
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("ETag", a.etag)
	h.Add("Vary", "Accept-Encoding")
	if sameETag(r.Header.Get("If-None-Match"), a.etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	body := a.data
	if acceptsGzip(r.Header.Get("Accept-Encoding")) {
		body = a.gz
		h.Set("Content-Encoding", "gzip")
	}
	h.Set("Content-Type", ctype)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
}

func sameETag(header, etag string) bool {
	for _, t := range strings.Split(header, ",") {
		if t = strings.TrimSpace(t); t == "*" || t != "" && strings.TrimPrefix(t, "W/") == strings.TrimPrefix(etag, "W/") {
			return true
		}
	}
	return false
}

func acceptsGzip(header string) bool {
	for _, p := range strings.Split(header, ",") {
		name, q, _ := strings.Cut(p, ";")
		if strings.EqualFold(strings.TrimSpace(name), "gzip") {
			q = strings.ReplaceAll(strings.ToLower(q), " ", "")
			v, err := strconv.ParseFloat(strings.TrimPrefix(q, "q="), 64)
			return q == "" || err == nil && v > 0
		}
	}
	return false
}

var uiAssets sync.Map // fayl nomi -> *asset

// uiAsset - dastur içidagi fayl (api/ui): birinçi sörovda tayyorlanadi, dastur tugaguniça özgarmaydi.
func uiAsset(name string) (*asset, error) {
	if a, ok := uiAssets.Load(name); ok {
		return a.(*asset), nil
	}
	data, err := uiFiles.ReadFile("ui/" + name)
	if err != nil {
		return nil, err
	}
	a, _ := uiAssets.LoadOrStore(name, newAsset(data))
	return a.(*asset), nil
}
