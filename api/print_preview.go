package api

import (
	"fmt"
	"io/fs"
	"net/http"
	"path"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Konfigurator «Köriş» tugmasi (O107): saqlanmagan bosma şakl haqiqiy yozuv bilan.
//
//	POST /api/v1/configurator/print-preview/{kind}/{name}/{id}?lang=&format=view|pdf|xlsx  {form, user?}
//
// Şakl sxemaga ham, xotiradagi registrga ham yozilmaydi. Qiymatlarni haqiqiy çop etişdagi kodning özi tayyorlaydi
// (printSource, buildSheet, buildPrintHTML, writePrintXLSX). user - şu foydalanuvçi nomidan: öqiş huquqi, qator doirasi
// (row_access) va yaşirin maydonlari haqiqiy çop etişdagidek tekşiriladi.

func (s *Server) handlePrintPreview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Form map[string]any `json:"form"`
		User string         `json:"user"`
	}
	if _, err := s.schemaFiles(); err != nil {
		writeError(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	o, err := s.printOwner(r.PathValue("kind"), r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	id := r.PathValue("id")
	if r, err = s.previewAs(r, body.User); err != nil {
		badRequest(w, err.Error())
		return
	}
	if err := s.printAllowed(r, o, id); err != nil {
		writeError(w, err)
		return
	}
	pf, err := metadata.ParsePrintForm(s.reg(), o, body.Form, s.readSchemaFile)
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	src, err := s.printSource(r, o, id)
	if err != nil {
		writeError(w, err)
		return
	}
	lang := s.printLang(r)
	format := r.URL.Query().Get("format")
	switch {
	case format == "xlsx" && pf.TemplateData != nil:
		s.writePrintXLSX(w, r, src, pf, lang)
		return
	case format == "pdf" && pf.Layout != nil:
		sheet, name, err := s.buildSheet(r, src, pf, lang)
		if err != nil {
			writeError(w, err)
			return
		}
		writePDF(w, sheet, name)
		return
	case format != "" && format != "view":
		badRequest(w, fmt.Sprintf("%s: bu şaklda %q körinişi yöq", o.Label, format))
		return
	}
	out := map[string]any{"form": printFormsJSON([]metadata.PrintFormDef{*pf})[0]}
	switch {
	case pf.TemplateData != nil:
	case pf.Layout != nil:
		out["sheet"], _, err = s.buildSheet(r, src, pf, lang)
	case pf.HTML != nil:
		var page []byte
		page, err = s.buildPrintHTML(r, src, pf, lang)
		out["html"] = string(page)
	default:
		out["values"] = s.textExtras(r, src, pf, lang)
		var record map[string]any
		if record, err = s.printRecord(r, o, id); err == nil {
			out["record"], out["refs"] = record, s.printRefs(r, o, record)
		}
	}
	if err == nil && src.incomplete {
		if info := s.draftInfo(principalOf(r), src.blanks, incompleteInfoMax); info != nil {
			out["blanks"] = info
		}
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// readSchemaFile - sxema papkasidagi (yoki ulangan paketdagi) fayl hozirgi holatida: hali qöllanmagan blank ham körinadi.
func (s *Server) readSchemaFile(p string) ([]byte, error) {
	sf, err := s.schemaFiles()
	if err != nil {
		return nil, err
	}
	fsys, err := sf.FS()
	if err != nil {
		return nil, err
	}
	if d, ok := sf.(dirFiles); ok {
		if fsys, err = metadata.DirsFS(d.root); err != nil {
			return nil, err
		}
	}
	return fs.ReadFile(fsys, path.Clean(p))
}

// openSchemaFile - readSchemaFile, lekin faylning özi (yoki undan yasalgan maket) çaqiruvçiga beriladigan joy uçun: yopiq naşrda
// yetkazuvçining fayli berilmaydi.
func (s *Server) openSchemaFile(p string) ([]byte, error) {
	if sf, err := s.schemaFiles(); err != nil {
		return nil, err
	} else if l, ok := sf.(layerFiles); ok {
		return l.Read(path.Clean(p))
	}
	return s.readSchemaFile(p)
}

// printRefs - oddiy şakldagi havolalar nomi sörovdagi foydalanuvçi huquqi bilan: brauzer ularni administrator nomidan
// yuklab olmasin. Kalitlar app.js preloadRefs'dagidek; yopiq nom yuborilmaydi (qisqa ID çiqadi).
func (s *Server) printRefs(r *http.Request, o *metadata.PrintOwner, record map[string]any) map[string]map[string]string {
	ids := map[[2]string]map[string]bool{}
	collect := func(fields []metadata.FieldDef, values map[string]any) {
		for _, f := range fields {
			kind, name := refTarget(f)
			if v := values[f.Name]; kind != "" && v != nil {
				k := [2]string{kind, name}
				if ids[k] == nil {
					ids[k] = map[string]bool{}
				}
				ids[k][fmt.Sprint(v)] = true
			}
		}
	}
	header, _ := record["header"].(map[string]any)
	collect(o.Fields, header)
	sections, _ := record["sections"].(map[string][]map[string]any)
	for name, rows := range sections {
		for _, row := range rows {
			collect(o.Sections[name], row)
		}
	}
	prefix := map[string]string{"catalog": "", "document": "doc:", "chart": "chart:"}
	out := map[string]map[string]string{}
	for k, set := range ids {
		list := make([]string, 0, len(set))
		for id := range set {
			list = append(list, id)
		}
		labels := map[string]string{}
		for id, label := range s.refLabelMap(r.Context(), k[0], k[1], list...) {
			if label != "" {
				labels[id] = label
			}
		}
		out[prefix[k[0]]+k[1]] = labels
	}
	return out
}

// printRecord - oddiy bosma şaklni brauzer çizadi: yozuv odatdagi GET javobi körinişida.
func (s *Server) printRecord(r *http.Request, o *metadata.PrintOwner, id string) (map[string]any, error) {
	if o.Group == metadata.PermCatalogs {
		cat, err := s.lookupCatalog(o.Name)
		if err != nil {
			return nil, err
		}
		view, err := s.catalogView(r, cat, id)
		return map[string]any{"header": view, "sections": map[string][]map[string]any{}}, err
	}
	doc, err := s.lookupDocument(o.Name)
	if err != nil {
		return nil, err
	}
	return s.documentView(r, doc, id)
}

// previewAs - sörovni boşqa foydalanuvçi nomidan davom ettiradi (faqat öqiş). Böş nom - administratorning özi.
func (s *Server) previewAs(r *http.Request, user string) (*http.Request, error) {
	if user == "" {
		return r, nil
	}
	cfg, err := loadAuthConfig(s.authFile())
	if err != nil {
		return nil, err
	}
	u, ok := cfg.Users[user]
	if !cfg.enabled() || !ok || u.Disabled {
		return nil, fmt.Errorf("foydalanuvçi %q yöq yoki bloklangan", user)
	}
	audit := user
	if p := principalOf(r); p != nil {
		audit = p.Name // haqiqatda kim söragani
	}
	r = r.WithContext(s.withPrincipal(r.Context(), s.newPrincipal(user, u), audit))
	s.setViewer(r) // xato javobidagi maydonlar ham şu foydalanuvçiga moslanadi
	return r, nil
}

// printAllowed - çop etiş oldidagi tekşiruv, withAuth haqiqiy marşrutda qiladigani: öqiş huquqi va qator doirasi.
func (s *Server) printAllowed(r *http.Request, o *metadata.PrintOwner, id string) error {
	p := principalOf(r)
	if p == nil || p.Admin {
		return nil
	}
	if !p.can(o.Group, o.Name, metadata.ActionRead) {
		return fmt.Errorf("%w: %s - bu foydalanuvçida öqiş huquqi yöq", errForbidden, o.Label)
	}
	if !s.checkRowAccess(r.Context(), p, routeNeed{group: o.Group, object: o.Name, action: metadata.ActionRead}, id) {
		return fmt.Errorf("%w: %s, id=%s", storage.ErrNotFound, o.Label, id)
	}
	return nil
}
