package posting

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// dbAccounts — businesslogic.AccountResolver'ning bazadagi hisoblar rejasi
// jadvali (chart_<Nom>) ustidagi implementatsiyasi (2026-09-18, hisoblar
// rejasi 1C modeli): oldindan belgilangan (sxemadan seed qilingan) VA
// buxgalter dasturda qo'shgan hisoblarni birdek topadi. Har chart bitta
// urinish davomida bir marta o'qiladi (keshlanadi).
type dbAccounts struct {
	ctx    context.Context
	reg    *metadata.SchemaRegistry
	store  storage.Engine
	charts map[string]*chartIndex
}

type chartIndex struct {
	byName, byCode, byID map[string]businesslogic.AccountInfo
}

func newDBAccounts(ctx context.Context, reg *metadata.SchemaRegistry, store storage.Engine) *dbAccounts {
	return &dbAccounts{ctx: ctx, reg: reg, store: store, charts: map[string]*chartIndex{}}
}

// NewAccountResolver — bazadagi hisoblar rejasi ustidagi resolver (api paketi
// uchun: ledger balans so'rovida hisob nom, kod yoki ID bilan berilishi
// mumkin). Bitta so'rov davomida ishlatiladi — kesh yangilanmaydi.
func NewAccountResolver(ctx context.Context, reg *metadata.SchemaRegistry, store storage.Engine) businesslogic.AccountResolver {
	return newDBAccounts(ctx, reg, store).resolve
}

// resolve — businesslogic.AccountResolver: ref nom, kod yoki ID bo'yicha
// (shu tartibda) qidiriladi.
func (d *dbAccounts) resolve(chart, ref string) (businesslogic.AccountInfo, bool, error) {
	idx, err := d.index(chart)
	if err != nil {
		return businesslogic.AccountInfo{}, false, err
	}
	if a, ok := idx.byName[ref]; ok {
		return a, true, nil
	}
	if a, ok := idx.byCode[ref]; ok {
		return a, true, nil
	}
	if a, ok := idx.byID[strings.ToLower(ref)]; ok {
		return a, true, nil
	}
	return businesslogic.AccountInfo{}, false, nil
}

func (d *dbAccounts) index(chart string) (*chartIndex, error) {
	if idx, ok := d.charts[chart]; ok {
		return idx, nil
	}
	if _, ok := d.reg.ChartsOfAccounts[chart]; !ok {
		return nil, fmt.Errorf("noma'lum hisoblar rejasi %q", chart)
	}
	recs, err := d.store.Find(d.ctx, storage.Query{Table: postgres.ChartTable(chart)})
	if err != nil {
		return nil, fmt.Errorf("hisoblar rejasi %q o'qilmadi: %w", chart, err)
	}
	idx := &chartIndex{
		byName: make(map[string]businesslogic.AccountInfo, len(recs)),
		byCode: make(map[string]businesslogic.AccountInfo, len(recs)),
		byID:   make(map[string]businesslogic.AccountInfo, len(recs)),
	}
	for _, r := range recs {
		a, err := AccountInfoFromRecord(r)
		if err != nil {
			return nil, fmt.Errorf("hisoblar rejasi %q: %w", chart, err)
		}
		if a.Name != "" {
			idx.byName[a.Name] = a
		}
		idx.byCode[a.Code] = a
		idx.byID[a.ID] = a
	}
	d.charts[chart] = idx
	return idx, nil
}

// VerifyEntrySides - yozilgan provodkalar hisoblarning HOZIRGI belgisiga mosmi. Hisoblar tranzaksiyadan oldin öqiladi, şu
// orada sxema yangilaniş (▶) hisobni balansdan taşqari qilgan bölişi mumkin. Yozişdan KEYIN çaqiriladi: PostgreSQL'da belgi
// almaştirayotgan tranzaksiya jurnalni qulflaydi, demak provodka yo uning tekşiruviga körinadi, yo bu yerda yangi belgini köradi.
func VerifyEntrySides(ctx context.Context, tx storage.Tx, reg *metadata.SchemaRegistry, ledger string, recs []storage.Record) error {
	if len(recs) == 0 {
		return nil
	}
	ar, ok := reg.AccountingRegister(ledger)
	if !ok { // jurnal şu orada sxemadan olib taşlangan: tekşirib bölmaydigan provodka yozilmasin
		return fmt.Errorf("buxgalteriya registri %q sxemada yöq: provodkalar yozilmadi", ledger)
	}
	rd, err := storage.ReaderOf(tx) // öqib bölmasa tekşirilmagan provodka jimgina ötib ketmasin
	if err != nil {
		return err
	}
	id := func(v any) string {
		if v == nil {
			return ""
		}
		return strings.ToLower(fmt.Sprint(v))
	}
	var ids []string
	seen := map[string]bool{"": true}
	for _, r := range recs {
		for _, col := range []string{"debit_account", "credit_account"} {
			if a := id(r.Fields[col]); !seen[a] {
				seen[a] = true
				ids = append(ids, a)
			}
		}
	}
	accounts := map[string]*businesslogic.AccountInfo{}
	for part := range slices.Chunk(ids, 500) {
		rows, err := rd.Find(ctx, storage.Query{Table: postgres.ChartTable(ar.Chart().Name), Where: []storage.Condition{{Column: "id", Op: storage.OpIn, Value: part}}})
		if err != nil {
			return fmt.Errorf("hisoblar rejasi %q öqilmadi: %w", ar.Chart().Name, err)
		}
		for _, r := range rows {
			a, err := AccountInfoFromRecord(r)
			if err != nil {
				return err
			}
			accounts[a.ID] = &a
		}
	}
	for _, r := range recs {
		if err := businesslogic.CheckEntrySides(ledger, accounts[id(r.Fields["debit_account"])], accounts[id(r.Fields["credit_account"])]); err != nil {
			return err
		}
	}
	return nil
}

// AccountInfoFromRecord — chart_<Nom> jadvali qatorini AccountInfo'ga
// aylantiradi (api paketi ham shuni ishlatadi — bir xil talqin).
func AccountInfoFromRecord(r storage.Record) (businesslogic.AccountInfo, error) {
	a := businesslogic.AccountInfo{ID: strings.ToLower(r.ID)}
	a.Name, _ = r.Fields["name"].(string)
	a.Code, _ = r.Fields["code"].(string)
	a.IsGroup, _ = r.Fields["is_group"].(bool)
	a.IsActive, _ = r.Fields["is_active"].(bool)
	a.OffBalance, _ = r.Fields["off_balance"].(bool) // ustun faqat rejada balansdan taşqari hisob bölsa bor
	if raw, _ := r.Fields["required_subconto"].(string); raw != "" {
		if err := json.Unmarshal([]byte(raw), &a.RequiredSubconto); err != nil {
			return businesslogic.AccountInfo{}, fmt.Errorf("hisob %s: required_subconto JSON emas: %w", a.Code, err)
		}
	}
	return a, nil
}
