package metadata

import "strings"

// CanonicalUUID - PostgreSQL qabul qiladigan yozuvlar (katta harf, qavs, defissiz) standart körinişda; UUID bölmagan matn
// özgarişsiz. PostgreSQL uuid ustuni buni özi qiladi, SQLite, hujjat qulfi, fayl egasi va provodka subkontosi esa id'ni matn
// sifatida soliştiradi. Şuning uçun id va havola dasturga kirgan joyda şundan ötadi (O236).
func CanonicalUUID(s string) string {
	h := s
	if strings.HasPrefix(h, "{") && strings.HasSuffix(h, "}") {
		h = h[1 : len(h)-1]
	}
	h = strings.ToLower(strings.ReplaceAll(h, "-", ""))
	if len(h) != 32 || strings.Trim(h, "0123456789abcdef") != "" {
		return s
	}
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
