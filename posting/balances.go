package posting

import (
	"context"
	"fmt"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// balanceReads — bitta urinish davomida skript `balances.<Registr>.get(dims)`
// orqali o'qigan qoldiqlar (2026-09-16, qoldiq nazorati). 1C'dagi
// "Блокировка + контроль остатков" tamoyilining IRMOQ shakli: o'qish
// tranzaksiyasiz (skript tranzaksiyadan oldin ishlaydi), keyin o'qilgan
// kalitlar qulflanadi va qayta o'qiladi — farq bo'lsa Smart Retry.
type balanceReads struct {
	ctx   context.Context
	reg   *metadata.SchemaRegistry
	store storage.Engine

	registers []string                              // birinchi o'qish tartibida
	keys      map[string][]storage.BalanceKey       // registr -> kalitlar
	results   map[string]map[string]storage.Balance // registr -> hash -> o'qilgan qoldiq (topilganlari)
	cache     map[string]map[string]string          // registr+"\x00"+hash -> skriptga qaytgan natija

	// lists — `balances.X.list(filter)` o'qishlari (2026-12-01, FIFO), o'qish tartibida.
	lists     []listRead
	listCache map[string]int // registr+NUL+filtr hash -> lists indeksi

	ats     []atRead       // sanaga ko'ra qoldiqlar (2026-12-01, S3)
	atCache map[string]int // registr+NUL+hash+NUL+sana -> ats indeksi
}

// atRead — `balances.X.get(dims, sana)`: bitta kalit, bitta lahza.
type atRead struct {
	register string
	query    storage.BalanceQuery
	result   map[string]storage.Balance
}

// listRead — bitta `balances.X.list(filter)` o'qishi: qulfdan keyin AYNAN shu
// so'rov tranzaksiya ichida qayta bajariladi va natija solishtiriladi.
type listRead struct {
	register string
	filter   map[string]any
	query    storage.ListBalancesQuery
	rows     []storage.BalanceRow
}

func newBalanceReads(ctx context.Context, reg *metadata.SchemaRegistry, store storage.Engine) *balanceReads {
	return &balanceReads{
		ctx:     ctx,
		reg:     reg,
		store:   store,
		keys:    map[string][]storage.BalanceKey{},
		results: map[string]map[string]storage.Balance{},
		cache:   map[string]map[string]string{},

		listCache: map[string]int{},
		atCache:   map[string]int{},
	}
}

// list — businesslogic.BalanceLister. Filtr (qism-kalit) bo'yicha barcha
// nolmas qoldiq qatorlari; bir xil filtr takror so'ralsa keshdan (bitta ijro
// ichida qoldiq o'zgarmas ko'rinadi).
func (b *balanceReads) list(register string, filter map[string]interface{}) ([]businesslogic.BalanceListRow, error) {
	rd, ok := b.reg.Register(register)
	if !ok {
		return nil, fmt.Errorf("noma'lum registr %q", register)
	}
	f := make(map[string]any, len(filter))
	for k, v := range filter {
		f[k] = v
	}
	cacheKey := register + "\x00" + storage.BalanceKey{Dims: f}.Hash()
	idx, ok := b.listCache[cacheKey]
	if !ok {
		dims := make([]string, len(rd.Dimensions))
		for i, d := range rd.Dimensions {
			dims[i] = d.Name
		}
		q := storage.ListBalancesQuery{
			Register:   register,
			Dimensions: dims,
			Resources:  resourceNames(rd),
			Filter:     f,
			HideZero:   true,
		}
		rows, err := b.store.ListBalances(b.ctx, q)
		if err != nil {
			return nil, fmt.Errorf("qoldiqlarni o'qishda xato: %w", err)
		}
		b.lists = append(b.lists, listRead{register: register, filter: f, query: q, rows: rows})
		idx = len(b.lists) - 1
		b.listCache[cacheKey] = idx
	}
	src := b.lists[idx].rows
	out := make([]businesslogic.BalanceListRow, len(src))
	for i, r := range src {
		d := make(map[string]interface{}, len(r.Dims))
		for k, v := range r.Dims {
			d[k] = v
		}
		out[i] = businesslogic.BalanceListRow{Dims: d, Resources: copyResources(r.Resources)}
	}
	return out, nil
}

// read — businesslogic.BalanceReader. Bir xil kalit takror so'ralsa bazaga
// qayta murojaat qilinmaydi: bitta skript ijrosi ichida qoldiq o'zgarmas
// ko'rinadi (aks holda ikki o'qish orasida boshqa hujjat o'tsa, skript bir
// kalit uchun ikki xil qiymat ko'rardi).
func (b *balanceReads) read(register string, dims map[string]interface{}) (map[string]string, error) {
	rd, ok := b.reg.Register(register)
	if !ok {
		return nil, fmt.Errorf("noma'lum registr %q", register)
	}
	key := storage.BalanceKey{Dims: make(map[string]any, len(dims))}
	for k, v := range dims {
		key.Dims[k] = v
	}
	cacheKey := register + "\x00" + key.Hash()
	if got, ok := b.cache[cacheKey]; ok {
		return copyResources(got), nil
	}

	bal, err := b.store.BatchGetBalances(b.ctx, storage.BalanceQuery{
		Register:  register,
		Resources: resourceNames(rd),
		Keys:      []storage.BalanceKey{key},
	})
	if err != nil {
		return nil, fmt.Errorf("qoldiqni o'qishda xato: %w", err)
	}
	if len(bal) > 1 {
		return nil, fmt.Errorf("bitta kalit uchun %d ta qoldiq qaytdi (kutilmagan holat)", len(bal))
	}

	if _, ok := b.results[register]; !ok {
		b.registers = append(b.registers, register)
		b.results[register] = map[string]storage.Balance{}
	}
	b.keys[register] = append(b.keys[register], key)
	got := map[string]string{}
	// Natija kaliti — backend hisoblagan hash; bitta kalit so'ralgani uchun
	// yagona elementni olamiz (hash ko'rinishiga bog'lanmaslik uchun).
	for h, v := range bal {
		b.results[register][h] = v
		got = copyResources(v.Resources)
	}
	b.cache[cacheKey] = got
	return copyResources(got), nil
}

// lockKeys — o'qilgan har bir kalit uchun LockKey (registr harakatlari bilan
// bir xil nom maydoni: harakat yozilgan va o'qilgan bir xil kalit bitta qulf).
// readAt — sanaga ko'ra qoldiq (S3). Kalit qulf ro'yxatiga qo'shiladi va tranzaksiya ichida o'sha
// sana bilan qayta o'qiladi (orqa sanadagi harakatlar ham qulf ostida bo'lsin).
func (b *balanceReads) readAt(register string, dims map[string]interface{}, asOf time.Time) (map[string]string, error) {
	rd, ok := b.reg.Register(register)
	if !ok {
		return nil, fmt.Errorf("noma'lum registr %q", register)
	}
	key := storage.BalanceKey{Dims: make(map[string]any, len(dims))}
	for k, v := range dims {
		key.Dims[k] = v
	}
	cacheKey := register + "\x00" + key.Hash() + "\x00" + asOf.Format(time.RFC3339Nano)
	idx, ok := b.atCache[cacheKey]
	if !ok {
		at := asOf
		q := storage.BalanceQuery{Register: register, Resources: resourceNames(rd), Keys: []storage.BalanceKey{key}, AsOf: &at}
		bal, err := b.store.BatchGetBalances(b.ctx, q)
		if err != nil {
			return nil, fmt.Errorf("qoldiqni o'qishda xato: %w", err)
		}
		b.ats = append(b.ats, atRead{register: register, query: q, result: bal})
		idx = len(b.ats) - 1
		b.atCache[cacheKey] = idx
	}
	got := map[string]string{}
	for _, v := range b.ats[idx].result {
		got = copyResources(v.Resources)
	}
	return got, nil
}

func (b *balanceReads) lockKeys() []storage.LockKey {
	var out []storage.LockKey
	for _, r := range b.registers {
		rd, _ := b.reg.Register(r)
		for _, k := range b.keys[r] {
			key := k
			if rd != nil {
				key = storage.BalanceKey{Dims: rd.LockKeyDims(k.Dims)}
			}
			out = append(out, storage.LockKey{Register: r, Key: key})
		}
	}
	for _, a := range b.ats {
		if rd, ok := b.reg.Register(a.register); ok {
			out = append(out, storage.LockKey{Register: a.register, Key: storage.BalanceKey{Dims: rd.LockKeyDims(a.query.Keys[0].Dims)}})
		}
	}
	// list() filtri qulf kalitini to'liq qamraydi (businesslogic tekshiradi).
	for _, l := range b.lists {
		rd, ok := b.reg.Register(l.register)
		if !ok {
			continue
		}
		out = append(out, storage.LockKey{Register: l.register, Key: storage.BalanceKey{Dims: rd.LockKeyDims(l.filter)}})
	}
	return out
}

// changed — qulfdan KEYIN o'qilgan kalitlarni tranzaksiya ichida qayta o'qiydi;
// skript ko'rgan qiymatdan farq bo'lsa true (Smart Retry).
func (b *balanceReads) changed(ctx context.Context, tx storage.Tx) (bool, error) {
	for _, r := range b.registers {
		rd, ok := b.reg.Register(r)
		if !ok {
			return false, fmt.Errorf("micro-check: noma'lum registr %q", r)
		}
		fresh, err := tx.BatchGetBalances(ctx, storage.BalanceQuery{
			Register:  r,
			Resources: resourceNames(rd),
			Keys:      b.keys[r],
		})
		if err != nil {
			return false, fmt.Errorf("micro-check (balances.%s): %w", r, err)
		}
		if !balancesEqual(b.results[r], fresh) {
			return true, nil
		}
	}
	for _, a := range b.ats {
		fresh, err := tx.BatchGetBalances(ctx, a.query)
		if err != nil {
			return false, fmt.Errorf("micro-check (balances.%s, sana): %w", a.register, err)
		}
		if !balancesEqual(a.result, fresh) {
			return true, nil
		}
	}
	for _, l := range b.lists {
		fresh, err := tx.ListBalances(ctx, l.query)
		if err != nil {
			return false, fmt.Errorf("micro-check (balances.%s.list): %w", l.register, err)
		}
		if !balanceRowsEqual(l.rows, fresh) {
			return true, nil
		}
	}
	return false, nil
}

// balanceRowsEqual — ikki ListBalances natijasi (tartib — o'lchovlar, backend
// bir xil) qator-ma-qator bir xilmi: o'lchov kaliti va resurslar decimal
// tengligi bilan.
func balanceRowsEqual(a, b []storage.BalanceRow) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if (storage.BalanceKey{Dims: a[i].Dims}).Hash() != (storage.BalanceKey{Dims: b[i].Dims}).Hash() {
			return false
		}
		if !resourcesEqual(a[i].Resources, b[i].Resources) {
			return false
		}
	}
	return true
}

func resourceNames(rd *metadata.RegisterDef) []string {
	out := make([]string, len(rd.Resources))
	for i, f := range rd.Resources {
		out[i] = f.Name
	}
	return out
}

func copyResources(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// resourcesEqual — resurslar matn ko'rinishi bo'yicha teng (balancesEqual bilan bir xil qoida: backend kanonik matn beradi).
func resourcesEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		if vb, ok := b[k]; !ok || va != vb {
			return false
		}
	}
	return true
}
