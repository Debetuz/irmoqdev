package api

import (
	"net/http"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Rasmni köriş huquqi (O113). Rasm maydonida faqat id turadi, mazmuni umumiy jadvalda - şuning uçun idʼni bilgan odam
// yozuvning özini köra olmasa ham rasmni olar edi. Endi rasm u TURGAN joy huquqi bilan beriladi: obyektni öqiş
// (permissions), maydon yaşirin emas (hidden_fields), qator foydalanuvçi doirasida (row_access). Bir neçta joyda tursa -
// bittasi yetadi.

// imageSite - rasm turişi mumkin bölgan bitta joy.
type imageSite struct {
	group, object string
	table         string
	where         storage.Condition // rasm maydoni (yoki JSON ustundagi xususiyat) = id
	field         string            // hidden_fields dagi nomi; "" - yaşirib bölmaydi (tabel qismi)
	docTable      string            // tabel qismi: qator doirasi uning hujjati böyiça
}

// imageSites - sxemadagi hamma rasm maydonlari, konstantalardan taşqari (ular har kirgan foydalanuvçiga oçiq).
func imageSites(reg *metadata.SchemaRegistry, id string) []imageSite {
	var out []imageSite
	scan := func(base imageSite, groups ...[]metadata.FieldDef) {
		for _, fields := range groups {
			for _, f := range fields {
				site := base
				if base.docTable == "" {
					site.field = f.Name
				}
				if f.Format == metadata.FormatImage {
					site.where = storage.Condition{Column: f.Name, Op: storage.OpEq, Value: id}
					out = append(out, site)
				}
				if ch, ok := f.RefChartOfCharacteristics(); ok && f.Type == metadata.TypeRef {
					for _, c := range ch.Characteristics {
						if c.Format == metadata.FormatImage {
							site.where = storage.Condition{Column: f.Name, Op: storage.OpJSONHas, Value: [2]any{c.Name, id}}
							out = append(out, site)
						}
					}
				}
			}
		}
	}
	for _, n := range sortedKeys(reg.Catalogs) {
		scan(imageSite{group: metadata.PermCatalogs, object: n, table: postgres.CatalogTable(n)}, reg.Catalogs[n].Attributes)
	}
	for _, n := range sortedKeys(reg.Documents) {
		d, table := reg.Documents[n], postgres.DocumentTable(n)
		scan(imageSite{group: metadata.PermDocuments, object: n, table: table}, d.HeaderFields)
		for _, sec := range d.TabularOrder {
			scan(imageSite{group: metadata.PermDocuments, object: n, table: postgres.DocumentSectionTable(n, sec), docTable: table}, d.TabularSections[sec])
		}
	}
	for _, n := range sortedKeys(reg.InformationRegisters) {
		r := reg.InformationRegisters[n]
		scan(imageSite{group: metadata.PermInfoRegisters, object: n, table: postgres.InfoRegisterTable(n)}, r.Dimensions, r.Fields)
	}
	for _, n := range sortedKeys(reg.Tasks) {
		scan(imageSite{group: metadata.PermTasks, object: n, table: postgres.TaskTable(n)}, reg.Tasks[n].HeaderFields)
	}
	for _, n := range sortedKeys(reg.Registers) {
		r := reg.Registers[n]
		scan(imageSite{group: metadata.PermRegisters, object: n, table: postgres.RegisterTable(n)}, r.Dimensions, r.Resources, r.Attributes)
	}
	for _, n := range sortedKeys(reg.AccountingRegisters) {
		r := reg.AccountingRegisters[n]
		scan(imageSite{group: metadata.PermAccountingRegisters, object: n, table: postgres.LedgerTable(n)}, r.Resources, r.Attributes)
	}
	for _, n := range sortedKeys(reg.CalculationRegisters) {
		r := reg.CalculationRegisters[n]
		scan(imageSite{group: metadata.PermCalcRegisters, object: n, table: postgres.CalcRegisterTable(n)}, r.Attributes, r.Resources)
	}
	return out
}

// imageAllowed - foydalanuvçi a rasmini köra oladimi. Hamma rasm maydonini çeklovsiz köradigan kişi uçun baza qidirilmaydi.
func (s *Server) imageAllowed(r *http.Request, a storage.Attachment) (bool, error) {
	p := principalOf(r)
	if p == nil || p.Admin || a.CreatedBy == p.accountKey() { // yuklagan kişi: forma hali saqlanmagan bölişi mumkin
		return true, nil
	}
	sites := imageSites(s.reg(), a.ID)
	open := make([]imageSite, 0, len(sites))
	var scoped []imageSite
	for _, st := range sites {
		if !p.can(st.group, st.object, metadata.ActionRead) || (st.field != "" && p.hiddenSet(st.group, st.object)[st.field]) {
			continue
		}
		free := p.scope(st.group, st.object, metadata.ActionRead).unrestricted
		if st.group == metadata.PermAccountingRegisters {
			acc, err := s.ledgerAllowed(r.Context(), p, s.reg().AccountingRegisters[st.object])
			if err != nil {
				return false, err
			}
			free = acc.Unrestricted
		}
		if free {
			open = append(open, st)
		} else {
			scoped = append(scoped, st)
		}
	}
	if len(sites) > 0 && len(open) == len(sites) {
		return true, nil
	}
	for _, st := range open { // qator çeklovi yöq - bitta topilgan qator yetadi
		recs, err := s.Store.Find(r.Context(), storage.Query{Table: st.table, Where: []storage.Condition{st.where}, Limit: 1})
		if err != nil || len(recs) > 0 {
			return err == nil, err
		}
	}
	for _, st := range scoped {
		if ok, err := s.imageInScope(r, p, st); ok || err != nil {
			return ok, err
		}
	}
	return s.imageInConstants(r, a.ID)
}

// imageInScope - rasm turgan qatorlardan birortasi foydalanuvçi doirasidami.
func (s *Server) imageInScope(r *http.Request, p *principal, st imageSite) (bool, error) {
	ctx := r.Context()
	if st.group == metadata.PermAccountingRegisters {
		acc, err := s.ledgerAllowed(ctx, p, s.reg().AccountingRegisters[st.object])
		if err != nil {
			return false, err
		}
		cond, deny := ledgerScopeCond(acc)
		if deny {
			return false, nil
		}
		recs, err := s.Store.Find(ctx, storage.Query{Table: st.table, Where: []storage.Condition{st.where, cond}, Limit: 1})
		return len(recs) > 0, err
	}
	sc := p.scope(st.group, st.object, metadata.ActionRead)
	conds, deny, conflict := sc.conditions()
	if deny {
		return false, nil
	}
	if st.docTable == "" && conflict == nil {
		recs, err := s.Store.Find(ctx, storage.Query{Table: st.table, Where: append(conds, st.where), Limit: 1})
		return len(recs) > 0, err
	}
	// Bir neçta rolning har xil maydonli qoidalari bitta SQL şartiga aylanmaydi, tabel qismining doirasi esa hujjatida:
	// rasm turgan qatorlar öqilib, doira matches bilan tekşiriladi.
	recs, err := s.Store.Find(ctx, storage.Query{Table: st.table, Where: []storage.Condition{st.where}})
	if err != nil {
		return false, err
	}
	if st.docTable == "" {
		for _, rec := range recs {
			if sc.matches(rec.Fields) {
				return true, nil
			}
		}
		return false, nil
	}
	seen := map[string]bool{}
	var ids []string
	for _, rec := range recs {
		if id, _ := rec.Fields["doc_id"].(string); id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for len(ids) > 0 {
		n := min(len(ids), 500)
		docs, err := s.Store.Find(ctx, storage.Query{Table: st.docTable, Where: []storage.Condition{{Column: "id", Op: storage.OpIn, Value: ids[:n]}}})
		if err != nil {
			return false, err
		}
		for _, d := range docs {
			if sc.matches(d.Fields) {
				return true, nil
			}
		}
		ids = ids[n:]
	}
	return false, nil
}

// imageInConstants - konstanta qiymatlari har kirgan foydalanuvçiga oçiq (GET /constants), undagi rasm ham.
func (s *Server) imageInConstants(r *http.Request, id string) (bool, error) {
	has := false
	for _, c := range s.reg().Constants {
		has = has || c.Field.Format == metadata.FormatImage
	}
	if !has {
		return false, nil
	}
	st, err := s.constantsState(r)
	if err != nil {
		return false, err
	}
	for _, c := range s.reg().Constants {
		if v, _ := st.Values[c.Field.Name].(string); c.Field.Format == metadata.FormatImage && strings.EqualFold(v, id) {
			return true, nil
		}
	}
	return false, nil
}
