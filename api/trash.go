package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Savat va belgilanganlarni o'chirish (B39, 2026-12-01; 1C "Удаление помеченных объектов").
//
// GET  /api/v1/trash         - o'chirishga belgilangan barcha ma'lumotnoma elementlari, hujjatlar va topshiriqlar.
// POST /api/v1/trash/delete  - {"items":[{"kind","name","id"}]}: har birini jismoniy o'chiradi, agar unga
//
//	boshqa yozuv havola qilmasa (ma'lumotnoma/hujjat/topshiriq maydonlari, tabel qismlari, registr va
//	ma'lumot registri o'lchovlari/maydonlari, buxgalteriya subkontosi, registrator). Bir so'rovdagi
//	elementlar bir-biriga havola qilsa, o'tishlar bilan o'chiriladi (avval havola qiluvchilar). Havolasi
//	qolganlar "blocked" ro'yxatida - qayerdan havola qilingani bilan. Faqat admin (authz: ro'yxatda
//	yo'q marshrut). Belgilanmagan obyektni o'chirib bo'lmaydi; hujjat o'chirishga belgilanganda allaqachon
//	o'tkazishdan chiqarilgan.

type trashItem struct {
	Kind  string `json:"kind"` // catalog | document | task
	Name  string `json:"name"`
	ID    string `json:"id"`
	Label string `json:"label,omitempty"`
}

type trashRef struct {
	Object string `json:"object"` // masalan "Document.Sale" yoki "Register.Stock"
	Count  int64  `json:"count"`
}

const trashListLimit = 1000

func (s *Server) handleTrashList(w http.ResponseWriter, r *http.Request) {
	reg := s.reg()
	out := []trashItem{}
	add := func(kind, name, table string, label func(storage.Record) string) error {
		recs, err := s.Store.Find(r.Context(), storage.Query{Table: table,
			Where: []storage.Condition{{Column: "deleted", Op: storage.OpEq, Value: true}}, OrderBy: []string{"id"}, Limit: trashListLimit})
		if err != nil {
			return fmt.Errorf("%s.%s: %w", kind, name, err)
		}
		for _, rec := range recs {
			out = append(out, trashItem{Kind: kind, Name: name, ID: rec.ID, Label: label(rec)})
		}
		return nil
	}
	for _, n := range sortedKeys(reg.Catalogs) {
		lf := metadata.CatalogLabelField(reg.Catalogs[n].Attributes)
		if err := add("catalog", n, postgres.CatalogTable(n), func(rec storage.Record) string { return fmt.Sprint(nz(rec.Fields[lf])) }); err != nil {
			writeError(w, err)
			return
		}
	}
	for _, n := range sortedKeys(reg.Documents) {
		if err := add("document", n, postgres.DocumentTable(n), func(rec storage.Record) string { return fmt.Sprint(nz(rec.Fields["number"])) }); err != nil {
			writeError(w, err)
			return
		}
	}
	for _, n := range sortedKeys(reg.Tasks) {
		if err := add("task", n, postgres.TaskTable(n), func(rec storage.Record) string { return fmt.Sprint(nz(rec.Fields["title"])) }); err != nil {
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

// trashRefs — obyektga havola qiluvchi yozuvlar soni (jadval bo'yicha). skip - shu yozuvlarning o'zi
// (masalan ierarxik ma'lumotnomada o'z-o'ziga havola qilmaydi, lekin ota guruhga).
func (s *Server) trashRefs(ctx context.Context, it trashItem) ([]trashRef, error) {
	reg := s.reg()
	refsTarget := func(f metadata.FieldDef) bool {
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
	var out []trashRef
	count := func(object, table string, where []storage.Condition) error {
		n, err := s.Store.Count(ctx, storage.Query{Table: table, Where: where})
		if err != nil {
			return fmt.Errorf("%s: %w", object, err)
		}
		if n > 0 {
			out = append(out, trashRef{Object: object, Count: n})
		}
		return nil
	}
	eq := func(col string) []storage.Condition {
		return []storage.Condition{{Column: col, Op: storage.OpEq, Value: it.ID}}
	}
	scan := func(object, table string, fields []metadata.FieldDef) error {
		for _, f := range fields {
			if refsTarget(f) {
				if err := count(object, table, eq(f.Name)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, n := range sortedKeys(reg.Catalogs) {
		if err := scan("Catalog."+n, postgres.CatalogTable(n), reg.Catalogs[n].Attributes); err != nil {
			return nil, err
		}
	}
	for _, n := range sortedKeys(reg.Documents) {
		d := reg.Documents[n]
		if err := scan("Document."+n, postgres.DocumentTable(n), d.HeaderFields); err != nil {
			return nil, err
		}
		for _, sec := range d.TabularOrder {
			if err := scan("Document."+n+"."+sec, postgres.DocumentSectionTable(n, sec), d.TabularSections[sec]); err != nil {
				return nil, err
			}
		}
	}
	for _, n := range sortedKeys(reg.Tasks) {
		if err := scan("Task."+n, postgres.TaskTable(n), reg.Tasks[n].HeaderFields); err != nil {
			return nil, err
		}
	}
	for _, n := range sortedKeys(reg.Registers) {
		rg := reg.Registers[n]
		fields := append(append(append([]metadata.FieldDef{}, rg.Dimensions...), rg.Resources...), rg.Attributes...)
		if err := scan("Register."+n, postgres.RegisterTable(n), fields); err != nil {
			return nil, err
		}
		if it.Kind == "document" {
			if err := count("Register."+n, postgres.RegisterTable(n), eq("recorder_id")); err != nil {
				return nil, err
			}
		}
	}
	for _, n := range sortedKeys(reg.InformationRegisters) {
		ir := reg.InformationRegisters[n]
		fields := append(append([]metadata.FieldDef{}, ir.Dimensions...), ir.Fields...)
		if err := scan("InformationRegister."+n, postgres.InfoRegisterTable(n), fields); err != nil {
			return nil, err
		}
		if it.Kind == "document" && ir.Recorder {
			if err := count("InformationRegister."+n, postgres.InfoRegisterTable(n), eq("recorder_id")); err != nil {
				return nil, err
			}
		}
	}
	for _, n := range sortedKeys(reg.AccountingRegisters) {
		table := postgres.LedgerTable(n)
		if it.Kind == "document" {
			if err := count("AccountingRegister."+n, table, eq("recorder_id")); err != nil {
				return nil, err
			}
		}
		// Subkonto (JSON): shu obyekt turini qabul qiladigan har subkonto turi bo'yicha.
		for _, st := range sortedKeys(reg.SubcontoTypes) {
			target := "Catalog." + it.Name
			if it.Kind == "document" {
				target = "Document." + it.Name
			}
			ok := false
			for _, a := range reg.SubcontoTypes[st].AllowedRefs {
				ok = ok || a == target
			}
			if !ok {
				continue
			}
			for _, col := range []string{"subconto_dt", "subconto_ct"} {
				if err := count("AccountingRegister."+n, table, []storage.Condition{{Column: col, Op: storage.OpJSONHas, Value: [2]any{st, it.ID}}}); err != nil {
					return nil, err
				}
			}
		}
	}
	for _, n := range sortedKeys(reg.CalculationRegisters) {
		if it.Kind == "document" {
			if err := count("CalculationRegister."+n, postgres.CalcRegisterTable(n), eq("recorder_id")); err != nil {
				return nil, err
			}
		}
	}
	return mergeRefs(out), nil
}

func mergeRefs(in []trashRef) []trashRef {
	m := map[string]int64{}
	var order []string
	for _, r := range in {
		if _, ok := m[r.Object]; !ok {
			order = append(order, r.Object)
		}
		m[r.Object] += r.Count
	}
	out := make([]trashRef, 0, len(order))
	for _, o := range order {
		out = append(out, trashRef{Object: o, Count: m[o]})
	}
	return out
}

type trashBlocked struct {
	trashItem
	Refs  []trashRef `json:"refs,omitempty"`
	Error string     `json:"error,omitempty"`
}

func (s *Server) handleTrashDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Items []trashItem `json:"items"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		writeError(w, fmt.Errorf("so'rov tanasi: %w", err))
		return
	}
	if len(body.Items) == 0 || len(body.Items) > trashListLimit {
		writeError(w, fmt.Errorf("items: 1..%d ta element kerak", trashListLimit))
		return
	}
	ctx := r.Context()
	pending := []trashItem{}
	blocked := []trashBlocked{}
	for _, it := range body.Items {
		table, _, err := s.trashTable(it)
		if err != nil {
			blocked = append(blocked, trashBlocked{trashItem: it, Error: err.Error()})
			continue
		}
		recs, err := s.Store.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: it.ID}}, Limit: 1})
		switch {
		case err != nil:
			blocked = append(blocked, trashBlocked{trashItem: it, Error: err.Error()})
		case len(recs) == 0:
			blocked = append(blocked, trashBlocked{trashItem: it, Error: "topilmadi"})
		case recs[0].Fields["deleted"] != true:
			blocked = append(blocked, trashBlocked{trashItem: it, Error: "o'chirishga belgilanmagan"})
		default:
			pending = append(pending, it)
		}
	}
	deleted := []trashItem{}
	lastRefs := map[string][]trashRef{}
	for progress := true; progress && len(pending) > 0; {
		progress = false
		next := pending[:0:0]
		for _, it := range pending {
			refs, err := s.trashRefs(ctx, it)
			if err != nil {
				writeError(w, err)
				return
			}
			if len(refs) > 0 {
				lastRefs[it.Kind+"/"+it.Name+"/"+it.ID] = refs
				next = append(next, it)
				continue
			}
			if err := s.trashDeleteOne(ctx, it); err != nil {
				blocked = append(blocked, trashBlocked{trashItem: it, Error: err.Error()})
				continue
			}
			deleted = append(deleted, it)
			progress = true
		}
		pending = next
	}
	for _, it := range pending {
		blocked = append(blocked, trashBlocked{trashItem: it, Refs: lastRefs[it.Kind+"/"+it.Name+"/"+it.ID]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": deleted, "blocked": blocked})
}

// trashDeleteOne — bitta obyektni (hujjat bo'lsa tabel qismlari bilan) bitta tranzaksiyada o'chiradi.
func (s *Server) trashDeleteOne(ctx context.Context, it trashItem) error {
	table, sections, err := s.trashTable(it)
	if err != nil {
		return err
	}
	tx, err := s.Store.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, sec := range sections {
		if _, err := tx.DeleteWhere(ctx, sec, []storage.Condition{{Column: "doc_id", Op: storage.OpEq, Value: it.ID}}); err != nil {
			return fmt.Errorf("%s: %w", sec, err)
		}
	}
	n, err := tx.DeleteWhere(ctx, table, []storage.Condition{
		{Column: "id", Op: storage.OpEq, Value: it.ID},
		{Column: "deleted", Op: storage.OpEq, Value: true},
	})
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("o'chirilmadi (belgisi olib tashlangan bo'lishi mumkin)")
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	// Ilova fayllar (B29) obyekt bilan birga o'chadi (alohida so'rov: irmoq_attachments tranzaksiya API'sidan tashqarida).
	if as, ok := s.Store.(storage.AttachmentStore); ok {
		_ = as.DeleteAttachmentsOf(ctx, table, it.ID)
	}
	if ls, ok := s.Store.(storage.DocLinkStore); ok && it.Kind == "document" {
		_ = ls.DeleteDocLinksOf(ctx, storage.DocKey{Doc: it.Name, ID: it.ID})
	}
	if el, ok := s.Store.(storage.EventLog); ok {
		_ = el.AppendEvent(ctx, storage.ObjectEvent{Kind: it.Kind, Object: it.Name, ObjectID: it.ID, Action: "delete",
			User: storage.AuditUser(ctx), At: time.Now().UTC()})
	}
	return nil
}
