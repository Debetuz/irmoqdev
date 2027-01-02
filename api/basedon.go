package api

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
)

// "Asosida kiritish" (1C: Ввод на основании, `based_on:`) — 2026-09-26.
//
//	POST /api/v1/documents/{name}/based-on   {"source": "Receipt", "source_id": "<uuid>"}
//	-> {"header": {...}, "sections": {"rows": [...]}}
//
// HECH NARSA SAQLANMAYDI: javob — to'ldirilgan, hali mavjud bo'lmagan hujjat;
// foydalanuvchi uni formada ko'rib, odatdagidek saqlaydi (POST /documents/{name}).
// Sxemadagi `based_on[i].script` bajariladi (businesslogic.RunFill) — manba
// hujjat `source` global'i va uning tabel qismlari (o'z nomi bilan) bilan.

// basedOnRequest — so'rov tanasi.
type basedOnRequest struct {
	Source   string `json:"source"`
	SourceID string `json:"source_id"`
	// 1C hujjatidan (2026-12-07, onec_fill.go): ulanish, OData obyekti va hujjat GUID'i.
	OneC   string `json:"onec"`
	Object string `json:"object"`
	Key    string `json:"key"`
}

// fillScriptTimeout — skript ichidagi `query.run` uchun kontekst chegarasi
// (so'rov konsolidagi bilan bir xil).
func (s *Server) handleDocumentBasedOn(w http.ResponseWriter, r *http.Request) {
	target, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	var req basedOnRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if req.OneC != "" {
		s.handleDocumentBasedOnOneC(w, r, target, req)
		return
	}
	if req.Source == "" || req.SourceID == "" {
		writeError(w, fmt.Errorf("\"source\" (manba hujjat turi) va \"source_id\" majburiy"))
		return
	}

	req.SourceID = metadata.CanonicalUUID(req.SourceID)

	// Ruxsat: nishon hujjat sxemada AYNAN shu manbadan kiritilishi e'lon qilinganmi.
	var script string
	var srcDef *metadata.DocumentDef
	for _, b := range target.BasedOn {
		src, ok := b.Source()
		if !ok || !strings.EqualFold(src.Name, req.Source) {
			continue
		}
		script, srcDef = b.FillScript, src
	}
	if srcDef == nil {
		writeError(w, fmt.Errorf("document %q %q asosida kiritilmaydi (sxemada based_on yo'q)", target.Name, req.Source))
		return
	}

	header, sections, err := s.fetchDocument(r.Context(), srcDef, req.SourceID)
	if err != nil {
		writeError(w, err)
		return
	}
	// Manba hujjatni o'qish ruxsati va RLS doirasi (nishonga yozish ruxsati bunga yetmaydi).
	if p := principalOf(r); !p.can(metadata.PermDocuments, srcDef.Name, metadata.ActionRead) ||
		!p.scope(metadata.PermDocuments, srcDef.Name, metadata.ActionRead).matches(header.Fields) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "topilmadi", "code": "not_found"})
		return
	}
	blanks := draftBlanks(srcDef, header.Fields, sections)
	src := make(map[string]any, len(header.Fields)+1)
	for k, v := range header.Fields {
		src[k] = v
	}
	src["id"] = header.ID
	srcSections := make(map[string][]map[string]any, len(sections))
	for name, rows := range sections {
		srcSections[name] = rows
	}

	consts, err := s.scriptConstants(r)
	if err != nil {
		writeError(w, err)
		return
	}
	res, err := businesslogic.RunFill(s.reg(), script, businesslogic.FillContext{
		Target:    target,
		Source:    src,
		Sections:  srcSections,
		Query:     s.scriptQuery(r.Context()),
		Constants: consts,
		OneC:      s.scriptOneC(r.Context()),

		QueryPrivileged: s.scriptQueryPrivileged(r.Context()),
	})
	if err != nil {
		writeError(w, draftScriptError(blanks, err))
		return
	}
	out := map[string]any{
		"header":   maskMap(res.Header, s.hiddenFor(r, metadata.PermDocuments, target.Name)),
		"sections": res.Sections,
		"based_on": map[string]any{"source": srcDef.Name, "source_id": req.SourceID},
	}
	if info := s.draftInfo(principalOf(r), blanks, incompleteInfoMax); info != nil {
		out["source_blanks"] = info // asos hujjat yarimta: böş maydonlar yangi hujjatga ötmagan
	}
	s.grantImages(r, docImageNames(target), out)
	writeJSON(w, http.StatusOK, out)
}

// scriptQuery — "asosida kiritish" skriptidagi `query.run(...)` uchun (posting'dagi
// bilan bir xil qoida: faqat o'qish, natija chegarasi bilan). ctx'dagi foydalanuvçining qator çeklovi bilan (rls_script.go).
func (s *Server) scriptQuery(ctx context.Context) businesslogic.QueryRunner {
	return s.scriptQueryScoped(ctx, s.rowScopes(ctx))
}

// scriptQueryPrivileged - `query.privileged.*`: qator çeklovisiz (skript muallifi oçiq soragan).
func (s *Server) scriptQueryPrivileged(ctx context.Context) businesslogic.QueryRunner {
	return s.scriptQueryScoped(ctx, nil)
}

func (s *Server) scriptQueryScoped(ctx context.Context, scope regScope) businesslogic.QueryRunner {
	return func(src string, args map[string]interface{}) ([]businesslogic.QueryRow, error) {
		args = s.withNowParams(src, args)
		reg := s.reg() // reja ham, çeklov ham bitta sxemadan: sörov orasida qayta yuklanişi mumkin
		var bound query.ScopeFunc
		if scope != nil {
			bound = func(ref storage.SourceRef) (*query.RowScope, error) { return scope(reg, ref) }
		}
		res, err := query.RunScoped(ctx, s.Store, reg, src, args, bound, storage.QueryOptions{MaxRows: fillQueryMaxRows})
		if err != nil {
			return nil, err
		}
		rows := make([]businesslogic.QueryRow, len(res.Rows))
		for i, vals := range res.Rows {
			row := make(businesslogic.QueryRow, len(res.Columns))
			for j, c := range res.Columns {
				if j >= len(vals) {
					break
				}
				v := vals[j]
				if c.Type.Kind == storage.ValDecimal {
					if str, ok := v.(string); ok {
						d, derr := decimal.NewFromString(str)
						if derr != nil {
							return nil, fmt.Errorf("%q ustuni: decimal tahlil qilinmadi (%q)", c.Name, str)
						}
						v = d
					}
				}
				row[c.Name] = v
			}
			rows[i] = row
		}
		return rows, nil
	}
}

// nowParamRe - skript sörovidagi örnatilgan sana parametrlari (hisobotdagi kabi, lekin faqat şu ikkitasi:
// davr boşi/oxirini skript özi berişi kerak - jim standart davr notöğri natijani yaşiradi).
var nowParamRe = regexp.MustCompile(`&(Now|Today)\b`)

// withNowParams - &Now va &Today berilmagan bölsa server vaqtidan töldiriladi. Forma, işlov, bot va taşqi amal
// skriptlari uçun; ötkaziş skripti hujjat sanasi (`period`) bilan işlaydi, unda bu parametrlar yöq.
func (s *Server) withNowParams(src string, args map[string]interface{}) map[string]interface{} {
	var out map[string]interface{}
	for _, m := range nowParamRe.FindAllStringSubmatch(src, -1) {
		if _, given := args[m[1]]; given {
			continue
		}
		if out == nil {
			out = make(map[string]interface{}, len(args)+1)
			maps.Copy(out, args)
		}
		out[m[1]] = builtinDateParam(m[1], s.now())
	}
	if out == nil {
		return args
	}
	return out
}

// fillQueryMaxRows — to'ldirish skriptidagi `query.run` uchun qator chegarasi
// (posting'dagi scriptQueryMaxRows bilan bir xil sabab: bu oqimda minglab qator
// olib kelish deyarli har doim xato belgisi).
const fillQueryMaxRows = 10000
