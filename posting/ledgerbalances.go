package posting

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// ledgerReads — skript `ledger_balances.<Ledger>.get({account})` orqali o'qigan hisob qoldiqlari (2026-10-02).
// balanceReads bilan bir xil tamoyil (o'qish tranzaksiyasiz -> hisoblar qulflanadi -> tranzaksiya ichida qayta o'qiladi ->
// farq bo'lsa Smart Retry). Qulf kaliti lockKeysForLedgers bilan BIR XIL (ledgerLockPrefix + ledger, {"account": id}).
type ledgerReads struct {
	ctx      context.Context
	reg      *metadata.SchemaRegistry
	store    storage.Engine
	accounts *dbAccounts

	order   []string                         // "ledger\x00id" birinchi o'qish tartibida
	ledgers map[string]string                // order kaliti -> ledger nomi
	ids     map[string]string                // order kaliti -> hisob ID
	seen    map[string]storage.LedgerBalance // order kaliti -> skript ko'rgan balans
	found   map[string]bool                  // order kaliti -> balans topilgan (provodka bor)
	cache   map[string]map[string]string
}

func newLedgerReads(ctx context.Context, reg *metadata.SchemaRegistry, store storage.Engine, accounts *dbAccounts) *ledgerReads {
	return &ledgerReads{ctx: ctx, reg: reg, store: store, accounts: accounts,
		ledgers: map[string]string{}, ids: map[string]string{}, seen: map[string]storage.LedgerBalance{}, found: map[string]bool{}, cache: map[string]map[string]string{}}
}

func ledgerResourceNames(ar *metadata.AccountingRegisterDef) []string {
	out := make([]string, len(ar.Resources))
	for i, f := range ar.Resources {
		out[i] = f.Name
	}
	return out
}

// read — businesslogic.LedgerBalanceReader.
func (l *ledgerReads) read(ledger, ref string) (map[string]string, error) {
	ar, ok := l.reg.AccountingRegister(ledger)
	if !ok || ar.Chart() == nil {
		return nil, fmt.Errorf("noma'lum yoki hisoblar rejasiz buxgalteriya registri %q", ledger)
	}
	info, found, err := l.accounts.resolve(ar.Chart().Name, ref)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("hisoblar rejasi %q'da %q hisob yo'q", ar.Chart().Name, ref)
	}
	id := strings.ToLower(info.ID)
	key := ledger + "\x00" + id
	if got, ok := l.cache[key]; ok {
		return copyResources(got), nil
	}
	bal, err := l.store.BatchGetLedgerBalances(l.ctx, storage.LedgerBalanceQuery{Ledger: ledger, Resources: ledgerResourceNames(ar), Accounts: []string{id}})
	if err != nil {
		return nil, fmt.Errorf("hisob qoldig'ini o'qishda xato: %w", err)
	}
	got := map[string]string{}
	lb, has := bal[id]
	if !has { // backend kalit sifatida boshqa registrda yozishi mumkin — yagona elementni olamiz
		for _, v := range bal {
			lb, has = v, true
		}
	}
	if has {
		for _, f := range ar.Resources {
			got[f.Name], got[f.Name+"_debit"], got[f.Name+"_credit"] = lb.Net[f.Name], lb.Debit[f.Name], lb.Credit[f.Name]
		}
	}
	l.order = append(l.order, key)
	l.ledgers[key], l.ids[key], l.seen[key], l.found[key] = ledger, id, lb, has
	l.cache[key] = got
	return copyResources(got), nil
}

// lockKeys — o'qilgan har bir hisob uchun qulf (provodka yozuvchi lockKeysForLedgers bilan bir xil kalit).
func (l *ledgerReads) lockKeys() []storage.LockKey {
	var out []storage.LockKey
	for _, k := range l.order {
		out = append(out, storage.LockKey{Register: ledgerLockPrefix + l.ledgers[k], Key: storage.BalanceKey{Dims: map[string]any{"account": l.ids[k]}}})
	}
	return out
}

// changed — qulfdan KEYIN tranzaksiya ichida qayta o'qiydi; skript ko'rgan qiymatdan farq bo'lsa true (Smart Retry).
func (l *ledgerReads) changed(ctx context.Context, tx storage.Tx) (bool, error) {
	for _, k := range l.order {
		ar, ok := l.reg.AccountingRegister(l.ledgers[k])
		if !ok {
			return false, fmt.Errorf("micro-check: noma'lum buxgalteriya registri %q", l.ledgers[k])
		}
		fresh, err := tx.BatchGetLedgerBalances(ctx, storage.LedgerBalanceQuery{Ledger: l.ledgers[k], Resources: ledgerResourceNames(ar), Accounts: []string{l.ids[k]}})
		if err != nil {
			return false, fmt.Errorf("micro-check (ledger_balances.%s): %w", l.ledgers[k], err)
		}
		cur, has := fresh[l.ids[k]]
		if !has {
			for _, v := range fresh {
				cur, has = v, true
			}
		}
		if has != l.found[k] {
			return true, nil
		}
		if has {
			for _, f := range ar.Resources {
				if cur.Net[f.Name] != l.seen[k].Net[f.Name] || cur.Debit[f.Name] != l.seen[k].Debit[f.Name] || cur.Credit[f.Name] != l.seen[k].Credit[f.Name] {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

// list - businesslogic.LedgerBalanceLister (B57): hisobning subkonto kesimidagi qoldiqlari asOf sanasiga
// (ListLedgerTurnover'ning yakuniy qoldig'i, nol qatorlarsiz). Hisob read() orqali ham o'qiladi - shunda u
// qulflanadi va tranzaksiya ichida qayta tekshiriladi (o'zgarsa Smart Retry).
func (l *ledgerReads) list(ledger, ref string, asOf *time.Time) ([]businesslogic.LedgerSubcontoBalance, error) {
	if _, err := l.read(ledger, ref); err != nil {
		return nil, err
	}
	ar, _ := l.reg.AccountingRegister(ledger)
	info, _, err := l.accounts.resolve(ar.Chart().Name, ref)
	if err != nil {
		return nil, err
	}
	rows, err := l.store.ListLedgerTurnover(l.ctx, storage.LedgerTurnoverQuery{
		Ledger: ledger, Resources: ledgerResourceNames(ar), Accounts: []string{strings.ToLower(info.ID)},
		SubcontoBy: info.RequiredSubconto, To: asOf, HideZero: true,
	})
	if err != nil {
		return nil, fmt.Errorf("hisob qoldiqlarini o'qishda xato: %w", err)
	}
	out := make([]businesslogic.LedgerSubcontoBalance, 0, len(rows))
	for _, r := range rows {
		sub := map[string]string{}
		for k, v := range r.Subconto {
			if v != "" {
				sub[k] = v
			}
		}
		out = append(out, businesslogic.LedgerSubcontoBalance{Subconto: sub, Net: r.Closing})
	}
	return out, nil
}
