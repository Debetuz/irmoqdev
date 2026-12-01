package businesslogic

import (
	"fmt"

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
	return &ledgerBalanceHandle{ar: ar, reader: m.reader}, nil
}

type ledgerBalanceHandle struct {
	tengo.ObjectImpl
	ar     *metadata.AccountingRegisterDef
	reader LedgerBalanceReader
}

func (h *ledgerBalanceHandle) TypeName() string   { return "ledger-balance-handle" }
func (h *ledgerBalanceHandle) String() string     { return fmt.Sprintf("<ledger_balances.%s>", h.ar.Name) }
func (h *ledgerBalanceHandle) IsFalsy() bool      { return false }
func (h *ledgerBalanceHandle) Copy() tengo.Object { return h }

func (h *ledgerBalanceHandle) IndexGet(index tengo.Object) (tengo.Object, error) {
	key, ok := index.(*tengo.String)
	if !ok || key.Value != "get" {
		return nil, fmt.Errorf("businesslogic: ledger_balances.%s: noma'lum metod (faqat .get({account: ...}) bor)", h.ar.Name)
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

func newLedgerBalancesGlobal(reg *metadata.SchemaRegistry, reader LedgerBalanceReader) *ledgerBalancesNamespace {
	return &ledgerBalancesNamespace{reg: reg, reader: reader}
}
