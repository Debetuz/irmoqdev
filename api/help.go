package api

import (
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Foydalanuvchi qo'llanmasi (B80, 2026-12-07; metadata/help.go). Har kirgan foydalanuvchi o'qiydi, lekin obyekt
// yordami faqat shu obyektni ko'ra oladiganlarga (rol ruxsati bilan bir xil).
//
//	GET /api/v1/help                      -> {index: [tillar], objects: [{group, name, langs}], warnings (admin)}
//	GET /api/v1/help/index?lang=ru        -> {key, lang, langs, text}
//	GET /api/v1/help/{group}/{name}?lang= -> {key, lang, langs, text}

var errHelpNotFound = errors.New("yordam matni topilmadi")

// helpAllowed - foydalanuvchi obyekt yordamini ko'ra oladimi (obyektning o'zini ko'rish ruxsati).
func helpAllowed(p *principal, group, name string) bool {
	switch group {
	case "journals":
		return true // jurnal sahifasi o'zi ruxsat etilgan hujjat turlarini qoldiradi
	case metadata.PermReports, metadata.PermDashboards, metadata.PermProcessors:
		return p.can(group, name, metadata.ActionRun)
	}
	return p.can(group, name, metadata.ActionRead)
}

// helpGroupKind - yordam guruhi -> featureState kaliti.
var helpGroupKind = map[string]string{
	metadata.PermCatalogs: "Catalog", metadata.PermDocuments: "Document", metadata.PermRegisters: "Register",
	metadata.PermInfoRegisters: "InformationRegister", metadata.PermReports: "Report", metadata.PermDashboards: "Dashboard",
	metadata.PermProcessors: "Processor", metadata.PermTasks: "Task",
	metadata.PermAccountingRegisters: "AccountingRegister", "journals": "Journal",
}

// helpKeys - foydalanuvchi ko'ra oladigan yordam kalitlari (index bundan tashqari), tartiblangan.
func (s *Server) helpKeys(p *principal) []string {
	out := []string{}
	for key := range s.reg().Help {
		if key == metadata.HelpIndexKey {
			continue
		}
		group, name, _ := strings.Cut(key, "/")
		if helpAllowed(p, group, name) {
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}

func (s *Server) handleHelpList(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	help := s.reg().Help
	objects := make([]map[string]any, 0)
	off := s.featureState(r.Context()).objects // öçiq opsiya yaşirgan obyektlar röyxatda körinmaydi
	for _, key := range s.helpKeys(p) {
		group, name, _ := strings.Cut(key, "/")
		if off[helpGroupKind[group]+"."+name] {
			continue
		}
		objects = append(objects, map[string]any{"key": key, "group": group, "name": name, "langs": help[key].Langs()})
	}
	out := map[string]any{"index": []string{}, "objects": objects}
	if idx, ok := help[metadata.HelpIndexKey]; ok {
		out["index"] = idx.Langs()
	}
	if p == nil || p.Admin {
		warns := s.reg().HelpWarnings
		if warns == nil {
			warns = []string{}
		}
		out["warnings"] = warns
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleHelpIndex(w http.ResponseWriter, r *http.Request) {
	s.writeHelp(w, r, metadata.HelpIndexKey)
}

func (s *Server) handleHelpObject(w http.ResponseWriter, r *http.Request) {
	group, name := r.PathValue("group"), r.PathValue("name")
	canon, ok := s.reg().HelpObjectName(group, name)
	if !ok || !helpAllowed(principalOf(r), group, canon) {
		writeError(w, errHelpNotFound)
		return
	}
	s.writeHelp(w, r, group+"/"+canon)
}

func (s *Server) writeHelp(w http.ResponseWriter, r *http.Request, key string) {
	h, ok := s.reg().Help[key]
	if !ok {
		writeError(w, errHelpNotFound)
		return
	}
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = s.DefaultLang
	}
	got, text := h.For(lang)
	writeJSON(w, http.StatusOK, map[string]any{"key": key, "lang": got, "langs": h.Langs(), "text": text})
}
