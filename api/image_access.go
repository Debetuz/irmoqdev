package api

import (
	"net/http"
	"slices"
	"time"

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

// imageUploadAllowed - rasmni qöyadigan joyi bormi (O167): rasm maydoni bor ma'lumotnoma, hujjat, ma'lumot registri yoki topşiriqni
// yoza oladi, yoki rasm parametrli işlovni yurita oladi. Faqat öqiydigan hisob bazani rasm bilan töldira olmaydi.
// Konstantalarni faqat administrator yozadi, hisob registrlarini esa hujjat - ular bu yerda huquq bermaydi.
func (s *Server) imageUploadAllowed(p *principal) bool {
	if p == nil || p.Admin {
		return true
	}
	for _, st := range imageSites(s.reg(), "") {
		switch st.group {
		case metadata.PermCatalogs, metadata.PermDocuments, metadata.PermInfoRegisters, metadata.PermTasks:
		default:
			continue
		}
		if st.field != "" && p.hiddenSet(st.group, st.object)[st.field] {
			continue
		}
		if p.can(st.group, st.object, metadata.ActionWrite) {
			return true
		}
	}
	for name, d := range s.reg().Processors {
		if p.can(metadata.PermProcessors, name, metadata.ActionRun) && len(imageNamesOf(d.Params).fields) > 0 {
			return true
		}
	}
	return false
}

// imageAllowed - foydalanuvçi a rasmini köra oladimi. Hamma rasm maydonini çeklovsiz köradigan kişi uçun baza qidirilmaydi.
func (s *Server) imageAllowed(r *http.Request, a storage.Attachment) (bool, error) {
	p := principalOf(r)
	if p == nil || p.Admin || a.CreatedBy == p.accountKey() { // yuklagan kişi: forma hali saqlanmagan bölişi mumkin
		return true, nil
	}
	if s.imageGrants.has(p, a.ID, time.Now()) { // server uni şu hisobga hozirgina bergan: tarix, işlov natijasi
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
		if ok, err := s.imageInScope(r, p, st, a.ID); ok || err != nil {
			return ok, err
		}
	}
	return s.imageInConstants(r, a.ID)
}

// imageInScope - rasm turgan qatorlardan birortasi foydalanuvçi doirasidami.
func (s *Server) imageInScope(r *http.Request, p *principal, st imageSite, id string) (bool, error) {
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
	q := storage.Query{Table: st.table, Where: []storage.Condition{st.where}, Limit: 1}
	if st.docTable != "" { // doira - hujjatniki: qator va sarlavha bitta sörovda, 100 000 hujjatdagi logotip ham bitta javob
		in := storage.ChildContains{Table: st.table, Key: "doc_id", Column: st.where.Column, Needle: id}
		if kv, ok := st.where.Value.([2]any); ok {
			in.Member, _ = kv[0].(string)
		}
		q.Table, q.Where = st.docTable, []storage.Condition{{Op: storage.OpChildContains, Value: in}}
	}
	// Rollar YOKI bilan qöşiladi: har birining şartlari bitta qatorni qidiradi, maydonlari har xil bölsa ham.
	for _, set := range p.scope(st.group, st.object, metadata.ActionRead).sets {
		one := q
		one.Where = slices.Clone(q.Where)
		for _, c := range set {
			one.Where = append(one.Where, storage.Condition{Column: c.Field, Op: storage.OpEq, Value: c.Value})
		}
		if recs, err := s.Store.Find(ctx, one); err != nil || len(recs) > 0 {
			return err == nil, err
		}
	}
	return false, nil
}

// imageInConstants - konstanta qiymatlari har kirgan foydalanuvçiga oçiq (GET /constants), undagi rasm ham.
func (s *Server) imageInConstants(r *http.Request, id string) (bool, error) {
	consts := s.reg().Constants
	fields := make([]metadata.FieldDef, len(consts))
	for i, c := range consts {
		fields[i] = c.Field
	}
	names := imageNamesOf(fields)
	if len(names.fields) == 0 {
		return false, nil
	}
	st, err := s.constantsState(r)
	if err != nil {
		return false, err
	}
	return names.ids(st.Values, "")[id], nil
}
