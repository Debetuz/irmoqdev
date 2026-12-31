package sqlgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Qiymatlarni o'tkazish qoidalari — ikkala backend uchun BIR XIL: parametr qiymati turga qarab tekshiriladi (float64 pul uchun
// TAQIQ — AGENTS.md qoida 1), natija qiymatlari rejadagi turga keltiriladi (decimal — reja shkalasidagi aniq matn).

// BindArgs — foydalanuvchi qiymatlarini (nom -> qiymat) reja parametrlari tartibida, turi tekshirilgan Go qiymatlariga aylantiradi:
// decimal — aniq matn (string), int — int64, bool, string, uuid — kichik harfli matn, timestamp — UTC time.Time.
// Yetishmagan parametr va rejada yo'q nom — xato (imloviy xato jim o'tib ketmasin). Massiv qiymat - List (faqat `IN (&P)` içida, O100).
func BindArgs(params []storage.PlanParam, args map[string]any) ([]any, error) {
	known := make(map[string]bool, len(params))
	out := make([]any, len(params))
	for i, p := range params {
		known[p.Name] = true
		v, ok := args[p.Name]
		if !ok {
			return nil, fmt.Errorf("&%s parametri qiymati berilmagan", p.Name)
		}
		nv, err := bindValue(p, v)
		if err != nil {
			return nil, fmt.Errorf("&%s parametri: %w", p.Name, err)
		}
		out[i] = nv
	}
	for name := range args {
		if !known[name] {
			return nil, fmt.Errorf("&%s parametri so'rovda yo'q", name)
		}
	}
	return out, nil
}

// List - röyxat parametri (`IN (&Ids)`): elementlar tekşirilgan va skalyar parametr bilan bir xil şaklga keltirilgan, böş
// elementlarsiz. Bazaga BITTA bind bölib boradi (PostgreSQL - massiv, SQLite - JSON), şuning uçun uzunligi bazaning parametr
// soni çegarasiga (65535 / 32766) urilmaydi.
type List struct{ Items []any }

// Rows - jadval parametri (`FROM &Rows(...)`, O101): kataklar reja ustunlari tartibida, turi tekşirilgan. Bu ham bitta bind (JSON).
type Rows struct{ Data [][]any }

// maxListItems - röyxat va jadval parametri uzunligining çegarasi: undan kattasi bitta sörovga emas, qoldiq yoki filtr bilan olinadi.
const maxListItems = 100000

func bindValue(p storage.PlanParam, v any) (any, error) {
	if p.Type.Kind == storage.ValRows {
		return bindRows(p, v)
	}
	var items []any
	switch x := v.(type) {
	case []any:
		items = x
	case []string:
		items = make([]any, len(x))
		for i, s := range x {
			items[i] = s
		}
	default:
		return normalizeParam(p, v)
	}
	if len(items) > maxListItems {
		return nil, fmt.Errorf("röyxatda %d element bor, çegara %d", len(items), maxListItems)
	}
	out := List{Items: make([]any, 0, len(items))}
	for i, it := range items {
		nv, err := normalizeCell(p, it)
		if err != nil {
			return nil, fmt.Errorf("röyxatning %d-elementi: %w", i+1, err)
		}
		if nv != nil { // böş element: SQL'da bitta NULL butun NOT IN'ni jim böşatib qöyardi
			out.Items = append(out.Items, nv)
		}
	}
	return out, nil
}

// bindRows - qatorlar röyxati. Har qatorda hamma ustun kaliti bölişi şart (qiymati böş bölsa - nil): nomdagi xato jim NULL
// bölib ketmasin. Ortiqça kalitlar eʼtiborsiz - hujjat qatorini butunligiça beriş mumkin.
func bindRows(p storage.PlanParam, v any) (any, error) {
	var rows []any
	switch x := v.(type) {
	case []any:
		rows = x
	case []map[string]any:
		rows = make([]any, len(x))
		for i, m := range x {
			rows[i] = m
		}
	default:
		return nil, fmt.Errorf("qatorlar jadvali kutiladi (%s), olingan %s", rowsShape(p), typeName(v))
	}
	if len(rows) > maxListItems {
		return nil, fmt.Errorf("jadvalda %d qator bor, çegara %d", len(rows), maxListItems)
	}
	out := Rows{Data: make([][]any, len(rows))}
	for i, r := range rows {
		m, ok := r.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%d-qator: %s kutiladi, olingan %s", i+1, rowsShape(p), typeName(r))
		}
		cells := make([]any, len(p.Rows))
		for j, c := range p.Rows {
			cell, ok := m[c.Name]
			if !ok { // sörov tilida katta-kiçik harf farqsiz: `Qty` ustuniga `qty` kaliti ham boradi
				for k, v := range m {
					if strings.EqualFold(k, c.Name) {
						if ok {
							return nil, fmt.Errorf("%d-qator: %q ustuniga ikki kalit mos keladi", i+1, c.Name)
						}
						cell, ok = v, true
					}
				}
			}
			if !ok {
				return nil, fmt.Errorf("%d-qatorda %q ustuni yöq (bori: %s); qiymati böş bölsa ham kaliti berilsin", i+1, c.Name, strings.Join(slices.Sorted(maps.Keys(m)), ", "))
			}
			if _, ok := cell.(float64); ok {
				return nil, fmt.Errorf("%d-qator, %q ustuni: float qabul qilinmaydi, aniq son yoki matn bering", i+1, c.Name)
			}
			nv, err := normalizeCell(storage.PlanParam{Name: c.Name, Type: c.Type}, cell)
			if err == nil && c.Type.Kind == storage.ValDecimal && nv != nil {
				nv, err = fixedDecimal(nv.(string), c.Type)
			}
			if err != nil {
				return nil, fmt.Errorf("%d-qator, %q ustuni: %w", i+1, c.Name, err)
			}
			cells[j] = nv
		}
		out.Data[i] = cells
	}
	return out, nil
}

// normalizeCell - röyxat elementi yoki jadval katagi. Formadagi töldirilmagan maydon skriptga "" bölib keladi (section_rows):
// matn ustunidan boşqasida u böş qiymat, aks holda bitta çala qator butun sörovni yiqitardi.
func normalizeCell(p storage.PlanParam, v any) (any, error) {
	if v == "" && p.Type.Kind != storage.ValString {
		return nil, nil
	}
	return normalizeParam(p, v)
}

// fixedDecimal - qiymat ustun turiga aniq siğişi şart (yaxlitlaş yöq); natija jadval ustunidagi kabi töliq şkalali matn, aks holda
// SQLite'da DISTINCT, GROUP BY va UNION "2" bilan "2.000" ni har xil deb bilardi.
func fixedDecimal(s string, t storage.ColType) (string, error) {
	whole, frac, _ := strings.Cut(strings.TrimPrefix(s, "-"), ".") // normalizeParam natijasi: ortiqça nollarsiz
	if whole == "0" {
		whole = ""
	}
	if len(whole) > t.Precision-t.Scale || len(frac) > t.Scale {
		return "", fmt.Errorf("%s soni %s turiga aniq siğmaydi - yaxlitlang yoki sörovdagi turni kengaytiring", s, t)
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return "", err
	}
	return d.StringFixed(int32(t.Scale)), nil
}

func rowsShape(p storage.PlanParam) string {
	names := make([]string, len(p.Rows))
	for i, c := range p.Rows {
		names[i] = c.Name + ": ..."
	}
	return "[{" + strings.Join(names, ", ") + "}, ...]"
}

func typeName(v any) string {
	switch v.(type) {
	case nil:
		return "böş qiymat"
	case []any:
		return "röyxat"
	case map[string]any:
		return "bitta map"
	}
	return fmt.Sprintf("%T", v)
}

// JSON - jadval bitta JSON matn sifatida: qator - massiv ([[a, b], ...]) yoki keyed bölsa obyekt ([{"c0": a, "c1": b}, ...]).
// cell - backend'ning saqlaş şakli (vaqt, mantiqiy).
func (r Rows) JSON(keyed bool, cell func(any) any) (string, error) {
	var b bytes.Buffer
	b.WriteByte('[')
	brackets := "[]"
	if keyed {
		brackets = "{}"
	}
	for i, cells := range r.Data {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte(brackets[0])
		for j, v := range cells {
			if j > 0 {
				b.WriteByte(',')
			}
			if keyed {
				fmt.Fprintf(&b, `"c%d":`, j)
			}
			raw, err := json.Marshal(cell(v))
			if err != nil {
				return "", err
			}
			b.Write(raw)
		}
		b.WriteByte(brackets[1])
	}
	b.WriteByte(']')
	return b.String(), nil
}

// maxParamExp - tayyor decimal.Decimal parametr darajasining çegarasi: hisoblangan qiymatda kasr xonalari köp bölişi mumkin,
// lekin matnga yoyilganda millionlab raqam bölmasin (matnli parametrni metadata.DecimalTextOK çeklaydi).
const maxParamExp = 1000

func normalizeParam(p storage.PlanParam, v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	switch p.Type.Kind {
	case storage.ValDecimal:
		switch x := v.(type) {
		case string:
			if err := metadata.DecimalTextOK(x); err != nil {
				return nil, err // "1e30000000" - bazada 30 million raqamli songa aylanardi
			}
			d, err := decimal.NewFromString(x)
			if err != nil {
				return nil, fmt.Errorf("decimal matn tahlil qilinmadi (%q)", x)
			}
			return d.String(), nil
		case decimal.Decimal:
			if e := x.Exponent(); e > maxParamExp || e < -maxParamExp {
				return nil, fmt.Errorf("son darajasi juda katta (e%d)", e)
			}
			return x.String(), nil
		case int:
			return strconv.Itoa(x), nil
		case int64:
			return strconv.FormatInt(x, 10), nil
		case json.Number:
			return nil, fmt.Errorf("decimal JSON'da ham matn bölib beriladi: %q", x.String())
		}
		return nil, fmt.Errorf("decimal uchun aniq o'nlik MATN kutiladi (float qabul qilinmaydi — AGENTS.md qoida 1), olingan tur %T", v)
	case storage.ValInt:
		switch x := v.(type) {
		case int:
			return int64(x), nil
		case int64:
			return x, nil
		case string:
			n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
			if err != nil {
				return nil, fmt.Errorf("butun son tahlil qilinmadi (%q)", x)
			}
			return n, nil
		case float64:
			if x == math.Trunc(x) && math.Abs(x) < 1<<53 {
				return int64(x), nil // JSON sonlari float64 bo'lib keladi; butun qiymat aniq
			}
		case json.Number: // aniq matn: 1.0000000000000001 bu yerda 1 ga aylanmaydi
			if metadata.DecimalTextOK(x.String()) == nil {
				if d, err := decimal.NewFromString(x.String()); err == nil && d.IsInteger() && d.BigInt().IsInt64() {
					return d.IntPart(), nil
				}
			}
			return nil, fmt.Errorf("butun son kutiladi, olingan %s", x)
		}
		return nil, fmt.Errorf("butun son kutiladi, olingan %T", v)
	case storage.ValBool:
		if b, ok := v.(bool); ok {
			return b, nil
		}
		return nil, fmt.Errorf("bool kutiladi, olingan %T", v)
	case storage.ValString:
		if s, ok := v.(string); ok {
			if strings.ContainsRune(s, 0) { // PostgreSQL text uni saqlamaydi, SQLite esa saqlardi
				return nil, fmt.Errorf("matnda ruxsat etilmagan belgi bor (NUL)")
			}
			return s, nil
		}
		return nil, fmt.Errorf("satr kutiladi, olingan %T", v)
	case storage.ValUUID:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("uuid matni kutiladi, olingan %T", v)
		}
		u, err := uuid.Parse(s)
		if err != nil {
			return nil, fmt.Errorf("uuid tahlil qilinmadi (%q)", s)
		}
		return u.String(), nil
	case storage.ValTimestamp:
		switch x := v.(type) {
		case time.Time:
			return x.UTC(), nil
		case string:
			t, err := time.Parse(time.RFC3339Nano, x)
			if err != nil {
				return nil, fmt.Errorf("vaqt RFC3339 sifatida tahlil qilinmadi (%q)", x)
			}
			return t.UTC(), nil
		}
		return nil, fmt.Errorf("vaqt (time.Time yoki RFC3339 matn) kutiladi, olingan %T", v)
	}
	return nil, fmt.Errorf("parametr turi noma'lum (%s)", p.Type)
}

// sqliteTimeLayout — SQLite'dagi vaqt matni formati (storage/sqlite.timeLayout bilan bir xil bo'lishi SHART).
const sqliteTimeLayout = "2006-01-02T15:04:05.000000000Z"

// Decode — backend'dan kelgan xom qiymatni rejadagi turga keltiradi. decimal — reja shkalasidagi aniq matn (shkalaga sig'masa —
// xato: bu generator xatosi, jim yumaloqlash yo'q); vaqt — UTC time.Time; bool — bool; uuid — kichik harfli matn.
func Decode(t storage.ColType, v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	if b, ok := v.([]byte); ok {
		v = string(b)
	}
	switch t.Kind {
	case storage.ValDecimal:
		var d decimal.Decimal
		switch x := v.(type) {
		case string:
			var err error
			if d, err = decimal.NewFromString(x); err != nil {
				return nil, fmt.Errorf("decimal natija tahlil qilinmadi (%q)", x)
			}
		case int64:
			d = decimal.NewFromInt(x)
		default:
			return nil, fmt.Errorf("decimal natijada kutilmagan tur %T (float bo'lishi mumkin emas)", v)
		}
		if d.Exponent() < -int32(t.Scale) && !d.Equal(d.Round(int32(t.Scale))) {
			return nil, fmt.Errorf("decimal natija %s reja shkalasiga (%d) sig'maydi — generator xatosi", d.String(), t.Scale)
		}
		return d.StringFixed(int32(t.Scale)), nil
	case storage.ValInt:
		switch x := v.(type) {
		case int64:
			return x, nil
		case string:
			n, err := strconv.ParseInt(x, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("butun natija tahlil qilinmadi (%q)", x)
			}
			return n, nil
		}
		return nil, fmt.Errorf("butun natijada kutilmagan tur %T", v)
	case storage.ValBool:
		switch x := v.(type) {
		case bool:
			return x, nil
		case int64:
			return x != 0, nil
		}
		return nil, fmt.Errorf("bool natijada kutilmagan tur %T", v)
	case storage.ValTimestamp:
		switch x := v.(type) {
		case time.Time:
			return x.UTC(), nil
		case string:
			tm, err := time.Parse(time.RFC3339Nano, x)
			if err != nil {
				return nil, fmt.Errorf("vaqt natija tahlil qilinmadi (%q)", x)
			}
			return tm.UTC(), nil
		}
		return nil, fmt.Errorf("vaqt natijada kutilmagan tur %T", v)
	case storage.ValUUID:
		if s, ok := v.(string); ok {
			return strings.ToLower(s), nil
		}
		return nil, fmt.Errorf("uuid natijada kutilmagan tur %T", v)
	case storage.ValString:
		if s, ok := v.(string); ok {
			return s, nil
		}
		return nil, fmt.Errorf("satr natijada kutilmagan tur %T", v)
	}
	return v, nil // ValNull (turi aniqlanmagan ustun)
}

// SQLiteTime — vaqtni SQLite'dagi qat'iy formatda yozadi (parametrlar va solishtirish uchun).
func SQLiteTime(t time.Time) string { return t.UTC().Format(sqliteTimeLayout) }
