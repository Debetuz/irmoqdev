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

// PastChange - PastShortages uçun amalning harakatlari.
type PastChange struct {
	Added   []Record
	Removed []Record   // öçirilganlari (bekor qiliş, tahrirdagi eski mazmun); Added bilan bir xil şaklda
	Date    *time.Time // hujjat sanasi: Added kamaytirgan kalitlar şu paytda ham tekşiriladi; nil - kerak emas
}

// PastShortages - amal ötdi (hozirgi qoldiq yetadi), lekin oldingi sanalarda qoldiq yetmaydi. Bu rad etiş emas, ogohlantiriş.
// Çaqirilganda harakatlar allaqaçon yozilgan va öçirilgan bölişi kerak. Ikki holat:
//   - c.Date: yangi harakat kamaytirgan kalit hujjat SANASIDA (şu payt ham kiradi) minusda - kirim keyinroq yozilgan (0.59).
//     Minus oldin bor bölsa ham aytiladi: hujjatning özi hali ham kirimdan oldin turibdi;
//   - c.Removed: qoldiq avvalgidan kam bölib qolgan vaqt oralig'ida minus bor (O31). Kirim bekor qilinsa oraliq uning
//     sanasidan oxirigaça, sanasi keyinga surilsa - eski sanadan yangisigaça. ShortageError.At - minus boşlangan payt.
//     Bu amal çuqurlaştirmagan minus aytilmaydi.
func PastShortages(ctx context.Context, tx Tx, keys RegisterKeys, rd *metadata.RegisterDef, resources []string, c PastChange) ([]*ShortageError, error) {
	var out []*ShortageError
	if c.Date != nil {
		var err error
		if out, err = findShortages(ctx, tx, keys, rd, resources, c.Added, 1, c.Date, nil); err != nil {
			return nil, err
		}
	}
	if len(resources) == 0 || len(c.Removed) == 0 {
		return out, nil
	}
	told := map[string]bool{}
	name := func(k BalanceKey, res string) string { return res + "|" + k.Hash() }
	for _, s := range out {
		k := BalanceKey{Dims: make(map[string]any, len(s.Dims))}
		for _, d := range s.Dims {
			k.Dims[d.Name] = d.Value
		}
		told[name(k, s.Resource)] = true
	}
	drops, err := balanceDrops(keys, rd, resources, c)
	if err != nil {
		return nil, fmt.Errorf("registr %q: %w", rd.Name, err)
	}
	for _, d := range drops { // vaqt tartibida: kalitning eng erta minusi aytiladi
		var ask []BalanceKey
		for _, k := range d.keys {
			if !told[name(k, d.resource)] {
				ask = append(ask, k)
			}
		}
		found, err := balancesOf(ask, func(part []BalanceKey) (map[string]Balance, error) {
			return tx.FirstNegative(ctx, NegativeQuery{Register: rd.Name, Resource: d.resource, Keys: part, From: d.from, To: d.to})
		})
		if err != nil {
			return nil, fmt.Errorf("registr %q: qoldiqni öqiş: %w", rd.Name, err)
		}
		for i, b := range found {
			v, err := balanceOf(b, d.resource)
			if err != nil {
				return nil, fmt.Errorf("registr %q: %w", rd.Name, err)
			}
			if v.IsNegative() {
				told[name(ask[i], d.resource)] = true
				s := shortageOf(rd, ask[i], d.resource, v)
				s.At = b.At
				out = append(out, s)
			}
		}
	}
	return out, nil
}

// balanceDrop - keys ning resource qoldig'i [from, to) oralig'ida amaldan oldingisidan kam.
type balanceDrop struct {
	resource string
	keys     []BalanceKey
	from     time.Time
	to       *time.Time
}

// balanceDrops - amal qaysi oraliqlarda qoldiqni kamaytirgan: harakatlar sanalari böyiça yig'ilib boradigan farq manfiy
// bölgan joylar. Bir xil oraliqdagi kalitlar bitta sörov uçun birga.
func balanceDrops(form RegisterKeys, rd *metadata.RegisterDef, resources []string, c PastChange) ([]*balanceDrop, error) {
	type part struct{ added, removed []Record }
	byTime := map[time.Time]*part{}
	var times []time.Time
	at := func(r Record) *part {
		t, _ := r.Fields["period"].(time.Time)
		t = t.UTC()
		if byTime[t] == nil {
			byTime[t] = &part{}
			times = append(times, t)
		}
		return byTime[t]
	}
	for _, r := range c.Added {
		p := at(r)
		p.added = append(p.added, r)
	}
	for _, r := range c.Removed {
		p := at(r)
		p.removed = append(p.removed, r)
	}
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })

	type line struct {
		key   BalanceKey
		sum   map[string]decimal.Decimal
		since map[string]time.Time // farq qaçondan beri manfiy
	}
	lines := map[string]*line{}
	var order []string
	groups := map[string]*balanceDrop{}
	var out []*balanceDrop
	drop := func(res string, k BalanceKey, from time.Time, to *time.Time) {
		id := res + "|" + from.Format(time.RFC3339Nano)
		if to != nil {
			id += "|" + to.Format(time.RFC3339Nano)
		}
		if groups[id] == nil {
			groups[id] = &balanceDrop{resource: res, from: from, to: to}
			out = append(out, groups[id])
		}
		groups[id].keys = append(groups[id].keys, k)
	}
	for _, t := range times {
		for _, side := range []struct {
			recs []Record
			sign int
		}{{byTime[t].added, 1}, {byTime[t].removed, -1}} {
			byHash, hashes, err := keyDeltas(form, rd, side.recs, resources, side.sign)
			if err != nil {
				return nil, err
			}
			for _, h := range hashes {
				l := lines[h]
				if l == nil {
					l = &line{key: byHash[h].Key, sum: map[string]decimal.Decimal{}, since: map[string]time.Time{}}
					lines[h] = l
					order = append(order, h)
				}
				for res, d := range byHash[h].Delta {
					l.sum[res] = l.sum[res].Add(d)
				}
			}
		}
		for _, h := range order {
			l := lines[h]
			for _, res := range resources {
				from, open := l.since[res]
				switch neg := l.sum[res].IsNegative(); {
				case neg && !open:
					l.since[res] = t
				case !neg && open:
					delete(l.since, res)
					drop(res, l.key, from, &t)
				}
			}
		}
	}
	for _, h := range order {
		for _, res := range resources {
			if from, open := lines[h].since[res]; open {
				drop(res, lines[h].key, from, nil)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].from.Before(out[j].from) })
	return out, nil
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
			v, err := balanceOf(balances[i], res)
			if err != nil {
				return nil, fmt.Errorf("registr %q: %w", register, err)
			}
			if v.IsNegative() {
				out = append(out, shortageOf(rd, keys[i], res, v))
			}
		}
	}
	return out, nil
}

func balanceOf(b Balance, res string) (decimal.Decimal, error) {
	s := b.Resources[res]
	if s == "" {
		return decimal.Zero, nil
	}
	v, err := decimal.NewFromString(s)
	if err != nil {
		return v, fmt.Errorf("%s: qoldiq %q: %w", res, s, err)
	}
	return v, nil
}

func shortageOf(rd *metadata.RegisterDef, key BalanceKey, res string, balance decimal.Decimal) *ShortageError {
	kv := make([]KeyValue, 0, len(rd.Dimensions))
	for _, d := range rd.Dimensions {
		kv = append(kv, KeyValue{Name: d.Name, Value: key.Dims[d.Name]})
	}
	return &ShortageError{Register: rd.Name, Dims: kv, Resource: res, Missing: balance.Neg(),
		Err: fmt.Errorf("%w: registr %s, %s: %s qoldig'i %s bo'lib qoladi - manfiy bo'lishi mumkin emas (non_negative)",
			ErrInsufficientStock, rd.Name, describeKey(key), res, balance.String())}
}

// balanceChunk - bitta sörovdagi kalitlar soni. Böş ixtiyoriy ölçovli kalitda şart "(...) OR (...)" zanjiri böladi, SQLite
// esa ifoda çuqurligini 1000 bilan çeklaydi.
const balanceChunk = 200

// keyBalances - q.Keys tartibidagi qoldiqlar, har kalitga alohida sörov yubormasdan (0.61). Harakati yöq kalit - böş Balance.
func keyBalances(ctx context.Context, tx Tx, q BalanceQuery) ([]Balance, error) {
	return balancesOf(q.Keys, func(part []BalanceKey) (map[string]Balance, error) {
		q.Keys = part
		return tx.BatchGetBalances(ctx, q)
	})
}

// balancesOf - ask javoblari keys tartibida, balanceChunk tadan. Javobda yöq kalit - böş Balance.
//
// Dvigatel natijani söralgan kalit bilan qaytaradi (RegisterKeys.BalancesByKey). Qiymat turi boşqaça bölib (masalan butun
// son matn bilan berilgan) heç bir söralgan kalitga mos kelmagan qator qolsa, topilmagan kalitlar bittalab qayta söraladi:
// bitta kalitli sörovda moslaştiriş kerak emas. Aks holda topilmagani - haqiqatan harakatsiz. Bu yerda qiymatni özgartirib
// (yaxlitlab) qayta qidiriş mumkin emas: SQLite'da yonma-yon ikki vaqt - ikki kalit, qöşnining qoldig'i olinib qolardi.
func balancesOf(keys []BalanceKey, ask func([]BalanceKey) (map[string]Balance, error)) ([]Balance, error) {
	out := make([]Balance, len(keys))
	for from := 0; from < len(keys); from += balanceChunk {
		part := keys[from:min(from+balanceChunk, len(keys))]
		got, err := ask(part)
		if err != nil {
			return nil, err
		}
		if len(part) == 1 {
			for _, b := range got {
				out[from] = b
			}
			continue
		}
		used := make(map[string]bool, len(got))
		var missed []int
		for i, k := range part {
			h := k.Hash()
			b, ok := got[h]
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
			res, err := ask(part[i : i+1])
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
