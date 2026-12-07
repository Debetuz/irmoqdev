// Package textenc — matnli fayllarni o'qish (2026-12-08): UTF-8 (BOM bilan yoki BOM'siz) yoki Windows-1251.
// MDH'dagi bank va buxgalteriya fayllari (masalan 1CClientBankExchange, "Кодировка=Windows") ko'pincha
// Windows-1251 da keladi; UTF-8 sifatida yaroqsiz bayt ketma-ketligi bo'lsa fayl 1251 deb o'qiladi.
package textenc

import (
	"bytes"
	"unicode/utf8"
)

// Encoding nomlari (Auto natijasi).
const (
	UTF8        = "utf-8"
	Windows1251 = "windows-1251"
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// Auto — baytlarni matnga aylantiradi: UTF-8 BOM olib tashlanadi; yaroqli UTF-8 o'zgarishsiz, aks holda
// Windows-1251 deb dekodlanadi. Ikkinchi qiymat - aniqlangan kodlash.
func Auto(b []byte) (string, string) {
	if bytes.HasPrefix(b, utf8BOM) {
		b = b[len(utf8BOM):]
	}
	if utf8.Valid(b) {
		return string(b), UTF8
	}
	return string(DecodeCP1251(b)), Windows1251
}

// cp1251High - Windows-1251 ning 0x80..0xBF baytlari (0xC0..0xFF - U+0410..U+044F, ketma-ket).
var cp1251High = [64]rune{
	0x0402, 0x0403, 0x201A, 0x0453, 0x201E, 0x2026, 0x2020, 0x2021, 0x20AC, 0x2030, 0x0409, 0x2039, 0x040A, 0x040C, 0x040B, 0x040F,
	0x0452, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, 0xFFFD, 0x2122, 0x0459, 0x203A, 0x045A, 0x045C, 0x045B, 0x045F,
	0x00A0, 0x040E, 0x045E, 0x0408, 0x00A4, 0x0490, 0x00A6, 0x00A7, 0x0401, 0x00A9, 0x0404, 0x00AB, 0x00AC, 0x00AD, 0x00AE, 0x0407,
	0x00B0, 0x00B1, 0x0406, 0x0456, 0x0491, 0x00B5, 0x00B6, 0x00B7, 0x0451, 0x2116, 0x0454, 0x00BB, 0x0458, 0x0405, 0x0455, 0x0457,
}

// DecodeCP1251 — Windows-1251 baytlarini UTF-8 ga aylantiradi.
func DecodeCP1251(b []byte) []byte {
	var out bytes.Buffer
	out.Grow(len(b) * 2)
	for _, c := range b {
		switch {
		case c < 0x80:
			out.WriteByte(c)
		case c < 0xC0:
			out.WriteRune(cp1251High[c-0x80])
		default:
			out.WriteRune(rune(0x0410 + int(c) - 0xC0))
		}
	}
	return out.Bytes()
}

// EncodeCP1251 — matnni Windows-1251 ga (testlar va eksport uchun). Jadvalda yo'q belgi bo'lsa ok=false
// va u '?' bilan almashtiriladi.
func EncodeCP1251(s string) (b []byte, ok bool) {
	ok = true
	for _, r := range s {
		switch {
		case r < 0x80:
			b = append(b, byte(r))
		case r >= 0x0410 && r <= 0x044F:
			b = append(b, byte(r-0x0410+0xC0))
		default:
			found := false
			for i, x := range cp1251High {
				if x == r {
					b = append(b, byte(0x80+i))
					found = true
					break
				}
			}
			if !found {
				b, ok = append(b, '?'), false
			}
		}
	}
	return b, ok
}
