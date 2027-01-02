package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

func (s *Server) lookupDocument(name string) (*metadata.DocumentDef, error) {
	doc, ok := s.reg().Document(name)
	if !ok {
		return nil, fmt.Errorf("%w: document %q sxemada yo'q", storage.ErrNotFound, name)
	}
	return doc, nil
}

// documentBody — Create/Update so'rov tanasi VA Get javobining umumiy shakli.
type documentBody struct {
	Header   map[string]any              `json:"header"`
	Sections map[string][]map[string]any `json:"sections,omitempty"`
	// OneCCreate - 1C'dan to'ldirilgan qoralamadagi topilmagan elementlar (2026-12-07): hujjat bilan BITTA
	// tranzaksiyada yaratiladi (faqat yaratishda).
	OneCCreate []onecPending `json:"onec_create,omitempty"`
	// BasedOn - asos belgisi (2026-12-17, create_from_base.go): `interactive_create: false` hujjat uçun.
	BasedOn *docBasedOnRef `json:"-"`
	// Version - forma oçilgandagi versiya (0 - berilmagan, tekşiruvsiz): orada boşqa odam saqlagan bölsa 409.
	Version int64 `json:"version,omitempty"`
	// Incomplete - yarimta qoralama (0.60, draft.go): majburiy maydonlar böş bölişi mumkin, faqat `incomplete_drafts` hujjatda.
	Incomplete bool `json:"incomplete,omitempty"`
}

// decodeDocumentBody — documentBody'ni JSON'dan, raqamlarni json.Number
// sifatida saqlab o'qiydi (coerceFields bilan mos kelishi uchun).
func decodeDocumentBody(r *http.Request) (documentBody, error) {
	raw, err := decodeJSONRawObject(r)
	if err != nil {
		return documentBody{}, err
	}
	return documentBodyFromRaw(raw)
}

// documentBodyFromRaw - JSON'dan (json.Number bilan) o'qilgan obyektdan documentBody (2026-12-07: 1C'dan
// ommaviy sinxronlash ham shu yo'ldan o'tadi - qo'lda saqlash bilan bir xil tekshiruv).
func documentBodyFromRaw(raw map[string]any) (documentBody, error) {
	var body documentBody
	if h, ok := raw["header"]; ok {
		m, ok := h.(map[string]any)
		if !ok {
			return documentBody{}, fmt.Errorf("\"header\" — JSON obyekt bo'lishi kerak")
		}
		body.Header = m
	} else {
		body.Header = map[string]any{}
	}
	if secRaw, ok := raw["sections"]; ok {
		secMap, ok := secRaw.(map[string]any)
		if !ok {
			return documentBody{}, fmt.Errorf("\"sections\" — JSON obyekt bo'lishi kerak")
		}
		body.Sections = make(map[string][]map[string]any, len(secMap))
		for secName, rowsRaw := range secMap {
			rowsArr, ok := rowsRaw.([]any)
			if !ok {
				return documentBody{}, fmt.Errorf("\"sections.%s\" — JSON massiv bo'lishi kerak", secName)
			}
			rows := make([]map[string]any, len(rowsArr))
			for i, rowRaw := range rowsArr {
				row, ok := rowRaw.(map[string]any)
				if !ok {
					return documentBody{}, fmt.Errorf("\"sections.%s[%d]\" — JSON obyekt bo'lishi kerak", secName, i)
				}
				rows[i] = row
			}
			body.Sections[secName] = rows
		}
	}
	if v, ok := raw["version"]; ok && v != nil {
		n, _ := v.(json.Number)
		i, err := n.Int64()
		if err != nil || i < 0 {
			return documentBody{}, fmt.Errorf("\"version\" butun son bo'lishi kerak")
		}
		body.Version = i
	}
	if v, ok := raw["incomplete"]; ok && v != nil {
		if body.Incomplete, ok = v.(bool); !ok {
			return documentBody{}, fmt.Errorf("\"incomplete\" true/false bo'lishi kerak")
		}
	}
	if bo, err := parseDocBasedOnRef(raw["based_on"]); err != nil {
		return documentBody{}, err
	} else {
		body.BasedOn = bo
	}
	if oc, ok := raw["onec_create"]; ok && oc != nil {
		arr, ok := oc.([]any)
		if !ok {
			return documentBody{}, fmt.Errorf("\"onec_create\" — JSON massiv bo'lishi kerak")
		}
		for i, it := range arr {
			m, ok := it.(map[string]any)
			if !ok {
				return documentBody{}, fmt.Errorf("\"onec_create[%d]\" — {catalog, guid, id} obyekt bo'lishi kerak", i)
			}
			body.OneCCreate = append(body.OneCCreate, onecPending{Catalog: asString(m["catalog"]), GUID: asString(m["guid"]), ID: asString(m["id"])})
		}
	}
	return body, nil
}

// coerceDocumentHeader/coerceDocumentSections — documentBody'ning xom
// (json.Number-saqlangan) qiymatlarini FieldDef'larga mos Go-native
// qiymatlarga aylantiradi.
func coerceDocumentHeader(doc *metadata.DocumentDef, raw map[string]any) (map[string]any, error) {
	out, err := coerceFields(docHeaderFieldMap(doc), raw)
	return out, document.AtObject(err, metadata.PermDocuments, doc.Name)
}

// docDateField - hujjat sanasi (2026-12-06, 1C "Дата документа") tizim maydoni sifatida: sarlavhada
// e'lon qilinmaydi, lekin yaratish/tahrirda beriladi, ro'yxatda filtr va tartib.
var docDateField = metadata.FieldDef{Name: metadata.DocumentDateColumn, Type: metadata.TypeTimestamp}

// docHeaderFieldMap - sarlavha maydonlari + hujjat sanasi (yozish uchun).
func docHeaderFieldMap(doc *metadata.DocumentDef) map[string]metadata.FieldDef {
	m := fieldMap(doc.HeaderFields)
	m[metadata.DocumentDateColumn] = docDateField
	return m
}

func coerceDocumentSections(doc *metadata.DocumentDef, raw map[string][]map[string]any) (map[string][]map[string]any, error) {
	out := make(map[string][]map[string]any, len(raw))
	for secName, rows := range raw {
		fields, ok := doc.TabularSections[secName]
		if !ok {
			return nil, fmt.Errorf("noma'lum tabel qismi %q", secName)
		}
		known := fieldMap(fields)
		coercedRows := make([]map[string]any, len(rows))
		for i, row := range rows {
			cr, err := coerceFields(known, row)
			if err != nil {
				return nil, document.AtObject(document.AtRow(fmt.Errorf("%s[%d]: %w", secName, i, err), secName, i), metadata.PermDocuments, doc.Name)
			}
			coercedRows[i] = cr
		}
		out[secName] = coercedRows
	}
	return out, nil
}

// POST /api/v1/documents/{name} — document.Create ustidan yupqa qobiq.
func (s *Server) handleDocumentCreate(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	doc, err := s.lookupDocument(name)
	if err != nil {
		writeError(w, err)
		return
	}
	idem, ok := s.idemBegin(w, r) // B59: Idempotency-Key
	if !ok {
		return
	}

	body, err := decodeDocumentBody(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.checkCreateFromBase(r, doc, body.BasedOn); err != nil { // 2026-12-17: interactive_create
		writeError(w, err)
		return
	}
	if doc, err = saveRules(doc, body); err != nil {
		writeError(w, err)
		return
	}
	// 1C'dan to'ldirilgan qoralamadagi topilmagan elementlar (2026-12-07): yaratish rejasi, id'lar almashtiriladi.
	var onecRun *onecSyncRun
	if len(body.OneCCreate) > 0 {
		run, idmap, err := s.onecPrepareCreate(r, body.OneCCreate)
		if err != nil {
			s.writeOneCErr(w, err)
			return
		}
		onecRun = run
		onecReplaceIDs(&body, idmap)
	}
	header, err := coerceDocumentHeader(doc, body.Header)
	if err != nil {
		writeError(w, err)
		return
	}
	sections, err := coerceDocumentSections(doc, body.Sections)
	if err != nil {
		writeError(w, err)
		return
	}

	if !s.writeHiddenOK(w, r, metadata.PermDocuments, doc.Name, header) {
		return
	}
	if !s.rowWriteOK(r, metadata.PermDocuments, doc.Name, nil, header) {
		writeRowForbidden(w, nil)
		return
	}
	manual, err := externalResultInput(principalOf(r), doc, nil, header)
	if err != nil {
		writeError(w, err)
		return
	}
	// B67: yozishdan oldingi tekshiruv.
	if err := s.documentBeforeWrite(r, doc, "", true, header, sections); err != nil {
		writeError(w, err)
		return
	}

	parent, err := s.docLinkParent(r, doc, body.BasedOn) // 2026-12-25: hujjatlar bog'lanişi
	if err != nil {
		writeError(w, err)
		return
	}
	var id string
	if idem != nil || onecRun != nil || parent != nil {
		// Kalit, 1C'dan yangi elementlar va hujjat bitta tranzaksiyada (B59, 2026-12-07).
		err = s.inTx(r.Context(), func(tx storage.Tx) error {
			if onecRun != nil {
				if werr := writeAllTx(r.Context(), tx, onecRun.creates, onecRun.updates); werr != nil {
					return fmt.Errorf("1C elementlarini yozishda xato: %w", werr)
				}
			}
			var cerr error
			if id, cerr = document.CreateTx(r.Context(), tx, doc, header, sections); cerr != nil {
				return cerr
			}
			if parent != nil {
				if lt, ok := tx.(storage.DocLinkTx); ok {
					if lerr := lt.PutDocLink(r.Context(), storage.DocLink{Child: storage.DocKey{Doc: doc.Name, ID: id}, Parent: *parent}); lerr != nil {
						return lerr
					}
				}
			}
			if lerr := document.LogCreated(r.Context(), tx, doc, id, header); lerr != nil || idem == nil {
				return lerr
			}
			return idem.put(r.Context(), tx, http.StatusCreated, map[string]any{"id": id})
		})
	} else {
		id, err = document.Create(r.Context(), s.Store, doc, header, sections)
	}
	if err != nil {
		if s.idemFail(w, r, idem, err) {
			return
		}
		writeError(w, err)
		return
	}
	if onecRun != nil {
		for _, rp := range onecRun.reports {
			if rp.Created+rp.Updated > 0 {
				s.publishChange("catalog", rp.Catalog, "", "onec-sync", clientOf(r))
			}
		}
	}
	s.externalManual(r, doc, id, manual, nil, header)
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

// documentListQuery - hujjatlar ro'yxati so'rovi (deleted=false + so'rov parametrlari filtrlari) va
// filtr uchun ma'lum maydonlar. handleDocumentList va handleDocumentCounts (B38) umumiy.
// hidden - foydalanuvçidan yaşirilgan maydonlar: ular böyiça filtr va saralaş errHiddenField beradi.
func documentListQuery(doc *metadata.DocumentDef, r *http.Request, hidden map[string]bool) (storage.Query, map[string]metadata.FieldDef, error) {
	q := storage.Query{
		Table:     postgres.DocumentTable(doc.Name),
		Where:     []storage.Condition{{Column: "deleted", Op: storage.OpEq, Value: false}},
		OrderBy:   []string{metadata.DocumentDateColumn, "id"}, // hujjat sanasi bo'yicha (2026-12-06), teng sanada yaratilish tartibi
		OrderKeys: defaultOrder(doc.OrderBy),
	}
	known := docHeaderFieldMap(doc) // ?date__from=&date__to= (2026-12-06)
	known["posted"] = metadata.FieldDef{Name: "posted", Type: metadata.TypeBool}
	known["created_at"] = metadata.FieldDef{Name: "created_at", Type: metadata.TypeTimestamp} // ?created_at__from=&created_at__to= (2026-12-01)
	// Hujjat raqami (2026-09-17) - sarlavha maydoni EMAS (engine to'ldiradi),
	// lekin ro'yxatda u bo'yicha qidirish eng tabiiy filtr, shuning uchun
	// `posted`/`state` kabi alohida qo'shiladi.
	if doc.Numbering != nil {
		known["number"] = metadata.FieldDef{Name: "number", Type: metadata.TypeString, Length: doc.Numbering.MaxLen()}
	}
	if len(doc.States) > 0 {
		known["state"] = metadata.FieldDef{Name: "state", Type: metadata.TypeEnum, Values: doc.States}
	}
	search, err := hideListFields(&q, r, hidden, known, documentSearchPaths(doc))
	if err != nil {
		return q, known, err
	}
	if err := applyListFiltersSearch(&q, r, known, doc.SearchSet, search, sectionTableOf(doc)); err != nil { // search_fields (2026-12-17)
		return q, known, err
	}
	return q, known, nil
}

// journalWhere - `?journal=<nom>`: jurnalning `where:` şartini server qöllaydi. Maʼlumotnomani öqiş huquqi yöq odam mos
// elementlarni özi tanlay olmaydi; unga elementlar ham, ularning id'lari ham berilmaydi - faqat özi körişi mumkin bölgan
// hujjatlar qisqaradi (qator ruxsati odatdagidek). Şart yaşirin maydonga tegsa - errHiddenField (hideListFields kabi).
// Qaytgan sörovda bu parametr yöq.
func (s *Server) journalWhere(r *http.Request, doc *metadata.DocumentDef, hidden map[string]bool) (*http.Request, []storage.Condition, error) {
	qs := r.URL.Query()
	if !qs.Has("journal") {
		return r, nil, nil
	}
	name := qs.Get("journal")
	j, ok := s.reg().Journals[name]
	if !ok || !slices.Contains(j.Documents, doc.Name) {
		return r, nil, fmt.Errorf("query parametri \"journal\": %q jurnalida %q hujjati yo'q", name, doc.Name)
	}
	var out []storage.Condition
	for _, field := range slices.Sorted(maps.Keys(j.Where)) {
		f, _ := doc.Header(field)
		cat, ok := f.RefCatalog()
		if !ok {
			continue // sxema yuklanganda tekşirilgan (linkJournalWhere)
		}
		q := storage.Query{Table: postgres.CatalogTable(cat.Name), Where: []storage.Condition{{Column: "deleted", Op: storage.OpEq, Value: false}}}
		known, catHidden := fieldMap(cat.Attributes), s.hiddenFor(r, metadata.PermCatalogs, cat.Name)
		for _, attr := range slices.Sorted(maps.Keys(j.Where[field])) {
			if hidden[field] || catHidden[attr] {
				return r, nil, fmt.Errorf("%w: %q jurnali şarti", errHiddenField, name)
			}
			v, err := parseQueryValue(known[attr], j.Where[field][attr])
			if err != nil {
				return r, nil, fmt.Errorf("journal %q, where.%s.%s: %w", name, field, attr, err)
			}
			q.Where = append(q.Where, storage.Condition{Column: attr, Op: storage.OpEq, Value: v})
		}
		// Qator çeklovi (row_access) bor odam `acc__in` bilan ham faqat öz elementlarini tanlay oladi - bu yerda ham şunday.
		if p := principalOf(r); p.can(metadata.PermCatalogs, cat.Name, metadata.ActionRead) {
			conds, deny, err := p.scope(metadata.PermCatalogs, cat.Name, metadata.ActionRead).conditions()
			if err != nil {
				return r, nil, fmt.Errorf("%w: %w", errHiddenField, err)
			}
			if deny {
				out = append(out, storage.Condition{Column: field, Op: storage.OpIn, Value: []string{}})
				continue
			}
			q.Where = append(q.Where, conds...)
		}
		recs, err := s.Store.Find(r.Context(), q)
		if err != nil {
			return r, nil, fmt.Errorf("journal %q, where.%s: %w", name, field, err)
		}
		ids := make([]string, len(recs))
		for i, rec := range recs {
			ids[i] = rec.ID
		}
		out = append(out, storage.Condition{Column: field, Op: storage.OpIn, Value: ids})
	}
	qs.Del("journal")
	r2 := r.Clone(r.Context())
	r2.URL.RawQuery = qs.Encode()
	return r2, out, nil
}

// GET /api/v1/documents/{name}/counts (B38, 2026-12-01) - ro'yxat sanagichlari: {"total","posted","draft","deleted"}.
// Ro'yxat bilan BIR XIL filtrlar (q, sana oralig'i, havola ...) va qator ruxsati (RLS) qo'llanadi; faqat
// `posted`, sahifalash, tartib va include_deleted e'tiborga olinmaydi (kartochkalar taqsimotni ko'rsatadi).
func (s *Server) handleDocumentCounts(w http.ResponseWriter, r *http.Request) {
	doc, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	qs := r.URL.Query()
	for _, k := range []string{"posted", "limit", "offset", "sort", "order", "include_deleted", "only_deleted", "format", "lang"} {
		qs.Del(k)
	}
	r2 := r.Clone(r.Context())
	r2.URL.RawQuery = qs.Encode()
	base, _, err := documentListQuery(doc, r2, s.hiddenFor(r, metadata.PermDocuments, doc.Name))
	if err != nil {
		writeListError(w, err)
		return
	}
	conds, deny, err := principalOf(r).scope(metadata.PermDocuments, s.canonicalName(metadata.PermDocuments, doc.Name), metadata.ActionRead).conditions()
	if err != nil {
		writeRowForbidden(w, err)
		return
	}
	res := map[string]int64{"total": 0, "posted": 0, "draft": 0, "deleted": 0}
	if deny {
		writeJSON(w, http.StatusOK, res)
		return
	}
	// deleted şarti tuşadi: belgilanganlar ham şu sörovda sanaladi.
	base.Where = append(slices.DeleteFunc(base.Where, func(c storage.Condition) bool { return c.Column == "deleted" && c.Op == storage.OpEq }), conds...)

	fc, ok := s.Store.(storage.FlagCounter)
	if !ok {
		writeError(w, fmt.Errorf("bu ombor CountFlags ni qöllamaydi: %T", s.Store))
		return
	}
	n, err := fc.CountFlags(r.Context(), base, map[string]bool{"deleted": false, "posted": true}, map[string]bool{"deleted": false, "posted": false}, map[string]bool{"deleted": true})
	if err != nil {
		writeError(w, fmt.Errorf("document %q: sanashda xato: %w", doc.Name, err))
		return
	}
	res["posted"], res["draft"], res["deleted"] = n[0], n[1], n[2]
	res["total"] = res["posted"] + res["draft"]
	writeJSON(w, http.StatusOK, res)
}

// GET /api/v1/documents/{name}?<sarlavha maydoni>=<qiymat>&posted=true&
// limit=N&offset=M (2026-09-14, veb-interfeys uchun) — hujjatlar ro'yxati,
// FAQAT sarlavhalar (tabel qismlari — GET .../{id}). O'chirilganlar
// qaytarilmaydi (catalog ro'yxati bilan bir xil). Tartib — "id" (UUIDv7 —
// yaratilish tartibi, unikal — offset sahifalari barqaror).
func (s *Server) handleDocumentList(w http.ResponseWriter, r *http.Request) {
	r, lang, xl, wantCols := s.listExportRequest(r) // ?format=xlsx (B21), columns (B25)
	doc, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}

	hidden := s.hiddenFor(r, metadata.PermDocuments, doc.Name)
	r, where, err := s.journalWhere(r, doc, hidden) // ?journal=
	if err != nil {
		writeListError(w, err)
		return
	}
	q, known, err := documentListQuery(doc, r, hidden)
	if err != nil {
		writeListError(w, err)
		return
	}
	q.Where = append(q.Where, where...)
	if !s.applyRowScope(w, r, &q, metadata.PermDocuments, doc.Name) {
		return
	}

	recs, err := s.Store.Find(r.Context(), q)
	if err != nil {
		writeError(w, fmt.Errorf("document %q: o'qishda xato: %w", doc.Name, err))
		return
	}
	out := make([]map[string]any, len(recs))
	for i, rec := range recs {
		out[i] = recordJSON(rec)
	}
	if err := s.attachListTotals(r.Context(), doc, out); err != nil {
		writeError(w, err)
		return
	}
	if !xl {
		if err := s.attachIncomplete(r.Context(), principalOf(r), doc, recs, out); err != nil {
			writeError(w, err)
			return
		}
	}
	if xl {
		var cols []listCol
		if doc.Numbering != nil {
			cols = append(cols, listCol{name: "number", label: word(xlsxNumberWord, lang), f: known["number"]})
		}
		cols = append(cols, listCol{name: metadata.DocumentDateColumn, label: word(xlsxCreatedWord, lang), f: known[metadata.DocumentDateColumn]})
		cols = append(cols, fieldCols(doc.HeaderFields, hidden, lang)...)
		if len(doc.States) > 0 {
			st := known["state"]
			st.ValueSynonyms = doc.StateSynonyms
			cols = append(cols, listCol{name: "state", label: word(xlsxStateWord, lang), f: st})
		}
		for _, lt := range doc.ListTotals {
			label := pickSyn(lt.Field.Synonyms, lang, lt.Field.Name)
			cols = append(cols, listCol{name: lt.Key(), label: label, f: lt.Field})
			for _, row := range out {
				if t, ok := row["_totals"].(map[string]any); ok {
					row[lt.Key()] = t[lt.Key()]
				}
			}
		}
		cols = append(cols, listCol{name: "posted", label: word(xlsxPostedWord, lang), f: known["posted"]})
		s.writeListXLSX(w, r, doc.Name, pickSyn(doc.Synonyms, lang, doc.Name), lang, pickListCols(cols, wantCols), maskList(out, hidden))
		return
	}
	writeJSON(w, http.StatusOK, maskList(expandCharsList(out, charFieldNames(doc.HeaderFields)), hidden))
}

// fetchDocument — bitta hujjatning sarlavhasi + BARCHA tabel qismlarini
// (TabularOrder tartibida, har biri line_no bo'yicha o'sish tartibida)
// o'qiydi. document.Update/Unpost'dagi findByID bilan bir xil semantika
// (topilmasa storage.ErrNotFound), lekin bu paket document.go'ning
// eksport qilinmagan findByID'ini chaqira olmaydi — shuning uchun
// mustaqil, ekvivalent implementatsiya (peer paket, businesslogic/posting/
// document/storage/sqlite'dagi kabi ataylab nusxa ko'chirish naqshi).
// recordVersion - o'qilgan yozuvning versiyasi (yo'q bo'lsa 0 - tekshiruvsiz). O'tkazish shu versiyaga bog'lanadi
// (posting.Input.ExpectVersion): fetchDocument'dan keyingi tahrir eski mazmunni o'tkazib yubormasin.
func recordVersion(rec storage.Record) int64 {
	v, _ := rec.Fields["version"].(int64)
	return v
}

func (s *Server) fetchDocument(ctx context.Context, doc *metadata.DocumentDef, id string) (storage.Record, map[string][]map[string]any, error) {
	header, err := s.fetchHeader(ctx, doc, id)
	if err != nil {
		return storage.Record{}, nil, err
	}
	sections, err := s.fetchSections(ctx, doc, id)
	if err != nil {
		return storage.Record{}, nil, err
	}
	return header, sections, nil
}

// fetchOneState - fetchDocument, lekin sarlavha va jadval qismlari bitta holatdan: ular alohida öqiladi, orada hujjat
// saqlangan bölsa (har yoziş versiyani oşiradi) qayta öqiladi.
func (s *Server) fetchOneState(ctx context.Context, doc *metadata.DocumentDef, id string) (storage.Record, map[string][]map[string]any, error) {
	header, err := s.fetchHeader(ctx, doc, id)
	for err == nil {
		var sections map[string][]map[string]any
		if sections, err = s.fetchSections(ctx, doc, id); err != nil {
			break
		}
		if len(sections) == 0 {
			return header, sections, nil
		}
		was := recordVersion(header)
		if header, err = s.fetchHeader(ctx, doc, id); err == nil && recordVersion(header) == was {
			return header, sections, nil
		}
	}
	return storage.Record{}, nil, err
}

func (s *Server) fetchHeader(ctx context.Context, doc *metadata.DocumentDef, id string) (storage.Record, error) {
	return fetchHeaderFrom(ctx, s.Store, doc, id)
}

func fetchHeaderFrom(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string) (storage.Record, error) {
	recs, err := store.Find(ctx, storage.Query{
		Table: postgres.DocumentTable(doc.Name),
		Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}},
	})
	if err != nil {
		return storage.Record{}, fmt.Errorf("document %q (%s): o'qishda xato: %w", doc.Name, id, err)
	}
	if len(recs) == 0 {
		return storage.Record{}, fmt.Errorf("%w: document %q, id=%s", storage.ErrNotFound, doc.Name, id)
	}
	return recs[0], nil
}

func (s *Server) fetchSections(ctx context.Context, doc *metadata.DocumentDef, id string) (map[string][]map[string]any, error) {
	return fetchSectionsFrom(ctx, s.Store, doc, id)
}

func fetchSectionsFrom(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string) (map[string][]map[string]any, error) {
	sections := make(map[string][]map[string]any, len(doc.TabularOrder))
	for _, secName := range doc.TabularOrder {
		secTable := postgres.DocumentSectionTable(doc.Name, secName)
		rows, err := store.Find(ctx, storage.Query{
			Table:   secTable,
			Where:   []storage.Condition{{Column: "doc_id", Op: storage.OpEq, Value: id}},
			OrderBy: []string{"line_no"},
		})
		if err != nil {
			return nil, fmt.Errorf("document %q (%s): %s o'qishda xato: %w", doc.Name, id, secName, err)
		}
		out := make([]map[string]any, len(rows))
		for i, row := range rows {
			m := make(map[string]any, len(row.Fields))
			for k, v := range row.Fields {
				if k == "doc_id" || k == "line_no" {
					continue
				}
				m[k] = v
			}
			out[i] = m
		}
		sections[secName] = out
	}
	return sections, nil
}

// GET /api/v1/documents/{name}/{id}
func (s *Server) handleDocumentGet(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	id := r.PathValue("id")
	doc, err := s.lookupDocument(name)
	if err != nil {
		writeError(w, err)
		return
	}
	out, err := s.documentView(r, doc, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// documentView - hujjat foydalanuvçi köradigan holda (yaşirin maydonlarsiz).
func (s *Server) documentView(r *http.Request, doc *metadata.DocumentDef, id string) (map[string]any, error) {
	var header storage.Record
	var sections map[string][]map[string]any
	err := s.docs.read(r.Context(), id, func() (err error) { // tahrirning oraliq holati körinmasin
		header, sections, err = s.fetchOneState(r.Context(), doc, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := rowReadable(r, metadata.PermDocuments, doc.Name, header.Fields); err != nil {
		return nil, err
	}
	out := map[string]any{
		"header":   maskMap(expandChars(recordJSON(header), charFieldNames(doc.HeaderFields)), s.hiddenFor(r, metadata.PermDocuments, doc.Name)),
		"sections": sections,
	}
	if info := s.draftInfo(principalOf(r), draftBlanks(doc, header.Fields, sections), incompleteInfoMax); info != nil {
		out["blanks"] = info // yarimta qoralama: nimalar töldirilmagan
	}
	if lock := s.periodLockInfo(r.Context(), doc, id, header.Fields); lock != nil {
		out["period_lock"] = lock
	}
	return out, nil
}

// periodLockInfo (O195) - hujjat sanasi şu foydalanuvçi uçun yopilgan davrda: {date - qaysi kungaça yopiq, role - rolining öz sanasimi}.
// Forma uni oçilişda aytadi, rad etiş esa avvalgidek yozuvda. Sozlama öqilmasa hujjat baribir köriladi: xatoni yozuv aytadi.
func (s *Server) periodLockInfo(ctx context.Context, doc *metadata.DocumentDef, id string, header map[string]any) map[string]any {
	date := docDateOf(header)
	var pe *storage.PeriodLockedError
	if date.IsZero() || !errors.As(storage.CheckPeriodLock(ctx, s.Store, date), &pe) {
		return nil
	}
	day := pe.Lock.Format("2006-01-02")
	if posted, _ := header["posted"].(bool); posted && doc.ClosesPeriod && pe.Role == "" { // davrni şu hujjatning özi yopgan: uni bekor qiliş davrni qayta oçadi
		if last, listed, err := storage.LastCloser(ctx, s.Store, id, day); err != nil || last || !listed {
			return nil
		}
	}
	return map[string]any{"date": day, "role": pe.Role != ""}
}

// PUT /api/v1/documents/{name}/{id} — document.Update ustidan yupqa qobiq.
// "header" QISMAN (faqat berilgan maydonlar), "sections"dagi HAR BIR BO'LIM
// TO'LIQ almashtiriladi — document.Update'ning o'zi bilan bir xil semantika
// (qarang document/document.go, Update doc-izohi).
func (s *Server) handleDocumentUpdate(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	id := r.PathValue("id")
	doc, err := s.lookupDocument(name)
	if err != nil {
		writeError(w, err)
		return
	}

	if err := s.externalLocked(r.Context(), doc, id); err != nil { // K1: taşqi tizim tasdiqlagan hujjat
		writeError(w, err)
		return
	}
	free, err := s.docs.use(id) // tahriri ketayotgan hujjatga tegilmaydi (docgate.go)
	if err != nil {
		writeError(w, err)
		return
	}
	defer free()
	if err := s.gate.blocked(id); err != nil { // qayta ötkaziş uni vaqtinça bekor qilgan, bu qoralama emas
		writeError(w, err)
		return
	}

	body, err := decodeDocumentBody(r)
	if err != nil {
		writeError(w, err)
		return
	}
	full := doc
	if doc, err = saveRules(doc, body); err != nil {
		writeError(w, err)
		return
	}
	header, err := coerceDocumentHeader(doc, body.Header)
	if err != nil {
		writeError(w, err)
		return
	}
	sections, err := coerceDocumentSections(doc, body.Sections)
	if err != nil {
		writeError(w, err)
		return
	}

	if body.Incomplete {
		if err := s.queuedComplete(r.Context(), full, id, header, sections); err != nil {
			writeError(w, err)
			return
		}
	}

	if !s.writeHiddenOK(w, r, metadata.PermDocuments, doc.Name, header) {
		return
	}
	stored := s.existingFields(r.Context(), metadata.PermDocuments, doc.Name, id)
	if !s.rowWriteOK(r, metadata.PermDocuments, doc.Name, stored, header) {
		writeRowForbidden(w, nil)
		return
	}
	manual, err := externalResultInput(principalOf(r), doc, stored, header)
	if err != nil {
		if v, _ := stored["version"].(int64); body.Version > 0 && v != body.Version { // forma tasdiqdan oldin oçilgan
			err = fmt.Errorf("document: %s (%s): %w - hujjat formadan keyin o'zgargan, qayta oching", doc.Name, id, storage.ErrStaleState)
		}
		writeError(w, err)
		return
	}

	if err := s.documentBeforeWrite(r, doc, id, false, header, sections); err != nil { // B67
		writeError(w, err)
		return
	}
	inScope := s.rowCheck(r, metadata.PermDocuments, doc.Name)
	was := stored
	ctx := document.WithRowCheck(r.Context(), func(fields map[string]any) error { // yozilayotgan yozuvning özi, eski va yangi holati
		was = fields
		if err := inScope(fields); err != nil {
			return err
		}
		return inScope(mergeFields(fields, header))
	})
	if err := s.approvalBeforeWrite(r.Context(), doc, id); err != nil {
		writeError(w, err)
		return
	}
	version, err := document.UpdateAt(ctx, s.Store, doc, id, body.Version, header, sections)
	if err != nil {
		writeError(w, err)
		return
	}
	s.approvalAfterWrite(r.Context(), doc, id, principalName(r))
	s.externalManual(r, doc, id, manual, was, header)
	if body.Version > 0 { // forma oçiq qoladi (masalan ötkaziş rad etildi) - keyingi saqlaşga yangi versiya kerak
		writeJSON(w, http.StatusOK, map[string]any{"version": version})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// postRequest — POST .../post so'rov tanasi. Period va Prefetch NEGA
// ANIQ so'ralishi kerak — qarang doc.go, "Document.Post — Period/Prefetch
// NEGA so'rov tanasida talab qilinadi" bo'limi.
type postRequest struct {
	Period      string                `json:"period"`
	Prefetch    []balanceQueryRequest `json:"prefetch,omitempty"`
	MaxAttempts int                   `json:"max_attempts,omitempty"`
	// Interactive / Confirmed (B67): foydalanuvchi interfeysdan o'tkazmoqda - `post_question` bajariladi;
	// savolga "ha" deyilgan bo'lsa Confirmed. REST integratsiyalari (Interactive=false) savolsiz o'tkazadi.
	Interactive bool `json:"interactive,omitempty"`
	Confirmed   bool `json:"confirmed,omitempty"`
	// Group: guruhlab ötkaziş (röyxatda bir neçta hujjat tanlangan) - töxtagan qayta ötkaziş navbatidagi hujjat rad etiladi.
	Group bool `json:"group,omitempty"`
}

// POST /api/v1/documents/{name}/{id}/post — posting.PostDocument ustidan
// yupqa qobiq. Hujjatning joriy header/sections'i AVVAL DB'dan o'qiladi
// (posting.Input buni mijozdan qayta so'ramaydi — u allaqachon
// document.Create/Update orqali yozilgan bo'lishi kerak).
func (s *Server) handleDocumentPost(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	id := r.PathValue("id")
	doc, err := s.lookupDocument(name)
	if err != nil {
		writeError(w, err)
		return
	}

	var req postRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	ctx, release, err := s.gate.enter(noGateWait(r.Context())) // qayta ötkaziş paytida rad etiladi (postgate.go)
	if err != nil {
		writeError(w, err)
		return
	}
	defer release()
	r = r.WithContext(ctx)
	free, err := s.docs.use(id) // tahriri ketayotgan hujjatga tegilmaydi (docgate.go)
	if err != nil {
		writeError(w, err)
		return
	}
	defer free()
	// period ixtiyoriy (2026-12-06): berilmasa - hujjat sanasi (1C kabi, harakatlar hujjat sanasi bilan).
	var period time.Time
	if req.Period != "" {
		period, err = time.Parse(time.RFC3339, req.Period)
		if err != nil {
			writeError(w, fmt.Errorf("\"period\" RFC3339 sifatida tahlil qilinmadi: %w", err))
			return
		}
		period = period.UTC() // tekşiruv va saqlaş bir xil kunni körsin (coerce.go, TypeTimestamp)
	}

	prefetch := make([]storage.BalanceQuery, len(req.Prefetch))
	for i, pr := range req.Prefetch {
		bq, err := buildBalanceQuery(s.reg(), pr)
		if err != nil {
			writeError(w, fmt.Errorf("prefetch[%d]: %w", i, err))
			return
		}
		prefetch[i] = bq
	}

	header, sections, err := s.fetchDocument(r.Context(), doc, id)
	if err != nil {
		writeError(w, err)
		return
	}
	// Doira aynan ötkaziladigan versiyada tekşiriladi (ExpectVersion): ruxsat tekşiruvidan keyin hujjat özgargan bölişi mumkin.
	inScope := s.rowCheck(r, metadata.PermDocuments, doc.Name)
	if err := inScope(header.Fields); err != nil {
		writeError(w, err)
		return
	}
	if err := requirePostable(doc); err != nil {
		writeError(w, err)
		return
	}
	if req.Group && header.Fields["posted"] != true && header.Fields["deleted"] != true {
		queued, err := s.queuedIDs(r.Context())
		if err == nil && queued[id] != nil {
			err = errRepostStopped
		}
		if err != nil {
			writeError(w, err)
			return
		}
	}
	if err := checkComplete(r.Context(), doc, header.Fields, sections); err != nil { // savol va taşqi tizimdan oldin
		writeError(w, err)
		return
	}
	if period.IsZero() {
		period, _ = header.Fields[metadata.DocumentDateColumn].(time.Time)
		if period.IsZero() {
			writeError(w, fmt.Errorf("\"period\" berilmagan va hujjat sanasi yo'q (RFC3339, masalan \"2026-09-09T00:00:00Z\")"))
			return
		}
	}
	approved, err := s.approvalGatePost(r.Context(), doc, id, header.Fields, sections, period) // kelishuv (2026-12-07)
	if err != nil {
		writeError(w, err)
		return
	}
	// Hujjat sanasi ham, sörovdagi davr ham: biri bilan ikkinçisini çetlab ötib bölmasin (postrights.go).
	if err := s.requireBackdate(principalOf(r), doc, header.Fields, period, docDateOf(header.Fields)); err != nil {
		writeError(w, err)
		return
	}
	if req.Interactive {
		period = s.operativeMoment(doc, period)
		header.Fields[metadata.DocumentDateColumn] = period // skript va savol ham şu sanani köradi
		if err := s.postQuestion(r, doc, id, req.Confirmed, header.Fields, sections); err != nil {
			writeError(w, err)
			return
		}
	}
	// K1 (2026-12-12): post_external - taşqi tizim tasdiği (fiskal çek va h.k.) ötkazişdan oldin.
	if refetch, err := s.externalBeforePost(r.Context(), principalName(r), doc, id, header.Fields, inScope); err != nil {
		writeError(w, err)
		return
	} else if refetch {
		if header, sections, err = s.fetchDocument(r.Context(), doc, id); err != nil {
			writeError(w, err)
			return
		}
		if err := inScope(header.Fields); err != nil {
			writeError(w, err)
			return
		}
		if approved, err = s.approvalGatePost(r.Context(), doc, id, header.Fields, sections, period); err != nil {
			writeError(w, err)
			return
		}
	}
	headerVals := make(map[string]interface{}, len(header.Fields))
	for k, v := range header.Fields {
		headerVals[k] = v
	}
	sectionVals := make(map[string][]map[string]interface{}, len(sections))
	for k, rows := range sections {
		rv := make([]map[string]interface{}, len(rows))
		for i, row := range rows {
			rv[i] = row
		}
		sectionVals[k] = rv
	}

	operative := isOperative(period, s.now())
	result, err := posting.PostDocument(r.Context(), s.reg(), s.Store, posting.Input{
		Document:      doc,
		DocumentID:    id,
		Period:        period,
		Operative:     operative,
		CheckPast:     true,
		Header:        headerVals,
		Sections:      sectionVals,
		ExpectVersion: recordVersion(header),
		Check:         approved,
		Prefetch:      prefetch,
		MaxAttempts:   req.MaxAttempts,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	s.publishNotifications(result.Notifications, principalName(r)) // B72: notify(...) - Commit'dan keyin
	addUserMessages(r.Context(), result.Messages)                  // user_message(...) - Commit'dan keyin
	if result.Outbox > 0 {
		s.wakeOutbox() // outbox.send(...) - Commit'dan keyin darhol yuborish
	}
	movements, entries, records := postResultFor(principalOf(r), doc, result) // huquqi yöq maʼlumot qaytmaydi (postresult.go)
	out := map[string]any{
		"messages":  result.Messages,
		"movements": movements,
		"entries":   entries,
		"records":   records,
		"attempts":  result.Attempts,
		"operative": operative,
		"number":    result.Number, // faqat numbering.assign: post va raqam shu o'tkazishda berilgan bo'lsa
	}
	if warns := s.pastWarnings(r.Context(), result.PastShortages); len(warns) > 0 {
		out["warnings"] = warns // öz sanasida qoldiq yetmagan (pastshortage.go)
	}
	writeJSON(w, http.StatusOK, out)
}

// isOperative — 1C'dagi operativ o'tkazish: hujjat sanasi BUGUN (2026-09-16).
// Taqqoslash "devor soati" bo'yicha: UI sanani brauzerdagi mahalliy vaqt
// sifatida "...Z" ko'rinishida yuboradi (qarang ui/app.js, fromLocalInput),
// shuning uchun period'ning o'z yozilgan kun-oy-yili serverning mahalliy
// kuni bilan solishtiriladi (UTC'ga o'girilmaydi). O'tgan yoki kelajak sana —
// operativ emas (1C'da ham kelajak sanani operativ o'tkazib bo'lmaydi).
func isOperative(period, now time.Time) bool {
	py, pm, pd := period.UTC().Date() // bazadagi qiymat bilan bir xil kun (mintaqa surilişi bilan kelgan sana ham)
	ny, nm, nd := now.Date()
	return py == ny && pm == nm && pd == nd
}

// operativeMoment - interfeysdan BUGUNGI sana bilan ötkazilayotgan hujjatning vaqti: ötkaziş payti (0.59; 1C «operativ vaqt
// belgisi»). Şunda bugungi hujjatlar ötkazilgan tartibda turadi va qayta ötkazişda kirim çiqimdan keyin çiqib qolmaydi. Bir
// soniyada ikkitasi ötsa keyingisi bir soniya keyin (server jarayoni içida). Özgarmaydi: orqa yoki kelajak sana, davr
// yopuvçi hujjat (uning vaqti - davr oxiri), boşqa dastur yuborgan hujjat va ötkazilganni tahrirlaş.
func (s *Server) operativeMoment(doc *metadata.DocumentDef, period time.Time) time.Time {
	now := s.now()
	if doc.ClosesPeriod || !isOperative(period, now) {
		return period
	}
	at := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), now.Second(), 0, time.UTC)
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if next := s.opLast.Add(time.Second); !at.After(s.opLast) && isOperative(next, now) {
		at = next
	}
	s.opLast = at
	return at
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// POST /api/v1/documents/{name}/{id}/unpost — document.Unpost ustidan
// yupqa qobiq.
func (s *Server) handleDocumentUnpost(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	id := r.PathValue("id")
	doc, err := s.lookupDocument(name)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.externalLocked(r.Context(), doc, id); err != nil { // K1: taşqi tizim tasdiqlagan hujjat
		writeError(w, err)
		return
	}
	ctx, release, err := s.gate.enter(noGateWait(r.Context())) // qayta ötkaziş paytida rad etiladi (postgate.go)
	if err != nil {
		writeError(w, err)
		return
	}
	defer release()
	r = r.WithContext(ctx)
	free, err := s.docs.use(id) // tahriri ketayotgan hujjatga tegilmaydi (docgate.go)
	if err != nil {
		writeError(w, err)
		return
	}
	defer free()
	ctx = document.WithRowCheck(document.WithSchema(r.Context(), s.reg()), s.rowCheck(r, metadata.PermDocuments, doc.Name))
	ctx = document.WithUnpostTx(ctx, func(ctx context.Context, tx storage.Tx) error {
		return settleQueued(ctx, tx, docRef{Doc: doc.Name, ID: id})
	})
	ctx, past := withUnpostPast(ctx)
	ctx, done := s.withBefore(ctx, r, doc, id)
	if err := document.Unpost(ctx, s.Store, doc, id); err != nil {
		writeError(w, err)
		return
	}
	done()
	s.writeUnposted(w, r, *past)
}
