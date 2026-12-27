package storage

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/shopspring/decimal"
)

// CheckNonNegative - `non_negative: true` eʼlon qilingan resurslar (2026-12-19, metadata/nonnegative.go). Tranzaksiya
// ICHIDA, harakatlar yozilgandan (ötkaziş) yoki öçirilgandan (bekor qiliş) KEYIN çaqiriladi: shu amal qoldiqni
// KAMAYTIRGAN kalitlarning jorij qoldig'i öqiladi va manfiylarining HAMMASI qaytadi (0.61; avval birinçisi).
// Çaqiruvçi ularni hamma registrdan yig'ib, Shortages bilan bitta xatoga aylantiradi va tranzaksiyani bekor qiladi.
//
// Faqat kamaytirilgan kalit tekşiriladi: qoldig'i allaqaçon manfiy bölgan kalitga kirim (yoki çiqimni bekor qiliş)
// rad etilmaydi - aks holda xatoni tuzatiş ham mumkin bölmay qolardi.
//
// recs - shu amalning harakatlari (o'lçovlar, movement_kind, resurslar); sign: +1 - yozildi, -1 - öçirildi.
// Kalit keys orqali tuziladi - qulf bilan bir xil. Kalitlar çaqiruvçi tomonidan allaqaçon qulflangan bölişi kerak.
//
// replaced - şu amal recs bilan ALMAŞTIRGAN harakatlar (ötkazilgan hujjatni tahrirlab qayta ötkaziş: eski harakatlar
// oldingi tranzaksiyada tekşiruvsiz öçirilgan), boşqa hollarda nil. Kalitga taʼsir - yangi minus eski: kirim 10 dan 5 ga
// tuşirilsa yoki boşqa omborga köçirilsa, yangi harakatlar heç narsani kamaytirmaydi, lekin eski kalit qoldig'i
// kamayadi - u ham tekşiriladi (2026-12-27 sinovi: sotilgan tovarning kirimini kamaytiriş qoldiqni manfiyga tuşirar edi).
func CheckNonNegative(ctx context.Context, tx Tx, keys RegisterKeys, rd *metadata.RegisterDef, resources []string, recs []Record, sign int, replaced []Record) ([]*ShortageError, error) {
	return findShortages(ctx, tx, keys, rd, resources, recs, sign, nil, replaced)
}

// PastShortages - CheckNonNegative savoli hujjat SANASIDAGI qoldiq uçun (0.59): recs kamaytirgan kalitlardan qaysi
// biri asOf paytida (şu payt ham kiradi) manfiy. Bu rad etiş emas, ogohlantiriş: joriy qoldiq yetadi, lekin kirim
// keyinroq yozilgan.
func PastShortages(ctx context.Context, tx Tx, keys RegisterKeys, rd *metadata.RegisterDef, resources []string, recs []Record, asOf time.Time) ([]*ShortageError, error) {
	return findShortages(ctx, tx, keys, rd, resources, recs, 1, &asOf, nil)
}

// findShortages - recs kamaytirgan kalitlarning manfiy qoldiqlari, harakatlar tartibida; asOf nil - joriy qoldiq.
// replaced - şu amal almaştirgan (allaqaçon öçirilgan) harakatlar: ularning taʼsiri teskari işora bilan qöşiladi.
func findShortages(ctx context.Context, tx Tx, form RegisterKeys, rd *metadata.RegisterDef, resources []string, recs []Record, sign int, asOf *time.Time, replaced []Record) ([]*ShortageError, error) {
	register := rd.Name
	if len(resources) == 0 || (len(recs) == 0 && len(replaced) == 0) {
		return nil, nil
	}
	byHash, order, err := keyDeltas(form, rd, recs, resources, sign)
	if err != nil {
		return nil, fmt.Errorf("registr %q: %w", register, err)
	}
	if len(replaced) > 0 {
		oldBy, oldOrder, err := keyDeltas(form, rd, replaced, resources, -sign)
		if err != nil {
			return nil, fmt.Errorf("registr %q: %w", register, err)
		}
		for _, h := range oldOrder {
			a := byHash[h]
			if a == nil {
				byHash[h] = oldBy[h]
				order = append(order, h)
				continue
			}
			for res, d := range oldBy[h].Delta {
				a.Delta[res] = a.Delta[res].Add(d)
			}
		}
	}
	var keys []BalanceKey
	var hashes []string
	for _, h := range order {
		a := byHash[h]
		for _, res := range resources {
			if a.Delta[res].IsNegative() {
				keys = append(keys, a.Key)
				hashes = append(hashes, h)
				break
			}
		}
	}
	balances, err := keyBalances(ctx, tx, BalanceQuery{Register: register, Resources: resources, Keys: keys, AsOf: asOf})
	if err != nil {
		return nil, fmt.Errorf("registr %q: qoldiqni öqiş: %w", register, err)
	}
	var out []*ShortageError
	for i, h := range hashes {
		for _, res := range resources {
			if !byHash[h].Delta[res].IsNegative() {
				continue
			}
			v := decimal.Zero
			if s, ok := balances[i].Resources[res]; ok && s != "" {
				if v, err = decimal.NewFromString(s); err != nil {
					return nil, fmt.Errorf("registr %q: %s: qoldiq %q: %w", register, res, s, err)
				}
			}
			if v.IsNegative() {
				kv := make([]KeyValue, 0, len(rd.Dimensions))
				for _, d := range rd.Dimensions {
					kv = append(kv, KeyValue{Name: d.Name, Value: keys[i].Dims[d.Name]})
				}
				out = append(out, &ShortageError{Register: register, Dims: kv, Resource: res, Missing: v.Neg(),
					Err: fmt.Errorf("%w: registr %s, %s: %s qoldig'i %s bo'lib qoladi - manfiy bo'lishi mumkin emas (non_negative)",
						ErrInsufficientStock, register, describeKey(keys[i]), res, v.String())})
			}
		}
	}
	return out, nil
}

// balanceChunk - bitta sörovdagi kalitlar soni. Böş ixtiyoriy ölçovli kalitda şart "(...) OR (...)" zanjiri böladi, SQLite
// esa ifoda çuqurligini 1000 bilan çeklaydi.
const balanceChunk = 200

// keyBalances - q.Keys tartibidagi qoldiqlar, har kalitga alohida sörov yubormasdan (0.61). Harakati yöq kalit - böş Balance.
//
// Natija kaliti bazadan öqilgan qiymatlardan hisoblanadi va turi çaqiruvçidagidan farq qilişi mumkin (skript bergan sana -
// matn, bazadan kelgani - time.Time). Heç bir söralgan kalitga mos kelmagan qator qolsa, topilmagan kalitlar bittalab
// qayta söraladi: bitta kalitli sörovda moslaştiriş kerak emas. Aks holda topilmagani - haqiqatan harakatsiz.
func keyBalances(ctx context.Context, tx Tx, q BalanceQuery) ([]Balance, error) {
	out := make([]Balance, len(q.Keys))
	for from := 0; from < len(q.Keys); from += balanceChunk {
		part := q
		part.Keys = q.Keys[from:min(from+balanceChunk, len(q.Keys))]
		got, err := tx.BatchGetBalances(ctx, part)
		if err != nil {
			return nil, err
		}
		if len(part.Keys) == 1 {
			for _, b := range got {
				out[from] = b
			}
			continue
		}
		used := make(map[string]bool, len(got))
		var missed []int
		for i, k := range part.Keys {
			h := k.Hash()
			b, ok := got[h]
			if !ok {
				h = timedKey(k).Hash()
				b, ok = got[h]
			}
			if !ok {
				missed = append(missed, i)
				continue
			}
			used[h] = true
			out[from+i] = b
		}
		if len(used) == len(got) {
			continue
		}
		for _, i := range missed {
			one := q
			one.Keys = part.Keys[i : i+1]
			res, err := tx.BatchGetBalances(ctx, one)
			if err != nil {
				return nil, err
			}
			for _, b := range res {
				out[from+i] = b
			}
		}
	}
	return out, nil
}

// timedKey - RFC3339 matnlari time.Time ga aylantirilgan kalit (baza aniqligi - mikrosekund).
func timedKey(k BalanceKey) BalanceKey {
	out := BalanceKey{Dims: make(map[string]any, len(k.Dims))}
	for n, v := range k.Dims {
		if s, ok := v.(string); ok {
			if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
				v = t.Round(time.Microsecond)
			}
		}
		out.Dims[n] = v
	}
	return out
}

// KeyDelta - bitta kalit bo'yicha amalning qoldiqqa ishorali taʼsiri (resurs -> o'zgariş).
type KeyDelta struct {
	Key   BalanceKey
	Delta map[string]decimal.Decimal
}

// keyDeltas - harakatlarni kalit böyiça yig'adi: receipt +, expense -, hammasi sign'ga köpaytiriladi (+1 - yozildi,
// -1 - öçirildi). Natija kaliti - BalanceKey.Hash().
func keyDeltas(form RegisterKeys, rd *metadata.RegisterDef, recs []Record, resources []string, sign int) (map[string]*KeyDelta, []string, error) {
	byHash := map[string]*KeyDelta{}
	var order []string
	for _, r := range recs {
		k := form.Key(rd, r.Fields)
		h := k.Hash()
		a := byHash[h]
		if a == nil {
			a = &KeyDelta{Key: k, Delta: map[string]decimal.Decimal{}}
			byHash[h] = a
			order = append(order, h)
		}
		s := int64(sign)
		if kind, _ := r.Fields["movement_kind"].(string); kind == "expense" {
			s = -s
		}
		for _, res := range resources {
			v, err := toDecimal(r.Fields[res])
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", res, err)
			}
			a.Delta[res] = a.Delta[res].Add(v.Mul(decimal.NewFromInt(s)))
		}
	}
	return byHash, order, nil
}

// DecreasingKeys - shu amal qaysi kalitlarda biror resurs qoldig'ini KAMAYTIRADI (BalanceKey.Hash() -> true).
// Bekor qiliş şarti (document.Unpost, 2026-12-19): qoldiqni faqat oşiradigan bekor qiliş (sotuvni, çiqimni bekor
// qiliş) keyingi hujjatni buzmaydi - u keyingi hujjatlarning tovarini tortib olmaydi.
func DecreasingKeys(keys RegisterKeys, rd *metadata.RegisterDef, recs []Record, resources []string, sign int) (map[string]bool, error) {
	byHash, _, err := keyDeltas(keys, rd, recs, resources, sign)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(byHash))
	for h, a := range byHash {
		for _, res := range resources {
			if a.Delta[res].IsNegative() {
				out[h] = true
				break
			}
		}
	}
	return out, nil
}

func describeKey(k BalanceKey) string {
	names := make([]string, 0, len(k.Dims))
	for n := range k.Dims {
		names = append(names, n)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, n := range names {
		parts = append(parts, fmt.Sprintf("%s=%v", n, k.Dims[n]))
	}
	return strings.Join(parts, ", ")
}

// ActiveNonNegative - `non_negative` qoidalaridan HOZIR amal qiladiganlari (resurs nomlari): `unless` konstantasi
// yoqilgan bo'lsa resurs chiqarib tashlanadi (2026-12-19; 1C UT "Контролировать остатки" sozlamasi kabi). Konstanta
// bazada berilmagan bo'lsa - uning `default` qiymati, u ham yo'q bo'lsa - o'chiq (tekshiruv ishlaydi).
func ActiveNonNegative(ctx context.Context, store Engine, rules []metadata.NonNegativeRule) ([]string, error) {
	var out []string
	var row map[string]any
	loaded := false
	for _, r := range rules {
		if r.Unless == "" {
			out = append(out, r.Resource)
			continue
		}
		if !loaded {
			recs, err := store.Find(ctx, Query{Table: metadata.ConstantsTable, Where: []Condition{{Column: "id", Op: OpEq, Value: metadata.ConstantsRowID}}})
			if err != nil {
				return nil, fmt.Errorf("konstantalarni o'qish: %w", err)
			}
			if len(recs) > 0 {
				row = recs[0].Fields
			}
			loaded = true
		}
		on := false
		switch v := row[r.Unless].(type) {
		case bool:
			on = v
		case int64:
			on = v != 0
		case nil:
			on = r.UnlessDefault
		}
		if !on {
			out = append(out, r.Resource)
		}
	}
	return out, nil
}
