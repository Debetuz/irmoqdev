package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Hisobot konstruktorida «Köriş» (O120): saqlanmagan hisobot.
//
//	POST /api/v1/configurator/reports/{name}/preview  {report, run, params: {nom: qiymat}}
//	  run: false -> {report: /metadata'dagi kabi taʼrif | null, columns: [maydon], error, not_applied}
//	                error - hisobot saqlanmaydi (sababi); ustunlari aniqlangan bölsa ular baribir keladi;
//	                not_applied - hisobot saqlangan sxemaga mos, lekin dasturga hali qöllanmagan narsaga tayanadi (▶ kerak);
//	  run: true  -> GET /api/v1/reports/{name}?<params> bilan bir xil javob.
//
// Faylga ham, bazaga ham yozilmaydi. Fayl matni saqlaşdagidek yiğiladi (mergeReport), natijani haqiqiy hisobotning kodi
// hisoblaydi (runReport): köriş va saqlangandan keyingi hisobot farq qilmaydi.

var errSchemaNotApplied = errors.New("hisobot saqlangan, lekin dasturga hali qöllanmagan özgarişga tayanadi: avval ▶ (qayta yuklaş) bosing")

func (s *Server) handleReportPreview(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	name := r.PathValue("name")
	if err := validateNewName(name); err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Report reportPayload     `json:"report"`
		Run    bool              `json:"run"`
		Params map[string]string `json:"params"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	_, old, err := reportTarget(sf, name)
	if err != nil {
		writeError(w, err)
		return
	}
	text, err := mergeReport(old, reportFile{Kind: "report", Name: name, reportPayload: body.Report}, reportParams(sf, old, body.Report))
	if err != nil {
		writeError(w, fmt.Errorf("YAML yig'ilmadi: %w", err))
		return
	}
	rep, notApplied, err := s.draftReport(sf, text)
	if !body.Run {
		out := map[string]any{"report": nil, "columns": []fieldJSON{}, "not_applied": notApplied}
		if err != nil {
			out["error"] = err.Error()
		}
		if rep != nil {
			var cols []metadata.FieldDef
			for _, c := range rep.EffectiveColumns() {
				if f, ok := rep.Field(c); ok {
					cols = append(cols, f)
				}
			}
			out["report"], out["columns"] = reportMetaJSON(rep), fieldsJSON(cols)
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	if err == nil && notApplied {
		err = errSchemaNotApplied
	}
	if err != nil {
		writeError(w, err)
		return
	}
	q := url.Values{}
	for k, v := range body.Params {
		q.Set(k, v)
	}
	r = r.Clone(r.Context())
	r.URL.RawQuery = q.Encode()
	s.runReport(w, r, rep)
}

// draftReport - hisobot işlayotgan sxemada tekşiriladi: natija bazadan öqiladi, baza esa şu sxemaniki. Unda xato bölib, diskdagi
// sxemada töğri bölsa - notApplied. Işlayotganiga faqat boşqa hisobotning diskda olib taşlangan eski havolasi tuşmasa, köriş töxtamaydi. Ikkalasida ham xato bölsa diskdagisi aytiladi: saqlaş ham şuni aytadi.
func (s *Server) draftReport(sf schemaFiles, text []byte) (rep *metadata.ReportDef, notApplied bool, err error) {
	rep, err = metadata.ParseReportSpec(s.reg(), text)
	if err == nil {
		return rep, false, nil
	}
	disk, lerr := sf.Load()
	if lerr != nil {
		return rep, false, err // boşqa faylda xato: uni saqlaş va ▶ aytadi
	}
	saved, serr := metadata.ParseReportSpec(disk, text)
	if serr == nil {
		if alone, aerr := metadata.ParseReportSpecAlone(s.reg(), text); aerr == nil {
			return alone, false, nil
		}
		return saved, true, nil
	}
	return saved, false, serr
}
