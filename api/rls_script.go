package api

import (
	"context"
	"fmt"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
)

// Skript içidagi sörovda qator çeklovi (A1, 2026-12-27; 2026-10-02 dagi "skript - işonçli kod, çeklanmaydi" qarori örniga).
//
// Forma buyrug'i, on_change, asosida kiritiş, before_write, post_question, işlov va çop maketi skriptidagi
// `query.*` foydalanuvçining öz qatorlarini öqiydi: natijasi unga körsatiladi. Hammasini öqişi şart bölgan joyda skript
// oçiq yozadi: `query.privileged.*`.
//
// Çeklanmaydi:
//   - ötkaziş skripti (posting/query.go) va post_external (external.go): harakat va taşqi tizimga ketadigan maʼlumot kim
//     ötkazganiga bog'liq bölmasligi şart;
//   - foydalanuvçisiz işlar (reglament, migratsiya, Telegram işlovçisi, taşqi API oçiq rejimda);
//   - qator qoidasi yöq obyektlar: obyektga umuman huquqi yöqligi skriptga avvalgidek taʼsir qilmaydi.

// scopeGroups - reja manbasi turi -> ruxsat guruhi. Röyxatda yöq tur (hisoblar rejasi) qator çeklovini bilmaydi.
var scopeGroups = map[string]string{
	"catalog":       metadata.PermCatalogs,
	"document":      metadata.PermDocuments,
	"register":      metadata.PermRegisters,
	"info_register": metadata.PermInfoRegisters,
	"ledger":        metadata.PermAccountingRegisters,
	"dataset":       metadata.PermDatasets,
}

// rowRestricted - biror rolda qator çeklovi bormi (restricted() dan farqi: yaşirin maydonlar hisobga olinmaydi).
func (p *principal) rowRestricted() bool {
	if p == nil || p.Admin {
		return false
	}
	for _, d := range p.defs {
		if d.HasRowAccess() {
			return true
		}
	}
	return false
}

func (p *principal) hasRowRules(group, object string) bool {
	for _, d := range p.defs {
		if len(d.RowRules(group, object)) > 0 {
			return true
		}
	}
	return false
}

// scriptQueryNoting - scriptQuery; biror sörov qator çeklovi bilan bajarilgan bölsa narrowed ga manba nomini yozadi.
func (s *Server) scriptQueryNoting(ctx context.Context, narrowed *string) businesslogic.QueryRunner {
	scope := s.rowScopes(ctx)
	if scope == nil {
		return s.scriptQueryScoped(ctx, nil)
	}
	return s.scriptQueryScoped(ctx, func(reg *metadata.SchemaRegistry, src storage.SourceRef) (*query.RowScope, error) {
		sc, err := scope(reg, src)
		if sc != nil && *narrowed == "" {
			*narrowed = src.Name
		}
		return sc, err
	})
}

// regScope - manbaning doirasi; reg - sörov rejasi tuzilgan sxema. Uni s.reg() bilan qayta olib bölmaydi: sxema oraliqda
// almaşsa rejadagi manba yangi sxemada bölmasligi mumkin (Codex topilmasi, 2026-12-27).
type regScope func(reg *metadata.SchemaRegistry, src storage.SourceRef) (*query.RowScope, error)

// rowScopes - ctx'dagi foydalanuvçining sörov manbalaridagi doirasi; nil - çeklov yöq.
func (s *Server) rowScopes(ctx context.Context) regScope {
	p := principalFrom(ctx)
	if !p.rowRestricted() {
		return nil
	}
	ledgers := map[*metadata.AccountingRegisterDef]*query.RowScope{} // hisoblar röyxati bazadan yiğiladi: bir skriptda bir marta
	return func(reg *metadata.SchemaRegistry, src storage.SourceRef) (*query.RowScope, error) {
		group, ok := scopeGroups[src.Kind]
		if !ok {
			return nil, nil
		}
		ruled := p.hasRowRules(group, src.Name)
		action := metadata.ActionRead
		if !p.can(group, src.Name, action) {
			action = metadata.ActionWrite // rolda faqat `write` bor: skript öşa yoziladigan qatorlarni köradi
		}
		sc := p.scope(group, src.Name, action)
		if group == metadata.PermDatasets {
			ds, ok := reg.Datasets[src.Name]
			if !ok {
				return nil, fmt.Errorf("%w: Dataset.%s sxemada yöq", storage.ErrNotFound, src.Name)
			}
			// Nusxa boşqa obyektlardan yiğilgan: ularning çeklovi unga ötmaydi (datasetScope bilan bir xil qoida).
			if ds.Snapshot() && (!ruled || sc.unrestricted) {
				return nil, fmt.Errorf("Dataset.%s: qator çeklovi bor foydalanuvçiga row_access.datasets qoidasi kerak (yoki işonçli skriptda query.privileged)", src.Name)
			}
		}
		if !ruled {
			return nil, nil
		}
		if group == metadata.PermAccountingRegisters {
			ar, ok := reg.AccountingRegisters[src.Name]
			if !ok {
				return nil, fmt.Errorf("%w: AccountingRegister.%s sxemada yöq", storage.ErrNotFound, src.Name)
			}
			if sc, ok := ledgers[ar]; ok {
				return sc, nil
			}
			acc, err := s.ledgerAllowed(ctx, p, ar)
			if err != nil {
				return nil, err
			}
			var out *query.RowScope
			if !acc.Unrestricted {
				out = &query.RowScope{Accounts: acc.IDs}
				for _, v := range acc.Sub {
					out.Subconto = append(out.Subconto, query.RowCond{Field: v.Type, Value: v.Value})
				}
			}
			ledgers[ar] = out
			return out, nil
		}
		if sc.unrestricted {
			return nil, nil
		}
		out := &query.RowScope{}
		for _, set := range sc.sets {
			conds := make([]query.RowCond, len(set))
			for i, c := range set {
				conds[i] = query.RowCond{Field: c.Field, Value: c.Value}
			}
			out.Sets = append(out.Sets, conds)
		}
		return out, nil
	}
}
