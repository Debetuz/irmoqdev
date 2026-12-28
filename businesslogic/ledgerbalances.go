package businesslogic

import (
	"fmt"
	"time"

	"github.com/d5/tengo/v2"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Provodka (buxgalteriya) registri qoldig'i — skriptda (2026-10-02):
//
//	cash := ledger_balances.Journal.get({account: "acc_cash"})   // hisob NOMI, kodi yoki ID
//	if cash.amount < need { reject("kassada mablag' yetmaydi") }  // amount = Net (debet − kredit)
//
// Natija: har resurs uchun `<res>` (Net = debet − kredit), `<res>_debit`, `<res>_credit` — Decimal; provodkasi yo'q hisob — nol.
// `balances.<Registr>.get` bilan bir xil intizom: o'qish tranzaksiyadan OLDIN, o'qilgan hisoblar qulflanadi va qayta tekshiriladi
// (farq bo'lsa Smart Retry) — qarang posting/ledgerbalances.go. businesslogic bazani bilmaydi: o'qishni chaqiruvchi beradi.

// LedgerBalanceReader — (ledger nomi, hisob ref) -> kalit ("<res>", "<res>_debit", "<res>_credit") -> kanonik decimal matn.
type LedgerBalanceReader func(ledger, account string) (map[string]string, error)

type ledgerBalancesNamespace struct {
	tengo.ObjectImpl
	reg    *metadata.SchemaRegistry
	reader LedgerBalanceReader
	lister LedgerBalanceLister
}

func (m *ledgerBalancesNamespace) TypeName() string   { return "ledger_balances" }
func (m *ledgerBalancesNamespace) String() string     { return "<ledger_balances>" }
func (m *ledgerBalancesNamespace) IsFalsy() bool      { return false }
func (m *ledgerBalancesNamespace) Copy() tengo.Object { return m }

func (m *ledgerBalancesNamespace) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok {
		return nil, tengo.ErrInvalidIndexType
	}
	ar, ok := m.reg.AccountingRegister(key.Value)
	if !ok {
		return nil, fmt.Errorf("businesslogic: ledger_balances.%s: noma'lum AccountingRegister", key.Value)
	}
	return &ledgerBalanceHandle{ar: ar, reader: m.reader, lister: m.lister}, nil
}

type ledgerBalanceHandle struct {
	tengo.ObjectImpl
	ar     *metadata.AccountingRegisterDef
	reader LedgerBalanceReader
	lister LedgerBalanceLister
}

func (h *ledgerBalanceHandle) TypeName() string   { return "ledger-balance-handle" }
func (h *ledgerBalanceHandle) String() string     { return fmt.Sprintf("<ledger_balances.%s>", h.ar.Name) }
func (h *ledgerBalanceHandle) IsFalsy() bool      { return false }
func (h *ledgerBalanceHandle) Copy() tengo.Object { return h }

func (h *ledgerBalanceHandle) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if ok && key.Value == "list" {
		return h.listFunc(), nil
	}
	if !ok || key.Value != "get" {
		return nil, fmt.Errorf("businesslogic: ledger_balances.%s: noma'lum metod (.get({account}) yoki .list({account, as_of}))", h.ar.Name)
	}
	return &tengo.UserFunction{Name: "get", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("businesslogic: ledger_balances.%s.get({account: ...}) 1 ta argument talab qiladi, %d ta berildi", h.ar.Name, len(args))
		}
		raw, err := mapArgToGo(args[0])
		if err != nil {
			return nil, fmt.Errorf("businesslogic: ledger_balances.%s.get: %w", h.ar.Name, err)
		}
		ref, _ := raw["account"].(string)
		if ref == "" || len(raw) != 1 {
			return nil, fmt.Errorf("businesslogic: ledger_balances.%s.get: aynan bitta maydon kerak: account (hisob nomi, kodi yoki ID)", h.ar.Name)
		}
		if h.reader == nil {
			return nil, fmt.Errorf("businesslogic: ledger_balances.%s.get: bu ijroda qoldiq o'qish imkoni yo'q (ScriptContext.LedgerBalances berilmagan)", h.ar.Name)
		}
		got, err := h.reader(h.ar.Name, ref)
		if err != nil {
			return nil, fmt.Errorf("businesslogic: ledger_balances.%s.get: %w", h.ar.Name, err)
		}
		out := make(map[string]tengo.Object, len(h.ar.Resources)*3)
		for _, res := range h.ar.Resources {
			for _, k := range []string{res.Name, res.Name + "_debit", res.Name + "_credit"} {
				v := decimal.Zero
				if s, ok := got[k]; ok {
					if v, err = decimal.NewFromString(s); err != nil {
						return nil, fmt.Errorf("businesslogic: ledger_balances.%s.get: %s decimal emas (%q): %w", h.ar.Name, k, s, err)
					}
				}
				out[k] = &Decimal{Value: v}
			}
		}
		return &tengo.ImmutableMap{Value: out}, nil
	}}, nil
}

func newLedgerBalancesGlobal(reg *metadata.SchemaRegistry, reader LedgerBalanceReader, lister LedgerBalanceLister) *ledgerBalancesNamespace {
	return &ledgerBalancesNamespace{reg: reg, reader: reader, lister: lister}
}

// LedgerSubcontoBalance - hisobning bitta subkonto kombinatsiyasi bo'yicha qoldig'i (B57).
type LedgerSubcontoBalance struct {
	Subconto map[string]string // hisob talab qiladigan subkonto turlari -> qiymat
	Net      map[string]string // resurs -> net (debet - kredit; manfiy = kredit qoldig'i), decimal matn
}

// LedgerBalanceLister - `ledger_balances.<L>.list({account, as_of})`: hisobning subkonto kesimidagi qoldiqlari
// (asOf nil - hozirgacha; qoldig'i nol, lekin aylanmasi bor qator ham keladi). Natija qulf ostida qayta tekşiriladi.
type LedgerBalanceLister func(ledger, account string, asOf *time.Time) ([]LedgerSubcontoBalance, error)

func (h *ledgerBalanceHandle) listFunc() *tengo.UserFunction {
	name := "ledger_balances." + h.ar.Name + ".list"
	return &tengo.UserFunction{Name: "list", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("businesslogic: %s({account, as_of}) 1 ta argument talab qiladi, %d ta berildi", name, len(args))
		}
		raw, err := mapArgToGo(args[0])
		if err != nil {
			return nil, fmt.Errorf("businesslogic: %s: %w", name, err)
		}
		ref, _ := raw["account"].(string)
		if ref == "" {
			return nil, fmt.Errorf("businesslogic: %s: \"account\" (hisob nomi, kodi yoki ID) majburiy", name)
		}
		var asOf *time.Time
		for k, v := range raw {
			switch k {
			case "account":
			case "as_of":
				str, _ := v.(string)
				t, err := time.Parse(time.RFC3339Nano, str)
				if err != nil {
					return nil, fmt.Errorf("businesslogic: %s: as_of RFC3339 bo'lishi kerak (masalan period): %q", name, str)
				}
				asOf = &t
			default:
				return nil, fmt.Errorf("businesslogic: %s: noma'lum kalit %q (account, as_of)", name, k)
			}
		}
		if h.lister == nil {
			return nil, fmt.Errorf("businesslogic: %s: bu kontekstda hisob qoldiqlari o'qilmaydi", name)
		}
		rows, err := h.lister(h.ar.Name, ref, asOf)
		if err != nil {
			return nil, fmt.Errorf("businesslogic: %s: %w", name, err)
		}
		out := make([]tengo.Object, 0, len(rows))
		for _, r := range rows {
			m := make(map[string]tengo.Object, len(h.ar.Resources)+1)
			sub := make(map[string]tengo.Object, len(r.Subconto))
			for k, v := range r.Subconto {
				sub[k] = &tengo.String{Value: v}
			}
			m["subconto"] = &tengo.ImmutableMap{Value: sub}
			for _, res := range h.ar.Resources {
				v := decimal.Zero
				if str, ok := r.Net[res.Name]; ok && str != "" {
					if v, err = decimal.NewFromString(str); err != nil {
						return nil, fmt.Errorf("businesslogic: %s: %s decimal emas (%q)", name, res.Name, str)
					}
				}
				m[res.Name] = &Decimal{Value: v}
			}
			out = append(out, &tengo.ImmutableMap{Value: m})
		}
		return &tengo.ImmutableArray{Value: out}, nil
	}}
}
