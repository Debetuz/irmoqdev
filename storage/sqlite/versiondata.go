package sqlite

import (
	"bytes"
	"compress/flate"
	"fmt"
	"io"
	"sync"
)

// Versiya maʼlumoti (sys_object_versions.data) siqib saqlanadi (loyiha qarori, 2027-01-02): bu jadval bazaning eng katta qismi edi.
// Ustunda ikki şakl uçraydi: JSON matn ("{" bilan boşlanadi, format 4 va undan oldingi yozuvlar) yoki versionDeflate baytidan keyin
// deflate oqimi. PostgreSQL uzun matnni özi siqadi (TOAST), u yerda şakl özgarmagan.
const versionDeflate = 1

var versionWriters = sync.Pool{New: func() any {
	w, _ := flate.NewWriter(io.Discard, flate.DefaultCompression) // daraja töğri - xato bölmaydi
	return w
}}

// packVersion - ustunga yoziladigan qiymat: siqilgani kiçik bölmasa matnning özi.
func packVersion(data []byte) any {
	var b bytes.Buffer
	b.WriteByte(versionDeflate)
	w := versionWriters.Get().(*flate.Writer)
	defer versionWriters.Put(w)
	w.Reset(&b)
	if _, err := w.Write(data); err != nil || w.Close() != nil || b.Len() >= len(data) {
		return string(data)
	}
	return b.Bytes()
}

// unpackVersion - ustundagi qiymatdan JSON.
func unpackVersion(raw []byte) ([]byte, error) {
	if len(raw) == 0 || raw[0] != versionDeflate {
		return raw, nil
	}
	data, err := io.ReadAll(flate.NewReader(bytes.NewReader(raw[1:])))
	if err != nil {
		return nil, fmt.Errorf("sqlite: versiya maʼlumoti oçilmadi: %w", err)
	}
	return data, nil
}
