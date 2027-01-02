package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Savat va belgilanganlarni o'chirish (B39, 2026-12-01; 1C "Удаление помеченных объектов").
//
// GET  /api/v1/trash         - o'chirishga belgilangan barcha ma'lumotnoma elementlari, hujjatlar va topshiriqlar.
// POST /api/v1/trash/delete  - {"items":[{"kind","name","id"}]}: har birini jismoniy o'chiradi, agar unga
//
//	boshqa yozuv havola qilmasa (joylar röyxati - trashSites). Bir sörovdagi elementlar bir-biriga havola qilsa,
//	avval havola qiluvçilar öçiriladi, doira bölib havola qilganlar birga (trashDeleteGroup). Qolganlari "blocked"
//	röyxatida: sabab kodi va havola qilayotgan aniq yozuvlar bilan. Faqat admin (authz: ro'yxatda
//	yo'q marshrut). Belgilanmagan obyektni o'chirib bo'lmaydi; hujjat o'chirishga belgilanganda allaqachon
//	o'tkazishdan chiqarilgan.

type trashItem struct {
	Kind  string `json:"kind"` // catalog | document | task
	Name  string `json:"name"`
	ID    string `json:"id"`
	Label string `json:"label,omitempty"`
	Date  any    `json:"date,omitempty"` // hujjat sanasi
}

type trashRef struct {
	Object  string      `json:"object"`            // masalan "Document.Sale" yoki "Register.Stock"
	Count   int64       `json:"count"`             // qatorlar soni
	Samples []trashItem `json:"samples,omitempty"` // havola qiluvçi aniq yozuvlar (registrda - harakatni yozgan hujjat)
	More    bool        `json:"more,omitempty"`    // namunalar töliq röyxat emas
}

const (
	trashListLimit   = 1000  // savatda bitta obyekt turidan
	trashDeleteLimit = 10000 // bitta sörovda
	trashSampleLimit = 5
)

func (s *Server) handleTrashList(w http.ResponseWriter, r *http.Request) {
	reg := s.reg()
	out := []trashItem{}
	add := func(kind, name, table string) error {
		recs, err := s.Store.Find(r.Context(), storage.Query{Table: table,
			Where: []storage.Condition{{Column: "deleted", Op: storage.OpEq, Value: true}}, OrderBy: []string{"id"}, Limit: trashListLimit})
		if err != nil {
			return fmt.Errorf("%s.%s: %w", kind, name, err)
		}
		for _, rec := range recs {
			it := trashItem{Kind: kind, Name: name, ID: rec.ID}
			s.trashFill(&it, rec)
			out = append(out, it)
		}
		return nil
	}
	for _, n := range sortedKeys(reg.Catalogs) {
		if err := add("catalog", n, postgres.CatalogTable(n)); err != nil {
			writeError(w, err)
			return
		}
	}
	for _, n := range sortedKeys(reg.Documents) {
		if err := add("document", n, postgres.DocumentTable(n)); err != nil {
			writeError(w, err)
			return
		}
	}
	for _, n := range sortedKeys(reg.Tasks) {
		if err := add("task", n, postgres.TaskTable(n)); err != nil {
			writeError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func nz(v any) any {
	if v == nil {
		return ""
	}
	return v
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// trashTable — o'chiriladigan obyektning jadvali (va hujjat bo'lsa tabel qismlari).
func (s *Server) trashTable(it trashItem) (string, []string, error) {
	reg := s.reg()
	switch it.Kind {
	case "catalog":
		if _, ok := reg.Catalogs[it.Name]; ok {
			return postgres.CatalogTable(it.Name), nil, nil
		}
	case "document":
		if d, ok := reg.Documents[it.Name]; ok {
			var secs []string
			for _, sec := range d.TabularOrder {
				secs = append(secs, postgres.DocumentSectionTable(d.Name, sec))
			}
			return postgres.DocumentTable(it.Name), secs, nil
		}
	case "task":
		if _, ok := reg.Tasks[it.Name]; ok {
			return postgres.TaskTable(it.Name), nil, nil
		}
	}
	return "", nil, fmt.Errorf("%w: %s.%s", storage.ErrNotFound, it.Kind, it.Name)
}

// refSite - obyektga havola turişi mumkin bölgan bitta joy (jadval ustuni). owner - havola qiluvçi yozuv shu qatordan qanday
// topiladi: "id" (qatorning özi), "doc_id" (tabel qismi - uning hujjati), "recorder_id" (registr - harakatni yozgan hujjat),
// "" - aniq yozuv yöq (konstanta, mustaqil maʼlumot registri).
type refSite struct {
	object     string // "Catalog.Items", "Document.Sale", "Register.Stock", "Constant.main_firm"
	kind, name string // havola qiluvçi: catalog | document | task (registr va konstantada böş)
	table      string
	owner      string
	where      []storage.Condition // birinçi şart - havola turgan ustun
}

// trashSites - obyektga havola turişi mumkin bölgan BARÇA joylar, bitta röyxatda. Bazadagi tashqi kalit (FK) hammasini
// qöriqlamaydi: xususiyatlar (JSON) va `Document.*` ölçovida FK yöq, u yerda tekşiruvdan tuşgan joy uzilgan havola qoldiradi.
// Töliqligini TestTrashSitesCoverDDL har FK böyiça soliştiradi.
func trashSites(reg *metadata.SchemaRegistry, it trashItem) []refSite {
	target := "Catalog." + it.Name
	if it.Kind == "document" {
		target = "Document." + it.Name
	}
	points := func(f metadata.FieldDef) bool {
		if f.Type != metadata.TypeRef {
			return false
		}
		switch it.Kind {
		case "catalog":
			c, ok := f.RefCatalog()
			return ok && c.Name == it.Name
		case "document":
			d, ok := f.RefDocument()
			return ok && d.Name == it.Name
		}
		return false
	}
	eq := func(col string) []storage.Condition {
		return []storage.Condition{{Column: col, Op: storage.OpEq, Value: it.ID}}
	}
	var out []refSite
	scan := func(base refSite, groups ...[]metadata.FieldDef) {
		add := func(where []storage.Condition) {
			site := base
			site.where = where
			out = append(out, site)
		}
		for _, fields := range groups {
			for _, f := range fields {
				if points(f) {
					add(eq(f.Name))
				}
				if it.Kind == "document" && f.AllowedDocType(reg, target) {
					add(append(eq(f.Name), storage.Condition{Column: f.Name + "_type", Op: storage.OpEq, Value: target}))
				}
				if ch, ok := f.RefChartOfCharacteristics(); ok && f.Type == metadata.TypeRef {
					for _, c := range ch.Characteristics {
						if points(c) {
							add([]storage.Condition{{Column: f.Name, Op: storage.OpJSONHas, Value: [2]any{c.Name, it.ID}}})
						}
					}
				}
			}
		}
		if it.Kind == "document" && base.owner == "recorder_id" {
			add(eq("recorder_id"))
		}
	}
	for _, c := range reg.Constants {
		scan(refSite{object: "Constant." + c.Field.Name, table: metadata.ConstantsTable}, []metadata.FieldDef{c.Field})
	}
	for _, n := range sortedKeys(reg.Catalogs) {
		scan(refSite{object: "Catalog." + n, kind: "catalog", name: n, table: postgres.CatalogTable(n), owner: "id"}, reg.Catalogs[n].Attributes)
	}
	for _, n := range sortedKeys(reg.Documents) {
		d := reg.Documents[n]
		scan(refSite{object: "Document." + n, kind: "document", name: n, table: postgres.DocumentTable(n), owner: "id"}, d.HeaderFields)
		for _, sec := range d.TabularOrder {
			scan(refSite{object: "Document." + n, kind: "document", name: n, table: postgres.DocumentSectionTable(n, sec), owner: "doc_id"}, d.TabularSections[sec])
		}
	}
	for _, n := range sortedKeys(reg.Tasks) {
		scan(refSite{object: "Task." + n, kind: "task", name: n, table: postgres.TaskTable(n), owner: "id"}, reg.Tasks[n].HeaderFields)
	}
	for _, n := range sortedKeys(reg.Registers) {
		r := reg.Registers[n]
		scan(refSite{object: "Register." + n, table: postgres.RegisterTable(n), owner: "recorder_id"}, r.Dimensions, r.Resources, r.Attributes)
	}
	for _, n := range sortedKeys(reg.InformationRegisters) {
		r := reg.InformationRegisters[n]
		site := refSite{object: "InformationRegister." + n, table: postgres.InfoRegisterTable(n)}
		if r.Recorder {
			site.owner = "recorder_id"
		}
		scan(site, r.Dimensions, r.Fields)
	}
	for _, n := range sortedKeys(reg.AccountingRegisters) {
		r := reg.AccountingRegisters[n]
		site := refSite{object: "AccountingRegister." + n, table: postgres.LedgerTable(n), owner: "recorder_id"}
		scan(site, r.Resources, r.Attributes)
		// Subkonto (JSON): şu obyekt turini qabul qiladigan har subkonto turi böyiça.
		for _, st := range sortedKeys(reg.SubcontoTypes) {
			if it.Kind == "task" || !slices.Contains(reg.SubcontoTypes[st].AllowedRefs, target) {
				continue
			}
			for _, col := range []string{"subconto_dt", "subconto_ct"} {
				site.where = []storage.Condition{{Column: col, Op: storage.OpJSONHas, Value: [2]any{st, it.ID}}}
				out = append(out, site)
			}
		}
	}
	for _, n := range sortedKeys(reg.CalculationRegisters) {
		r := reg.CalculationRegisters[n]
		scan(refSite{object: "CalculationRegister." + n, table: postgres.CalcRegisterTable(n), owner: "recorder_id"}, r.Attributes, r.Resources)
	}
	return out
}

// trashNode - öçirilayotgan yozuv va unga kim havola qilishi.
type trashNode struct {
	it    trashItem
	rec   storage.Record
	refs  []trashRef          // öçirilmaydigan yozuvlardan havolalar (tösiq)
	inner map[string]trashRef // şu sörovda öçirilayotgan yozuvlardan: kalit -> havola
}

func (it trashItem) key() string { return it.Kind + "/" + it.Name + "/" + it.ID }

// trashScan - n.it ga havola qiluvçilarni topadi: picked ichidagilar n.inner ga, qolgani n.refs ga (soni va birinçi
// trashSampleLimit ta aniq yozuvi bilan).
func (s *Server) trashScan(ctx context.Context, n *trashNode, picked map[string]*trashNode) error {
	n.inner = map[string]trashRef{}
	for _, site := range trashSites(s.reg(), n.it) {
		count, err := s.Store.Count(ctx, storage.Query{Table: site.table, Where: site.where})
		if err != nil {
			return fmt.Errorf("%s: %w", site.object, err)
		}
		if count == 0 {
			continue
		}
		ref := trashRef{Object: site.object, Count: count}
		switch site.owner {
		case "id", "doc_id":
			outside, err := s.trashOwners(ctx, site, &ref, func(it trashItem) bool {
				if p := picked[it.key()]; p != nil {
					n.inner[it.key()] = trashRef{Object: site.object, Count: 1, Samples: []trashItem{p.it}}
					return true
				}
				return false
			})
			if err != nil {
				return err
			}
			if !outside {
				continue
			}
		case "recorder_id":
			if err := s.trashRecorders(ctx, site, &ref); err != nil {
				return err
			}
		}
		n.refs = addTrashRef(n.refs, ref)
	}
	return nil
}

// trashOwners - havola qiluvçi yozuvlarni (ma'lumotnoma, hujjat, topşiriq) bittalab köradi: inside(true) bölmaganlari ref ga
// namuna böladi, namuna yetganda töxtaydi. Bittasi ham qolmasa false (hammasi birga öçirilayotgan yozuvlar).
func (s *Server) trashOwners(ctx context.Context, site refSite, ref *trashRef, inside func(trashItem) bool) (bool, error) {
	last := ""
	for {
		where := site.where
		if last != "" {
			where = append(slices.Clone(where), storage.Condition{Column: site.owner, Op: storage.OpGt, Value: last})
		}
		recs, err := s.Store.Find(ctx, storage.Query{Table: site.table, Where: where, OrderBy: []string{site.owner}, Limit: trashListLimit})
		if err != nil {
			return false, fmt.Errorf("%s: %w", site.object, err)
		}
		prev := last
		for _, rec := range recs {
			id := rec.ID
			if site.owner != "id" {
				id = fmt.Sprint(rec.Fields[site.owner])
			}
			if id == last {
				continue // şu hujjatning boşqa qatori
			}
			last = id
			it := trashItem{Kind: site.kind, Name: site.name, ID: id}
			if inside(it) {
				continue
			}
			if len(ref.Samples) == trashSampleLimit {
				ref.More = true
				return true, nil
			}
			if err := s.trashLabel(ctx, &it); err != nil {
				return false, err
			}
			ref.Samples = append(ref.Samples, it)
		}
		if len(recs) < trashListLimit || last == prev {
			return len(ref.Samples) > 0, nil
		}
	}
}

// trashRecorders - registrdagi harakatlarni yozgan hujjatlardan namunalar.
func (s *Server) trashRecorders(ctx context.Context, site refSite, ref *trashRef) error {
	const rows = 200
	recs, err := s.Store.Find(ctx, storage.Query{Table: site.table, Where: site.where, OrderBy: []string{"id"}, Limit: rows})
	if err != nil {
		return fmt.Errorf("%s: %w", site.object, err)
	}
	ref.More = ref.Count > rows
	seen := map[string]bool{}
	for _, rec := range recs {
		it := trashItem{Kind: "document", Name: fmt.Sprint(rec.Fields["recorder_type"]), ID: fmt.Sprint(rec.Fields["recorder_id"])}
		if _, ok := s.reg().Documents[it.Name]; !ok || seen[it.key()] {
			continue
		}
		seen[it.key()] = true
		if len(ref.Samples) == trashSampleLimit {
			ref.More = true
			return nil
		}
		if err := s.trashLabel(ctx, &it); err != nil {
			return err
		}
		ref.Samples = append(ref.Samples, it)
	}
	return nil
}

// trashLabel - yozuvning foydalanuvçi taniydigan nomini (hujjatda raqam va sana) töldiradi.
func (s *Server) trashLabel(ctx context.Context, it *trashItem) error {
	table, _, err := s.trashTable(*it)
	if err != nil {
		return err
	}
	recs, err := s.Store.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: it.ID}}, Limit: 1})
	if err != nil || len(recs) == 0 {
		return err
	}
	s.trashFill(it, recs[0])
	return nil
}

func (s *Server) trashFill(it *trashItem, rec storage.Record) {
	switch it.Kind {
	case "catalog":
		it.Label = fmt.Sprint(nz(rec.Field(metadata.CatalogLabelField(s.reg().Catalogs[it.Name].Attributes))))
	case "document":
		it.Label, it.Date = fmt.Sprint(nz(rec.Fields["number"])), rec.Fields[metadata.DocumentDateColumn]
	case "task":
		it.Label = fmt.Sprint(nz(rec.Fields["title"]))
	}
}

// addTrashRef - bitta obyektdan bir neça joyda (sarlavha va qatorlar) havola bölsa, bitta qatorga yig'adi.
func addTrashRef(list []trashRef, r trashRef) []trashRef {
	for i := range list {
		if list[i].Object != r.Object {
			continue
		}
		list[i].Count += r.Count
		list[i].More = list[i].More || r.More
		for _, it := range r.Samples {
			switch {
			case slices.ContainsFunc(list[i].Samples, func(x trashItem) bool { return x.key() == it.key() }):
			case len(list[i].Samples) == trashSampleLimit:
				list[i].More = true
			default:
				list[i].Samples = append(list[i].Samples, it)
			}
		}
		return list
	}
	return append(list, r)
}

type trashBlocked struct {
	trashItem
	Reason string     `json:"reason"` // refs | not_found | not_marked | error
	Refs   []trashRef `json:"refs,omitempty"`
	errorCause
}

func (s *Server) handleTrashDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Items []trashItem `json:"items"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&body); err != nil {
		writeError(w, fmt.Errorf("so'rov tanasi: %w", err))
		return
	}
	if len(body.Items) == 0 || len(body.Items) > trashDeleteLimit {
		writeError(w, fmt.Errorf("items: 1..%d ta element kerak", trashDeleteLimit))
		return
	}
	ctx := r.Context()
	deleted := []trashItem{}
	blocked := []trashBlocked{}
	fail := func(it trashItem, reason string, err error) {
		blocked = append(blocked, trashBlocked{trashItem: it, Reason: reason, errorCause: s.errorCause(ctx, principalOf(r), err)})
	}
	left := map[string]*trashNode{}
	var order []string // sörovdagi tartib: natija har safar bir xil
	for _, it := range body.Items {
		if left[it.key()] != nil {
			continue
		}
		table, _, err := s.trashTable(it)
		if err != nil {
			fail(it, "not_found", err)
			continue
		}
		recs, err := s.Store.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: it.ID}}, Limit: 1})
		switch {
		case err != nil:
			fail(it, "error", err)
		case len(recs) == 0:
			fail(it, "not_found", storage.ErrNotFound)
		default:
			s.trashFill(&it, recs[0])
			if recs[0].Fields["deleted"] != true {
				fail(it, "not_marked", fmt.Errorf("o'chirishga belgilanmagan"))
				continue
			}
			left[it.key()] = &trashNode{it: it, rec: recs[0]}
			order = append(order, it.key())
		}
	}
	for _, k := range order {
		if err := s.trashScan(ctx, left[k], left); err != nil {
			writeError(w, err)
			return
		}
	}
	// settle - qolişi aniq bölgan yozuvlarni çiqaradi; qolgan yozuv nimaga havola qilsa, u ham qoladi (zanjir böyiça).
	settle := func() {
		for again := true; again; {
			again = false
			for _, k := range order {
				n := left[k]
				if n == nil {
					continue
				}
				refs := n.refs
				for _, from := range sortedKeys(n.inner) {
					if slices.ContainsFunc(blocked, func(b trashBlocked) bool { return b.key() == from }) {
						refs = addTrashRef(refs, n.inner[from])
					}
				}
				if len(refs) > 0 {
					blocked = append(blocked, trashBlocked{trashItem: n.it, Reason: "refs", Refs: refs})
					delete(left, k)
					again = true
				}
			}
		}
	}
	settle()
	for len(left) > 0 {
		group := nextTrashGroup(left, order)
		err := s.trashDeleteGroup(ctx, group)
		for _, n := range group {
			delete(left, n.it.key())
			if err != nil {
				fail(n.it, "error", err)
			} else {
				deleted = append(deleted, n.it)
			}
		}
		if err != nil {
			settle()
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": deleted, "blocked": blocked})
}

// nextTrashGroup - navbatdagi birga öçiriladigan yozuvlar: ularga qolganlardan heç kim havola qilmaydi. Odatda bitta yozuv;
// bir-biriga havola qilganlar (kontragent <-> asosiy şartnomasi) - bitta guruh.
func nextTrashGroup(left map[string]*trashNode, order []string) []*trashNode {
	// above - k ga töğridan-töğri yoki zanjir orqali havola qiluvçilar (k özi ham).
	above := func(k string) map[string]bool {
		seen := map[string]bool{k: true}
		for queue := []string{k}; len(queue) > 0; {
			for from := range left[queue[0]].inner {
				if left[from] != nil && !seen[from] {
					seen[from] = true
					queue = append(queue, from)
				}
			}
			queue = queue[1:]
		}
		return seen
	}
	var best map[string]bool
	for _, k := range order {
		if left[k] != nil {
			best = above(k)
			break
		}
	}
	for shrunk := true; shrunk; {
		shrunk = false
		for _, k := range order {
			if best[k] {
				if a := above(k); len(a) < len(best) {
					best, shrunk = a, true
					break
				}
			}
		}
	}
	var out []*trashNode
	for _, k := range order {
		if best[k] {
			out = append(out, left[k])
		}
	}
	return out
}

// trashDeleteGroup - guruhni (hujjat bölsa tabel qismlari bilan) bitta tranzaksiyada öçiradi: yo hammasi, yo heç biri. Bir-biriga
// havola qilgan yozuvlarda avval ixtiyoriy havola böşatiladi, keyin majburiy havolasi borlari birinçi öçiriladi.
func (s *Server) trashDeleteGroup(ctx context.Context, group []*trashNode) error {
	if err := s.prepareEvents(ctx); err != nil {
		return err
	}
	if as, ok := s.Store.(storage.AttachmentStore); ok {
		if err := as.EnsureAttachments(ctx); err != nil {
			return err
		}
	}
	tx, err := s.Store.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tables := map[string]string{}
	in := map[string]*trashNode{}
	for _, n := range group {
		table, sections, err := s.trashTable(n.it)
		if err != nil {
			return err
		}
		tables[n.it.key()] = table
		in[n.it.key()] = n
		if n.it.Kind == "document" { // yopilgan davrdan hujjat ham, fayli ham yöqolmaydi (attachmentGuard dagi qoida)
			if d := docDateOf(n.rec.Fields); !d.IsZero() {
				if err := storage.CheckPeriodLock(ctx, tx, d); err != nil {
					return err
				}
			}
		}
		for _, sec := range sections {
			if _, err := tx.DeleteWhere(ctx, sec, []storage.Condition{{Column: "doc_id", Op: storage.OpEq, Value: n.it.ID}}); err != nil {
				return fmt.Errorf("%s: %w", sec, err)
			}
		}
	}
	required := map[string]map[string]bool{} // kim -> majburiy havolasi bor kimlarga
	for _, n := range group {
		clearRefs := map[string]any{}
		required[n.it.key()] = map[string]bool{}
		for _, f := range s.trashFields(n.it) {
			to := trashItem{ID: fmt.Sprint(nz(n.rec.Field(f.Name)))}
			if c, ok := f.RefCatalog(); ok {
				to.Kind, to.Name = "catalog", c.Name
			} else if d, ok := f.RefDocument(); ok {
				to.Kind, to.Name = "document", d.Name
			}
			if f.Type != metadata.TypeRef || in[to.key()] == nil {
				continue
			}
			if f.Optional || f.GroupOptional {
				clearRefs[f.Name] = nil
			} else if to.key() != n.it.key() {
				required[n.it.key()][to.key()] = true
			}
		}
		if len(clearRefs) > 0 {
			version, ok := n.rec.Fields["version"].(int64)
			if !ok {
				return fmt.Errorf("%s: version yöq", n.it.key())
			}
			if err := tx.Update(ctx, tables[n.it.key()], n.it.ID, clearRefs, version); err != nil {
				return err
			}
		}
	}
	for len(in) > 0 {
		// Majburiy havolalar ham doira bölsa (bazada deyarli uçramaydi) - birinçisidan boşlanadi va baza rad etadi.
		var next *trashNode
		for _, n := range group {
			k := n.it.key()
			if in[k] == nil {
				continue
			}
			free := true
			for from, to := range required {
				free = free && (in[from] == nil || !to[k])
			}
			if next == nil || free {
				next = n
			}
			if free {
				break
			}
		}
		k := next.it.key()
		count, err := tx.DeleteWhere(ctx, tables[k], []storage.Condition{
			{Column: "id", Op: storage.OpEq, Value: next.it.ID},
			{Column: "deleted", Op: storage.OpEq, Value: true},
		})
		if err != nil {
			return err
		}
		if count != 1 {
			return storage.ErrStaleState // belgisi olib taşlangan yoki yozuvni boşqa odam özgartirgan
		}
		delete(in, k)
		it := next.it // yozuv endi yöq: hodisasi öçiriş bilan bitta tranzaksiyada
		if err := eventInTx(ctx, tx, storage.ObjectEvent{Kind: it.Kind, Object: it.Name, ObjectID: it.ID, Action: "delete", User: storage.AuditUser(ctx),
			Scope: s.scopeOf(eventGroup(it.Kind), it.Name, next.rec.Fields)}); err != nil {
			return err
		}
	}
	if at, ok := tx.(storage.AttachmentTx); ok { // ilova fayllar (B29) obyekt bilan birga öçadi: yo ikkalasi, yo heç biri
		for _, n := range group {
			if err := at.DeleteAttachmentsOf(ctx, tables[n.it.key()], n.it.ID); err != nil {
				return err
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	for _, n := range group {
		s.trashCleanup(ctx, n)
	}
	return nil
}

// trashFields - yozuv jadvalining öz maydonlari (tabel qismlarisiz).
func (s *Server) trashFields(it trashItem) []metadata.FieldDef {
	reg := s.reg()
	switch it.Kind {
	case "catalog":
		return reg.Catalogs[it.Name].Attributes
	case "document":
		return reg.Documents[it.Name].HeaderFields
	}
	return reg.Tasks[it.Name].HeaderFields
}

// trashCleanup - öçirilgan obyektga tegişli yordamçi yozuvlar.
func (s *Server) trashCleanup(ctx context.Context, n *trashNode) {
	it := n.it
	if ls, ok := s.Store.(storage.DocLinkStore); ok && it.Kind == "document" {
		_ = ls.DeleteDocLinksOf(ctx, storage.DocKey{Doc: it.Name, ID: it.ID})
	}
}
