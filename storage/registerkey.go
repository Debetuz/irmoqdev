package storage

import (
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// RegisterKeys - registr kalitini bitta körinişga keltiradigan YAGONA joy (2026-12-27, Codex topilmasi). Bitta
// qiymatning bir neça yozuvi bor (UUID katta va kiçik harfda), baza esa ularni bitta kalit deb biladi. Qulf, `non_negative`
// tekşiruvi, qoldiq sörovi va harakatning özi şu yerdan ötgan qiymat bilan işlaşi şart, aks holda bitta kalit ikkiga
// bölinadi. Tur ustun taʼrifidan olinadi, qiymat körinişidan taxmin qilinmaydi: matn ölçovida "A" va "a" - ikki kalit.
type RegisterKeys struct{}

// KeysOf - şu saqlaş dvigateli uçun kalit körinişi.
func KeysOf(Engine) RegisterKeys { return RegisterKeys{} }

// Value - t turidagi ölçov qiymatining kanonik körinişi. Turga mos kelmagan qiymat özgarişsiz qoladi - uni baza rad etadi.
func (k RegisterKeys) Value(t metadata.DataType, v any) any {
	switch t {
	case metadata.TypeUUID, metadata.TypeRef:
		if s, ok := v.(string); ok {
			return canonicalUUID(s)
		}
	}
	return v
}

// Key - harakat maydonlaridan registrning töliq kaliti (berilmagan ölçov - nil).
func (k RegisterKeys) Key(rd *metadata.RegisterDef, fields map[string]any) BalanceKey {
	out := BalanceKey{Dims: make(map[string]any, len(rd.Dimensions))}
	for _, d := range rd.Dimensions {
		out.Dims[d.Name] = k.Value(d.Type, fields[d.Name])
	}
	return out
}

// Dims - faqat berilgan ölçovlar (qism-kalit, filtr) kanonik körinişda; ölçov bölmagan nom özgarişsiz.
func (k RegisterKeys) Dims(rd *metadata.RegisterDef, dims map[string]any) map[string]any {
	out := make(map[string]any, len(dims))
	for n, v := range dims {
		if d, ok := rd.Dim(n); ok {
			v = k.Value(d.Type, v)
		}
		out[n] = v
	}
	return out
}

// Lock - şu ölçovlar uçun qulf kaliti (`lock_by` bölsa yirikroq kalit).
func (k RegisterKeys) Lock(rd *metadata.RegisterDef, dims map[string]any) LockKey {
	return LockKey{Register: rd.Name, Key: BalanceKey{Dims: rd.LockKeyDims(k.Dims(rd, dims))}}
}

// canonicalUUID - PostgreSQL qabul qiladigan yozuvlar (katta harf, qavs, defissiz) standart körinişda; UUID bölmagan matn
// özgarişsiz.
func canonicalUUID(s string) string {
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

// BalancesByKey - BatchGetBalances natijasi: har SÖRALGAN kalitning öz Hash() i böyiça, kalit bazadagidan boşqaça yozilgan
// bölsa ham. types - ölçov ustunlarining turi. Heç bir söralgan kalitga mos kelmagan qator öz kaliti bilan qoladi.
func (k RegisterKeys) BalancesByKey(keys []BalanceKey, rows []BalanceRow, types map[string]metadata.DataType) map[string]Balance {
	form := func(dims map[string]any) string {
		c := BalanceKey{Dims: make(map[string]any, len(dims))}
		for n, v := range dims {
			c.Dims[n] = k.Value(types[n], v)
		}
		return c.Hash()
	}
	byForm := make(map[string]int, len(rows))
	for i, r := range rows {
		byForm[form(r.Dims)] = i
	}
	out := make(map[string]Balance, len(rows))
	used := make([]bool, len(rows))
	for _, key := range keys {
		if i, ok := byForm[form(key.Dims)]; ok {
			out[key.Hash()], used[i] = Balance{Resources: rows[i].Resources}, true
		}
	}
	for i, r := range rows {
		if !used[i] {
			out[BalanceKey{Dims: r.Dims}.Hash()] = Balance{Resources: r.Resources}
		}
	}
	return out
}
