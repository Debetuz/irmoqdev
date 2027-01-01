package voice

import (
	"math"
	"testing"
)

func TestG711(t *testing.T) {
	// Har kod qayta kodlanganda özi çiqadi (u-law dagi ikkinçi nol bundan mustasno).
	for i := range 256 {
		if b := byte(i); b != 0x7F && ULawEncode(ULawDecode(b)) != b {
			t.Errorf("ulaw %#x -> %d -> %#x", b, ULawDecode(b), ULawEncode(ULawDecode(b)))
		}
		if b := byte(i); ALawEncode(ALawDecode(b)) != b {
			t.Errorf("alaw %#x -> %d -> %#x", b, ALawDecode(b), ALawEncode(ALawDecode(b)))
		}
	}
	for v := -32768; v <= 32767; v += 7 { // nisbiy xato kiçik
		for n, x := range map[string]int16{"ulaw": ULawDecode(ULawEncode(int16(v))), "alaw": ALawDecode(ALawEncode(int16(v)))} {
			if d := math.Abs(float64(x) - float64(v)); d > math.Abs(float64(v))*0.04+20 {
				t.Fatalf("%s %d -> %d", n, v, x)
			}
		}
	}
}

func tone(n int, hz, rate float64) []int16 {
	out := make([]int16, n)
	for i := range out {
		out[i] = int16(10000 * math.Sin(2*math.Pi*hz*float64(i)/rate))
	}
	return out
}

func rms(s []int16) float64 {
	var x float64
	for _, v := range s {
		x += float64(v) * float64(v)
	}
	return math.Sqrt(x / float64(len(s)))
}

func TestResample(t *testing.T) {
	up, in := NewUpsampler(), tone(8000, 1000, 8000)
	var out []int16
	for i := 0; i < len(in); i += 320 { // bölaklab: çegarada uziliş bölmaydi
		out = append(out, up.Run(in[i:min(i+320, len(in))])...)
	}
	if len(out) != 16000 || math.Abs(rms(out[200:])/rms(in)-1) > 0.05 {
		t.Fatalf("up: %d, %.0f / %.0f", len(out), rms(out[200:]), rms(in))
	}
	if d := NewDownsampler().Run(tone(24000, 1000, 24000)); len(d) != 8000 || math.Abs(rms(d[200:])/rms(in)-1) > 0.05 {
		t.Fatalf("down: %d, %.0f", len(d), rms(d[200:]))
	}
	if d := NewDownsampler().Run(tone(24000, 7000, 24000)); rms(d[200:]) > 300 { // telefon körsatolmaydigan ton aks-sado bölib qaytmaydi
		t.Fatalf("7 kHz: %.0f", rms(d[200:]))
	}
}

func TestQueue(t *testing.T) {
	var q Queue
	q.Add(tone(200, 500, 8000))
	end := q.End()
	if q.Take(160); q.Played() != 160 || q.Len() != 40 || end != 200 {
		t.Fatal(q.Played(), q.Len(), end)
	}
	if n := q.Clear(); n != 40 || q.Played() != 160 || q.End() != 160 {
		t.Fatal(n, q.Played(), q.End())
	}
	if q.Take(160); q.Played() != 160 { // jimlik gap hisoblanmaydi
		t.Fatal(q.Played())
	}
	if q.Add(make([]int16, maxQueue+1)) || q.Len() != maxQueue {
		t.Fatal("navbat çegarasi işlamadi")
	}
}
