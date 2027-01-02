package api

import (
	"context"
	"net/http"
	"sort"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Buxgalteriya registri uchun RLS (2026-10-02): rolda
//
//	row_access: {accounting_registers: {Journal: [{accounts: ["9410", "acc_2910"]}, {accounts_attr: my_accounts}]}}
//
// Provodka ko'rinadi, agar uning debet YOKI kredit hisobi ruxsat etilgan to'plamda bo'lsa (guruh hisob —
// barcha avlodlari bilan). To'plam — foydalanuvchining rollaridagi barcha qoidalar birlashmasi; ruxsat
// beruvchi rollardan BIRORTASI qoidasiz bo'lsa — cheklov yo'q. Hisob balansi/aylanmasi faqat ruxsat
// etilgan hisoblar uchun (aks holda 403; aylanmada hisoblar ko'rsatilmasa — avtomatik shularga toraytiriladi).
// Ro'yxatda provodkaning ikkinchi tomoni (ruxsat etilmagan hisob) ham ko'rinadi — bu provodkaning o'zi
// ruxsat etilgan hisobga tegishli bo'lgani uchun qabul qilingan (hujjatlashtirilgan) kelishuv.

// ledgerAccess — foydalanuvchining buxgalteriya registridagi ko'rinish doirasi.
type ledgerAccess struct {
	Unrestricted bool
	IDs          []string // ruxsat etilgan hisob ID'lari (kichik harf, tartiblangan)
	Sub          []subVal // subkonto bo'yicha qoidalar (YOKI)
}

type subVal struct{ Type, Value string }

// ledgerAllowed — foydalanuvchining ruxsat etilgan hisoblari va subkonto qoidalari.
func (s *Server) ledgerAllowed(ctx context.Context, p *principal, ar *metadata.AccountingRegisterDef) (ledgerAccess, error) {
	if p == nil || p.Admin {
		return ledgerAccess{Unrestricted: true}, nil
	}
	var refs []string
	var acc ledgerAccess
	for _, d := range p.defs {
		if !d.Can(metadata.PermAccountingRegisters, ar.Name, metadata.ActionRead) {
			continue
		}
		rules := d.RowRules(metadata.PermAccountingRegisters, ar.Name)
		if len(rules) == 0 {
			return ledgerAccess{Unrestricted: true}, nil
		}
		for _, rl := range rules {
			refs = append(refs, rl.Accounts...)
			if rl.AccountsAttr != "" {
				for _, x := range strings.Split(p.Attrs[rl.AccountsAttr], ",") {
					if x = strings.TrimSpace(x); x != "" {
						refs = append(refs, x)
					}
				}
			}
			for typ, v := range rl.Subconto {
				acc.Sub = append(acc.Sub, subVal{typ, metadata.CanonicalUUID(v)}) // provodkada yagona yozuvda (O237)
			}
			for typ, attr := range rl.SubcontoAttr {
				if v := p.Attrs[attr]; v != "" { // atribut yo'q — qoida hech narsa bermaydi (fail-closed)
					acc.Sub = append(acc.Sub, subVal{typ, metadata.CanonicalUUID(v)})
				}
			}
		}
	}
	chart := ar.Chart()
	if chart == nil || len(refs) == 0 {
		return acc, nil
	}
	recs, err := s.chartRecords(ctx, chart)
	if err != nil {
		return ledgerAccess{}, err
	}
	children := map[string][]string{}
	for _, r := range recs {
		if par, _ := r.Fields["parent_id"].(string); par != "" {
			children[strings.ToLower(par)] = append(children[strings.ToLower(par)], strings.ToLower(r.ID))
		}
	}
	set := map[string]bool{}
	var add func(id string)
	add = func(id string) {
		if set[id] {
			return
		}
		set[id] = true
		for _, c := range children[id] {
			add(c)
		}
	}
	for _, ref := range refs {
		if rec, ok := findAccount(recs, ref); ok {
			add(strings.ToLower(rec.ID))
		}
	}
	for id := range set {
		acc.IDs = append(acc.IDs, id)
	}
	sort.Strings(acc.IDs)
	return acc, nil
}

// ledgerScopeCond — ro'yxat/hisobot so'roviga qo'shiladigan shart: debet YOKI kredit hisobi ruxsat etilganlardan,
// YOKI debet/kredit subkontosi ruxsat etilgan qiymatga teng. deny — hech narsa ko'rinmaydi.
func ledgerScopeCond(acc ledgerAccess) (cond storage.Condition, deny bool) {
	var subs []storage.Condition
	if len(acc.IDs) > 0 {
		subs = append(subs,
			storage.Condition{Column: "debit_account", Op: storage.OpIn, Value: acc.IDs},
			storage.Condition{Column: "credit_account", Op: storage.OpIn, Value: acc.IDs})
	}
	for _, sv := range acc.Sub {
		subs = append(subs,
			storage.Condition{Column: "subconto_dt", Op: storage.OpJSONHas, Value: [2]any{sv.Type, sv.Value}},
			storage.Condition{Column: "subconto_ct", Op: storage.OpJSONHas, Value: [2]any{sv.Type, sv.Value}})
	}
	if len(subs) == 0 {
		return storage.Condition{}, true
	}
	return storage.Condition{Op: storage.OpAnyOf, Value: subs}, false
}

// applyLedgerScope — buxgalteriya registri ro'yxati so'roviga RLS shartini qo'shadi; false — javob yozilgan.
func (s *Server) applyLedgerScope(w http.ResponseWriter, r *http.Request, q *storage.Query, ar *metadata.AccountingRegisterDef) bool {
	acc, err := s.ledgerAllowed(r.Context(), principalOf(r), ar)
	if err != nil {
		writeError(w, err)
		return false
	}
	if acc.Unrestricted {
		return true
	}
	cond, deny := ledgerScopeCond(acc)
	if deny {
		writeJSON(w, http.StatusOK, []map[string]any{})
		return false
	}
	q.Where = append(q.Where, cond)
	return true
}
