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
// KAMAYTIRGAN kalitlarning jorij qoldig'i öqiladi va biror resurs manfiy bölsa ErrInsufficientStock qaytadi -
// çaqiruvçi tranzaksiyani bekor qiladi.
//
// Faqat kamaytirilgan kalit tekşiriladi: qoldig'i allaqaçon manfiy bölgan kalitga kirim (yoki çiqimni bekor qiliş)
// rad etilmaydi - aks holda xatoni tuzatiş ham mumkin bölmay qolardi.
//
// recs - shu amalning harakatlari (o'lçovlar, movement_kind, resurslar); sign: +1 - yozildi, -1 - öçirildi.
// dims - registr o'lçovlari (kalit). Kalitlar çaqiruvçi tomonidan allaqaçon qulflangan bölişi kerak.
func CheckNonNegative(ctx context.Context, tx Tx, register string, dims, resources []string, recs []Record, sign int) error {
	return CheckNonNegativeReplacing(ctx, tx, register, dims, resources, recs, sign, nil)
}

// CheckNonNegativeReplacing - CheckNonNegative, lekin şu amal replaced harakatlarni recs bilan ALMAŞTIRADI
// (ötkazilgan hujjatni tahrirlab qayta ötkaziş: eski harakatlar oldingi tranzaksiyada tekşiruvsiz öçirilgan).
// Kalitga taʼsir - yangi minus eski: kirim 10 dan 5 ga tuşirilsa yoki boşqa omborga köçirilsa, yangi harakatlar
// heç narsani kamaytirmaydi, lekin eski kalit qoldig'i kamayadi - u ham tekşiriladi (2026-12-27 sinovi: sotilgan
// tovarning kirimini kamaytiriş qoldiqni manfiyga tuşirar edi).
func CheckNonNegativeReplacing(ctx context.Context, tx Tx, register string, dims, resources []string, recs []Record, sign int, replaced []Record) error {
	short, err := findShortages(ctx, tx, register, dims, resources, recs, sign, nil, replaced)
	if err != nil {
		return err
	}
	if len(short) > 0 {
		return short[0]
	}
	return nil
}

// PastShortages - CheckNonNegative savoli hujjat SANASIDAGI qoldiq uçun (0.59): recs kamaytirgan kalitlardan qaysi
// biri asOf paytida (şu payt ham kiradi) manfiy. Bu rad etiş emas, ogohlantiriş: joriy qoldiq yetadi, lekin kirim
// keyinroq yozilgan. Hammasi qaytadi; tartibi - harakatlar tartibi.
func PastShortages(ctx context.Context, tx Tx, register string, dims, resources []string, recs []Record, asOf time.Time) ([]*ShortageError, error) {
	return findShortages(ctx, tx, register, dims, resources, recs, 1, &asOf, nil)
}

// findShortages - recs kamaytirgan kalitlarning manfiy qoldiqlari; asOf nil - joriy qoldiq (birinçisi topilgaç töxtaydi).
// replaced - şu amal almaştirgan (allaqaçon öçirilgan) harakatlar: ularning taʼsiri teskari işora bilan qöşiladi.
func findShortages(ctx context.Context, tx Tx, register string, dims, resources []string, recs []Record, sign int, asOf *time.Time, replaced []Record) ([]*ShortageError, error) {
	if len(resources) == 0 || (len(recs) == 0 && len(replaced) == 0) {
		return nil, nil
	}
	byHash, order, err := keyDeltas(recs, dims, resources, sign)
	if err != nil {
		return nil, fmt.Errorf("registr %q: %w", register, err)
	}
	if len(replaced) > 0 {
		oldBy, oldOrder, err := keyDeltas(replaced, dims, resources, -sign)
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
	var out []*ShortageError
	// Har kalit alohida söraladi: natija xaritasining kaliti bazadan öqilgan o'lçov qiymatlaridan hisoblanadi va
	// turi (masalan sana) çaqiruvçidagidan farq qilişi mumkin - bitta kalitli sörovda moslaştiriş kerak emas.
	for i, h := range hashes {
		bal, err := tx.BatchGetBalances(ctx, BalanceQuery{Register: register, Resources: resources, Keys: []BalanceKey{keys[i]}, AsOf: asOf})
		if err != nil {
			return nil, fmt.Errorf("registr %q: qoldiqni öqiş: %w", register, err)
		}
		var b Balance
		for _, x := range bal {
			b = x
		}
		for _, res := range resources {
			if !byHash[h].Delta[res].IsNegative() {
				continue
			}
			v := decimal.Zero
			if s, ok := b.Resources[res]; ok && s != "" {
				if v, err = decimal.NewFromString(s); err != nil {
					return nil, fmt.Errorf("registr %q: %s: qoldiq %q: %w", register, res, s, err)
				}
			}
			if v.IsNegative() {
				kv := make([]KeyValue, 0, len(dims))
				for _, d := range dims {
					kv = append(kv, KeyValue{Name: d, Value: keys[i].Dims[d]})
				}
				out = append(out, &ShortageError{Register: register, Dims: kv, Resource: res, Missing: v.Neg(),
					Err: fmt.Errorf("%w: registr %s, %s: %s qoldig'i %s bo'lib qoladi - manfiy bo'lishi mumkin emas (non_negative)",
						ErrInsufficientStock, register, describeKey(keys[i]), res, v.String())})
				if asOf == nil {
					return out, nil
				}
			}
		}
	}
	return out, nil
}

// KeyDelta - bitta kalit bo'yicha amalning qoldiqqa ishorali taʼsiri (resurs -> o'zgariş).
type KeyDelta struct {
	Key   BalanceKey
	Delta map[string]decimal.Decimal
}

// keyDeltas - harakatlarni kalit böyiça yig'adi: receipt +, expense -, hammasi sign'ga köpaytiriladi (+1 - yozildi,
// -1 - öçirildi). Natija kaliti - BalanceKey.Hash().
func keyDeltas(recs []Record, dims, resources []string, sign int) (map[string]*KeyDelta, []string, error) {
	byHash := map[string]*KeyDelta{}
	var order []string
	for _, r := range recs {
		k := BalanceKey{Dims: make(map[string]any, len(dims))}
		for _, d := range dims {
			k.Dims[d] = r.Fields[d]
		}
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
func DecreasingKeys(recs []Record, dims, resources []string, sign int) (map[string]bool, error) {
	byHash, _, err := keyDeltas(recs, dims, resources, sign)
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
