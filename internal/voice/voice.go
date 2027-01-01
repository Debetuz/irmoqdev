// Package voice - telefon ovozi (O148): G.711 kodeki, çastota almaştiriş va robot gapi navbati. Hamma joyda 16-bit mono PCM.
package voice

import (
	"math"
	"sync"
)

// Rate - telefon ovozi çastotasi, Frame - 20 ms dagi namunalar.
const (
	Rate  = 8000
	Frame = 160
)

// ULawDecode, ULawEncode - PCMU (RTP 0).
func ULawDecode(b byte) int16 {
	b = ^b
	t := (int(b&0x0F)<<3 + 0x84) << ((b & 0x70) >> 4)
	if b&0x80 != 0 {
		return int16(0x84 - t)
	}
	return int16(t - 0x84)
}

func ULawEncode(s int16) byte {
	v, sign := int(s), byte(0)
	if v < 0 {
		v, sign = -v, 0x80
	}
	v = min(v, 32635) + 0x84
	exp := 7
	for m := 0x4000; exp > 0 && v&m == 0; m >>= 1 {
		exp--
	}
	return ^(sign | byte(exp)<<4 | byte(v>>(exp+3))&0x0F)
}

// ALawDecode, ALawEncode - PCMA (RTP 8).
func ALawDecode(b byte) int16 {
	b ^= 0x55
	t := int(b&0x0F)<<4 + 8
	if seg := (b & 0x70) >> 4; seg > 0 {
		t = (t + 0x100) << (seg - 1)
	}
	if b&0x80 != 0 {
		return int16(t)
	}
	return int16(-t)
}

func ALawEncode(s int16) byte {
	v, sign := int(s), byte(0x80)
	if v < 0 {
		v, sign = -v-1, 0
	}
	v >>= 4
	out := byte(v)
	if v >= 32 {
		exp := 1
		for ; v >= 32; v >>= 1 {
			exp++
		}
		out = byte(exp)<<4 | byte(v-16)
	}
	return (out | sign) ^ 0x55
}

// fir - telefon kengligidan (3,4 kHz) yuqorisini kesadi; holati bölaklar orasida saqlanadi.
type fir struct{ taps, hist []float64 }

func newFIR(rate, gain float64) *fir {
	const n = 47
	f := &fir{taps: make([]float64, n), hist: make([]float64, n-1)}
	fc, sum := 3600/rate, 0.0
	for i := range f.taps {
		x := float64(i) - (n-1)/2.0
		h := 2 * fc
		if x != 0 {
			h = math.Sin(2*math.Pi*fc*x) / (math.Pi * x)
		}
		h *= 0.54 - 0.46*math.Cos(2*math.Pi*float64(i)/(n-1))
		f.taps[i] = h
		sum += h
	}
	for i := range f.taps {
		f.taps[i] *= gain / sum
	}
	return f
}

func (f *fir) run(in []float64) []float64 {
	buf := append(f.hist, in...)
	out := make([]float64, len(in))
	for i := range in {
		var s float64
		for k, t := range f.taps {
			s += t * buf[i+len(f.taps)-1-k]
		}
		out[i] = s
	}
	f.hist = append([]float64(nil), buf[len(in):]...)
	return out
}

func clip(v float64) int16 { return int16(max(-32768, min(32767, math.Round(v)))) }

// Upsampler - 8 -> 16 kHz (SI kirişi).
type Upsampler struct{ f *fir }

func NewUpsampler() *Upsampler { return &Upsampler{newFIR(16000, 2)} }

func (u *Upsampler) Run(in []int16) []int16 {
	x := make([]float64, len(in)*2)
	for i, s := range in {
		x[2*i] = float64(s)
	}
	out := make([]int16, len(x))
	for i, v := range u.f.run(x) {
		out[i] = clip(v)
	}
	return out
}

// Downsampler - 24 -> 8 kHz (SI çiqişi).
type Downsampler struct {
	f     *fir
	phase int
}

func NewDownsampler() *Downsampler { return &Downsampler{f: newFIR(24000, 1)} }

func (d *Downsampler) Run(in []int16) []int16 {
	x := make([]float64, len(in))
	for i, s := range in {
		x[i] = float64(s)
	}
	out := make([]int16, 0, len(in)/3+1)
	for _, v := range d.f.run(x) {
		if d.phase == 0 {
			out = append(out, clip(v))
		}
		d.phase = (d.phase + 1) % 3
	}
	return out
}

// maxQueue - navbatdagi eng uzun gap: SI gapni oldindan yuboradi, lekin xotira çeksiz ösmaydi.
const maxQueue = 3 * 60 * Rate

// Queue - robot gapi: SI uni tez yuboradi, telefonga 20 ms dan ketadi.
type Queue struct {
	mu     sync.Mutex
	buf    []int16
	played int64
}

// Add - gapni navbatga qöyadi; false - navbat tölgan, ortiqçasi taşlandi.
func (q *Queue) Add(s []int16) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := min(len(s), maxQueue-len(q.buf))
	q.buf = append(q.buf, s[:n]...)
	return n == len(s)
}

// Clear - aytilmagan gapni taşlaydi (mijoz gapni böldi) va neçta namuna aytilmaganini qaytaradi.
func (q *Queue) Clear() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := len(q.buf)
	q.buf = nil
	return n
}

func (q *Queue) Len() int { q.mu.Lock(); defer q.mu.Unlock(); return len(q.buf) }

// Played - telefonga haqiqatan ketgan namunalar; End - navbatdagisi ham ketgaç Played şunga teng böladi.
func (q *Queue) Played() int64 { q.mu.Lock(); defer q.mu.Unlock(); return q.played }
func (q *Queue) End() int64    { q.mu.Lock(); defer q.mu.Unlock(); return q.played + int64(len(q.buf)) }

// Take - navbatdagi n namuna; yetmagani jimlik bilan töldiriladi.
func (q *Queue) Take(n int) []int16 {
	out := make([]int16, n)
	q.mu.Lock()
	k := copy(out, q.buf)
	q.buf = q.buf[k:]
	q.played += int64(k)
	q.mu.Unlock()
	return out
}
