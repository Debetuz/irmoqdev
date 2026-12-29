package storage

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/metadata"
)

// RegisterKeys - registr kalitini bitta körinişga keltiradigan YAGONA joy (2026-12-27, Codex topilmasi). Bitta
// qiymatning bir neça yozuvi bor (UUID katta va kiçik harfda, bitta vaqt turli mintaqada), baza esa ularni bitta kalit deb biladi. Qulf, `non_negative`
// tekşiruvi, qoldiq sörovi va harakatning özi şu yerdan ötgan qiymat bilan işlaşi şart, aks holda bitta kalit ikkiga
// bölinadi. Tur ustun taʼrifidan olinadi, qiymat körinişidan taxmin qilinmaydi: matn ölçovida "A" va "a" - ikki kalit.
type RegisterKeys struct {
	// TimePrecision - baza vaqtni şu aniqlikkaça yaxlitlab saqlaydi (0 - nanosekund, yaxlitlanmaydi).
	TimePrecision time.Duration
}

// KeysOf - şu saqlaş dvigateli uçun kalit körinişi (nil - yaxlitlaşsiz).
func KeysOf(e Engine) RegisterKeys {
	if e == nil {
		return RegisterKeys{}
	}
	return RegisterKeys{TimePrecision: e.TimePrecision()}
}

// Value - t turidagi ölçov qiymatining kanonik körinişi. Turga mos kelmagan qiymat özgarişsiz qoladi - uni baza rad etadi.
func (k RegisterKeys) Value(t metadata.DataType, v any) any {
	switch t {
	case metadata.TypeUUID, metadata.TypeRef:
		if s, ok := v.(string); ok {
			return canonicalUUID(s)
		}
	case metadata.TypeTimestamp:
		if at, ok := keyTime(v); ok {
			return at.UTC().Round(k.TimePrecision).Format(time.RFC3339Nano)
		}
	}
	return v
}

// keyTimeLayouts - vaqt ölçovining qabul qilinadigan yozuvlari. Mintaqasiz yozuv - UTC (hujjat sanasi kabi): PostgreSQL
// uni server mintaqasida öqir edi va natija serverga bog'liq bölardi.
var keyTimeLayouts = []string{time.RFC3339Nano, "2006-01-02 15:04:05Z07:00", "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"}

func keyTime(v any) (time.Time, bool) {
	switch x := v.(type) {
	case time.Time:
		return x, true
	case string:
		for _, layout := range keyTimeLayouts {
			if at, err := time.Parse(layout, x); err == nil {
				return at, true
			}
		}
	}
	return time.Time{}, false
}

// Check - harakat ölçovini kalitga aylantirib böladimi. PostgreSQL vaqtning boşqa yozuvlarini ham ("May 1 2026", "now")
// qabul qiladi, lekin ular bilan qulf kaliti bazadagi kalitga töğri kelmasdi - şuning uçun SQLite'dagi kabi rad etiladi.
func (k RegisterKeys) Check(rd *metadata.RegisterDef, fields map[string]any) error {
	for _, d := range rd.Dimensions {
		v := fields[d.Name]
		if d.Type != metadata.TypeTimestamp || v == nil {
			continue
		}
		if _, ok := keyTime(v); !ok {
			return &ValueError{Msg: fmt.Sprintf("%s.%s: vaqt %q tuşunilmadi (kutilgani - 2026-05-01T00:00:00Z)", rd.Name, d.Name, fmt.Sprint(v))}
		}
	}
	return nil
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
		out[n] = v
	}
	for _, d := range rd.Dimensions {
		if v, ok := dims[d.Name]; ok {
			out[d.Name] = k.Value(d.Type, v)
		}
	}
	return out
}

// Lock - şu ölçovlar uçun qulf kaliti (`lock_by` bölsa yirikroq kalit).
func (k RegisterKeys) Lock(rd *metadata.RegisterDef, dims map[string]any) LockKey {
	return LockKey{Register: rd.Name, Key: BalanceKey{Dims: rd.LockKeyDims(k.Dims(rd, dims))}}
}

// IsUUID - PostgreSQL shu matnni UUID deb qabul qiladimi (O37). uuid.Parse bunga yaramaydi: u "urn:uuid:..." ni va 38
// belgili yozuvda çetdagi istalgan belgini ham qabul qiladi, baza esa rad etadi.
func IsUUID(s string) bool {
	if len(s) == 38 && s[0] == '{' && s[37] == '}' {
		s = s[1:37]
	}
	if len(s) != 36 && len(s) != 32 {
		return false
	}
	_, err := uuid.Parse(s)
	return err == nil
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
			out[key.Hash()], used[i] = Balance{Resources: rows[i].Resources, At: rows[i].At}, true
		}
	}
	for i, r := range rows {
		if !used[i] {
			out[BalanceKey{Dims: r.Dims}.Hash()] = Balance{Resources: r.Resources, At: r.At}
		}
	}
	return out
}
