package metadata

import "strings"

// CanonicalUUID - PostgreSQL qabul qiladigan yozuvlar (katta harf, qavs, defissiz yoki defisi boşqa tört belgidan keyin) standart
// körinişda; boşqa matn özgarişsiz: notöğri id haqiqiysiga aylanib qolmasin. PostgreSQL uuid ustuni buni özi qiladi, SQLite,
// hujjat qulfi, fayl egasi va provodka subkontosi esa id'ni matn sifatida soliştiradi. Şuning uçun id va havola dasturga
// kirgan joyda şundan ötadi (O236).
func CanonicalUUID(s string) string {
	h := s
	if strings.HasPrefix(h, "{") && strings.HasSuffix(h, "}") {
		h = h[1 : len(h)-1]
	}
	out := make([]byte, 0, 36)
	digits := 0
	for i := 0; i < len(h); i++ {
		c := h[i]
		switch {
		case c == '-' && digits%4 == 0 && digits > 0 && digits < 32 && h[i-1] != '-':
			continue
		case c >= 'A' && c <= 'F':
			c += 'a' - 'A'
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f':
		default:
			return s
		}
		if digits == 8 || digits == 12 || digits == 16 || digits == 20 {
			out = append(out, '-')
		}
		if digits++; digits > 32 {
			return s
		}
		out = append(out, c)
	}
	if digits != 32 {
		return s
	}
	return string(out)
}
