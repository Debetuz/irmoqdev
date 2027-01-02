package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// POST /api/v1/query/exec — so'rov tilidagi INSERT / UPDATE / DELETE (2026-12-07; query/dml.go).
//
//	{"query": "UPDATE Catalog.Items AS i SET price = i.price * 1.1 WHERE i.unit = &U", "params": {"U": "..."}, "dry_run": true}
//	-> {"kind": "UPDATE", "object": "Catalog.Items", "affected": 12, "sample": [{"id": "...", "price": "11.55"}, ...]}
//
// Yozish platformaning oddiy yo'lidan: har yozuv uchun turlar (coerceFields), required_when, ierarxiya, before_write,
// hujjatda formula va "o'tkazilgan bo'lmasin" tekshiruvi, versiya (boshqa foydalanuvchi o'zgartirgan bo'lsa - xato);
// hammasi BITTA tranzaksiyada (bitta xato - hech narsa o'zgarmaydi). DELETE - o'chirish belgisi. Ruxsat: so'rov konsoli
// (`system: query`) va nishon obyektga yozish; qator cheklovi yoki yashirin maydoni bor foydalanuvchiga berilmaydi.
// dry_run - nima o'zgarishini qaytaradi, yozmaydi (UI tasdiq oynasi shundan).

const dmlMaxRows = 10000

var errDMLTooMany = fmt.Errorf("DML bitta bajarishda %d tadan ortiq yozuvni o'zgartirmaydi - WHERE bilan bo'laklang", dmlMaxRows)

type dmlRequest struct {
	Query  string         `json:"query"`
	Params map[string]any `json:"params"`
	DryRun bool           `json:"dry_run"`
}

// dmlOp — bitta yozuv o'zgarishi.
type dmlOp struct {
	id      string
	version int64
	fields  map[string]any
}

func (s *Server) handleQueryExec(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	if p.restricted() {
		writeRowForbidden(w, fmt.Errorf("so'rov tilidagi o'zgartirish qator cheklovi yoki yashirin maydoni bor foydalanuvchiga ochilmaydi"))
		return
	}
	var req dmlRequest
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		writeError(w, fmt.Errorf("so'rov tanasi JSON emas: %w", err))
		return
	}
	if req.Query == "" {
		writeError(w, errQueryEmpty)
		return
	}
	plan, err := query.PrepareDML(req.Query, s.reg())
	if err != nil {
		writeError(w, err)
		return
	}
	group := metadata.PermCatalogs
	if plan.Group == "document" {
		group = metadata.PermDocuments
	}
	if p != nil && !p.can(group, plan.Object, metadata.ActionWrite) {
		writeRowForbidden(w, fmt.Errorf("%s.%s'ga yozish ruxsati yo'q", plan.Group, plan.Object))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	r = r.WithContext(ctx)

	held := &msgWriter{} // skript xabarlari yozuv bazaga tuşgaç çiqadi: bitta qator rad etilsa hammasi bekor böladi
	ops, creates, err := s.dmlOps(r.WithContext(context.WithValue(ctx, userMsgKey{}, held)), plan, req.Params)
	if err != nil {
		writeError(w, err)
		return
	}
	objName := map[string]string{"catalog": "Catalog.", "document": "Document."}[plan.Group] + plan.Object
	sample := []map[string]any{}
	for _, op := range append(append([]dmlOp{}, creates...), ops...) {
		if len(sample) >= 20 {
			break
		}
		m := map[string]any{"id": op.id}
		for k, v := range op.fields {
			m[k] = v
		}
		sample = append(sample, m)
	}
	resp := map[string]any{"kind": plan.Kind, "object": objName, "affected": len(ops) + len(creates), "sample": sample, "dry_run": req.DryRun}
	if req.DryRun {
		writeJSON(w, http.StatusOK, resp)
		return
	}

	table := postgres.CatalogTable(plan.Object)
	var doc *metadata.DocumentDef
	var marked []docRef // öçirişga belgilanadigan hujjatlar
	if plan.Group == "document" {
		table = postgres.DocumentTable(plan.Object)
		doc, _ = s.reg().Document(plan.Object)
		// Formadagi belgilaş bilan bir xil şart (handleDocumentDeletionMark): qayta ötkaziş ketmayapti, hujjat tahrirlanmayapti.
		gctx, release, err := s.gate.enter(noGateWait(ctx))
		if err != nil {
			writeError(w, err)
			return
		}
		defer release()
		ctx = gctx
		for _, op := range ops {
			free, err := s.docs.use(op.id)
			if err != nil {
				writeError(w, fmt.Errorf("%s (%s): %w", objName, op.id, err))
				return
			}
			defer free()
			if plan.Kind == "DELETE" {
				marked = append(marked, docRef{Doc: doc.Name, ID: op.id})
			}
		}
		for _, op := range ops {
			if err := s.approvalBeforeWrite(ctx, doc, op.id); err != nil {
				writeError(w, err)
				return
			}
		}
	}
	// Yozilgan qator - tarixdagi hodisa hududi; qator qoidasi yöq obyektda kerak emas.
	scoped := len(s.rowRuleFields(group, plan.Object)) > 0
	if err := s.prepareEvents(ctx); err != nil {
		writeError(w, err)
		return
	}
	user := principalName(r)
	action := map[string]string{"INSERT": "create", "UPDATE": "update", "DELETE": "mark"}[plan.Kind]
	event := func(tx storage.Tx, id string, row map[string]any) error {
		return eventInTx(ctx, tx, storage.ObjectEvent{Kind: plan.Group, Object: plan.Object, ObjectID: id, Action: action, User: user, Detail: "query", Scope: s.scopeOf(group, plan.Object, row)})
	}
	moves := treeMoves{}
	if cat, ok := s.reg().Catalog(plan.Object); ok && plan.Group == "catalog" {
		for _, op := range ops {
			moves.add(cat, op.id, op.fields)
		}
	}
	write := func(tx storage.Tx) error {
		if len(creates) > 0 {
			recs := make([]storage.Record, len(creates))
			for i, c := range creates {
				recs[i] = storage.Record{Table: table, ID: c.id, Fields: c.fields}
			}
			if err := tx.BulkInsert(ctx, table, recs); err != nil {
				return err
			}
			for _, c := range creates {
				if err := event(tx, c.id, c.fields); err != nil {
					return err
				}
			}
		}
		for _, op := range ops {
			if err := tx.Update(ctx, table, op.id, op.fields, op.version); err != nil {
				return fmt.Errorf("%s (%s): %w", objName, op.id, err)
			}
			if !scoped {
				if err := event(tx, op.id, nil); err != nil {
					return err
				}
				continue
			}
			rd, err := storage.ReaderOf(tx)
			if err != nil {
				return err
			}
			recs, err := rd.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: op.id}}})
			if err != nil {
				return fmt.Errorf("%s (%s): %w", objName, op.id, err)
			}
			if len(recs) != 1 {
				return fmt.Errorf("%s (%s): %w", objName, op.id, storage.ErrNotFound)
			}
			if err := event(tx, op.id, recs[0].Fields); err != nil {
				return err
			}
		}
		if len(marked) == 0 {
			return nil
		}
		return settleQueued(ctx, tx, marked...) // belgi keyin olinsa töxtagan navbat uni qayta ötkazmaydi
	}
	err = s.inTx(ctx, func(tx storage.Tx) error {
		return moves.write(ctx, tx, func() error { return write(tx) })
	})
	if err != nil {
		writeError(w, err)
		return
	}
	addUserMessages(ctx, held.msgs)
	if doc != nil && doc.Approval != nil {
		for _, op := range ops {
			s.approvalAfterWrite(ctx, doc, op.id, user)
		}
	}
	s.publishChange(plan.Group, plan.Object, "", action, r.Header.Get("X-Irmoq-Client"))
	writeJSON(w, http.StatusOK, resp)
}

// dmlRaw — so'rov natijasi qiymatini coerceFields kutadigan JSON ko'rinishiga keltiradi. Butun ifoda decimal maydonga
// (`SET price = 0`) - aniq MATN: coerceFields decimal'ni faqat matndan oladi.
func dmlRaw(f metadata.FieldDef, v any) any {
	switch x := v.(type) {
	case int64:
		if f.Type == metadata.TypeDecimal {
			return strconv.FormatInt(x, 10)
		}
		return json.Number(fmt.Sprint(x))
	case time.Time:
		return x.UTC().Format(time.RFC3339Nano)
	}
	return v
}

// dmlCheckScale — hisoblangan son maydon shkalasiga sig'maydigan bo'lsa xato: DML natijani jim yaxlitlamaydi
// (aks holda `price / 3` ko'rinmas tarzda tiyinni yo'qotardi). Kerak bo'lsa so'rovda ROUND(..., n).
func dmlCheckScale(known map[string]metadata.FieldDef, raw map[string]any) error {
	for name, v := range raw {
		f, ok := known[name]
		if !ok || f.Type != metadata.TypeDecimal {
			continue
		}
		s, ok := v.(string)
		if !ok {
			continue
		}
		if err := metadata.DecimalTextOK(s); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		d, err := decimal.NewFromString(s)
		if err != nil {
			continue // coerceFields aniq xato beradi
		}
		if !d.Equal(d.Round(int32(f.Scale))) {
			return fmt.Errorf("%s = %s maydon aniqligidan (%d xona) ortiq - so'rovda ROUND(..., %d) ishlating", name, s, f.Scale, f.Scale)
		}
	}
	return nil
}

// dmlOps — o'qish rejasini bajarib (yoki VALUES'dan) har yozuv uchun tekshirilgan o'zgarishlarni tayyorlaydi.
func (s *Server) dmlOps(r *http.Request, plan *query.DMLPlan, params map[string]any) (ops, creates []dmlOp, err error) {
	ctx := r.Context()
	if doc, ok := s.reg().Document(plan.Object); ok && plan.Group == "document" && doc.PostExternal != nil {
		for _, c := range plan.Columns { // administratorga ham: bitta hujjatga natija .../external/result bilan kiritiladi
			if slices.Contains(doc.PostExternal.ResultFields, c) {
				return nil, nil, fmt.Errorf("%w: Document.%s, %q", errExternalResult, doc.Name, c)
			}
		}
	}
	var rows [][]any
	if plan.Read != nil {
		res, err := query.RunPlan(ctx, s.Store, plan.Read, params, storage.QueryOptions{MaxRows: dmlMaxRows})
		if err != nil {
			if errors.Is(err, storage.ErrResultTooLarge) {
				return nil, nil, errDMLTooMany
			}
			return nil, nil, err
		}
		rows = res.Rows
	}
	switch plan.Group {
	case "catalog":
		cat, _ := s.reg().Catalog(plan.Object)
		known := fieldMap(cat.Attributes)
		if plan.Kind == "INSERT" {
			raws := make([]map[string]any, 0, len(rows)+len(plan.Values))
			for _, row := range rows {
				m := map[string]any{}
				for i, c := range plan.Columns {
					m[c] = dmlRaw(known[c], row[i])
				}
				raws = append(raws, m)
			}
			for _, vals := range plan.Values {
				m := map[string]any{}
				for i, c := range plan.Columns {
					switch v := vals[i]; {
					case v.Null:
						m[c] = nil
					case v.Param != "":
						pv, ok := params[v.Param]
						if !ok {
							return nil, nil, fmt.Errorf("&%s parametri berilmagan", v.Param)
						}
						m[c] = pv
					case known[c].Type == metadata.TypeInt64:
						m[c] = json.Number(v.Text)
					case known[c].Type == metadata.TypeBool:
						m[c] = v.Text == "true"
					default:
						m[c] = v.Text
					}
				}
				raws = append(raws, m)
			}
			if len(raws) > dmlMaxRows {
				return nil, nil, errDMLTooMany
			}
			for i, raw := range raws {
				if err := catalogCreateDefaults(cat, raw, nil); err != nil {
					return nil, nil, fmt.Errorf("%d-qator: %w", i+1, err)
				}
				if err := dmlCheckScale(known, raw); err != nil {
					return nil, nil, fmt.Errorf("%d-qator: %w", i+1, err)
				}
				fields, err := coerceFields(known, raw)
				if err != nil {
					return nil, nil, fmt.Errorf("%d-qator: %w", i+1, err)
				}
				if err := catalogRequiredWhen(cat, fields); err != nil {
					return nil, nil, fmt.Errorf("%d-qator: %w", i+1, err)
				}
				if err := s.checkHierarchyParent(r, cat, "", fields); err != nil {
					return nil, nil, fmt.Errorf("%d-qator: %w", i+1, err)
				}
				if err := s.catalogBeforeWrite(r, cat, "", true, fields); err != nil {
					return nil, nil, fmt.Errorf("%d-qator: %w", i+1, err)
				}
				id, err := uuid.NewV7()
				if err != nil {
					return nil, nil, err
				}
				creates = append(creates, dmlOp{id: id.String(), fields: fields})
			}
			return nil, creates, nil
		}
		for _, row := range rows {
			id, version := fmt.Sprint(row[0]), dmlInt64(row[1])
			var fields map[string]any
			if plan.Kind == "DELETE" {
				if cat.BeforeDelete != "" {
					old, err := s.existingRecord(ctx, postgres.CatalogTable(cat.Name), id)
					if err == nil && old["deleted"] != true { // allaqaçon belgilangan: hodisa yöq (deletion.go bilan bir xil)
						var msgs []string
						msgs, err = s.catalogBeforeDelete(r, cat, id, old)
						addUserMessages(ctx, msgs)
					}
					if err != nil {
						return nil, nil, fmt.Errorf("%s: %w", id, err)
					}
				}
				fields = map[string]any{"deleted": true}
			} else {
				raw := map[string]any{}
				for i, c := range plan.Columns {
					raw[c] = dmlRaw(known[c], row[2+i])
				}
				if err := dmlCheckScale(known, raw); err != nil {
					return nil, nil, fmt.Errorf("%s: %w", id, err)
				}
				if fields, err = coerceFields(known, raw); err != nil {
					return nil, nil, fmt.Errorf("%s: %w", id, err)
				}
				if catalogHasRequiredWhen(cat) {
					if err := catalogRequiredWhen(cat, mergeFields(s.existingFields(ctx, metadata.PermCatalogs, cat.Name, id), fields)); err != nil {
						return nil, nil, fmt.Errorf("%s: %w", id, err)
					}
				}
				if err := s.catalogBeforeWrite(r, cat, id, false, fields); err != nil {
					return nil, nil, fmt.Errorf("%s: %w", id, err)
				}
			}
			ops = append(ops, dmlOp{id: id, version: version, fields: fields})
		}
		if err := s.checkUpdatedTree(ctx, cat, ops); err != nil {
			return nil, nil, err
		}
	case "document":
		doc, _ := s.reg().Document(plan.Object)
		known := docHeaderFieldMap(doc)
		posted := 0
		for _, row := range rows {
			if b, _ := row[2].(bool); b {
				posted++
			}
		}
		if posted > 0 {
			return nil, nil, fmt.Errorf("%w: %d ta hujjat o'tkazilgan - avval o'tkazishdan chiqaring (yoki WHERE NOT posted)", document.ErrAlreadyPosted, posted)
		}
		for _, row := range rows {
			id, version := fmt.Sprint(row[0]), dmlInt64(row[1])
			if err := s.gate.blocked(id); err != nil {
				return nil, nil, err
			}
			if plan.Kind == "DELETE" {
				if doc.BeforeDelete != "" {
					old, err := s.existingRecord(ctx, postgres.DocumentTable(doc.Name), id)
					if err == nil && old["deleted"] != true {
						var msgs []string
						msgs, err = s.documentBefore(r, doc, doc.BeforeDelete, id, old)
						addUserMessages(ctx, msgs)
					}
					if err != nil {
						return nil, nil, fmt.Errorf("%s: %w", id, err)
					}
				}
				ops = append(ops, dmlOp{id: id, version: version, fields: map[string]any{"deleted": true}})
				continue
			}
			raw := map[string]any{}
			for i, c := range plan.Columns {
				raw[c] = dmlRaw(known[c], row[3+i])
			}
			if err := dmlCheckScale(known, raw); err != nil {
				return nil, nil, fmt.Errorf("%s: %w", id, err)
			}
			header, err := coerceFields(known, raw)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", id, err)
			}
			if err := s.documentBeforeWrite(r, doc, id, false, header, nil); err != nil {
				return nil, nil, fmt.Errorf("%s: %w", id, err)
			}
			v, err := document.PrepareHeaderUpdate(ctx, s.Store, doc, id, header)
			if err != nil {
				return nil, nil, err
			}
			if v != version {
				return nil, nil, fmt.Errorf("%s (%s): %w", doc.Name, id, storage.ErrStaleState)
			}
			ops = append(ops, dmlOp{id: id, version: version, fields: header})
		}
	}
	return ops, nil, nil
}

func dmlInt64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case json.Number:
		n, _ := x.Int64()
		return n
	}
	var n int64
	fmt.Sscan(fmt.Sprint(v), &n)
	return n
}
