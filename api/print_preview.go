package api

import (
	"fmt"
	"io/fs"
	"net/http"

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
		out["record"], err = s.printRecord(r, o, id)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// readSchemaFile - sxema papkasidagi fayl hozirgi holatida: hali qöllanmagan blank ham körinadi.
func (s *Server) readSchemaFile(p string) ([]byte, error) {
	sf, err := s.schemaFiles()
	if err != nil {
		return nil, err
	}
	fsys, err := sf.FS()
	if err != nil {
		return nil, err
	}
	return fs.ReadFile(fsys, p)
}

// printRecord - oddiy bosma şaklni brauzer çizadi: yozuv odatdagi GET javobi körinişida.
func (s *Server) printRecord(r *http.Request, o *metadata.PrintOwner, id string) (map[string]any, error) {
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
	return r.WithContext(s.withPrincipal(r.Context(), s.newPrincipal(user, u), audit)), nil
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
