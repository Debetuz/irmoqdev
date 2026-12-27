package api

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/version"
)

// aboutJSON - "Dastur haqida" oynasi ma'lumotlari (B44, 2026-12-01; 1C "О программе"):
// konfiguratsiya (kind: app), platforma, saqlash rejimi va joriy foydalanuvchi.
// SQLite fayl yo'li faqat admin uchun (ochiq rejimda foydalanuvchi admin hisoblanadi).
func (s *Server) aboutJSON(r *http.Request, p *principal) map[string]any {
	reg := s.reg()
	about := map[string]any{
		"platform":         "IRMOQ",
		"platform_version": version.Version,
		"schema_version":   reg.Version,
		"backend":          s.Backend,
		"user":             "",
		"auth_enabled":     p != nil,
	}
	if p != nil {
		about["user"] = p.Name
	}
	if s.Backend == "sqlite" && s.DBPath != "" && (p == nil || p.Admin) {
		about["db_path"] = s.DBPath
	}
	if a := reg.App; a != nil {
		about["app"] = map[string]any{
			"title":     synJSON(a.Synonyms),
			"vendor":    a.Vendor,
			"version":   a.Version,
			"copyright": a.Copyright,
			"website":   a.Website,
			"support":   a.Support,
			"edition":   synJSON(a.Edition),
			"logo":      a.Logo != "",
			"icon":      a.Icon != "",
		}
	}
	return about
}

// GET /api/v1/app/{kind} (kind: logo | icon | info) - app.yaml'da e'lon qilingan rasm (B44). Faqat shu fayl
// beriladi (ixtiyoriy yo'l emas); SVG ichidagi skript bajarilmasligi uchun qat'iy CSP. Ochiq marshrut:
// kirish oynasidan oldin ham ko'rinadi.
func (s *Server) handleAppImage(w http.ResponseWriter, r *http.Request) {
	a := s.reg().App
	// info - kiriş oynasi uçun dastur nomi (ochiq, faqat nom).
	if r.PathValue("kind") == "info" {
		out := map[string]any{}
		if a != nil {
			out["title"] = synJSON(a.Synonyms)
		}
		if ss, ok := s.Store.(storage.SettingsStore); ok {
			if v, found, err := ss.Setting(r.Context(), "shared:ui:branding"); err == nil && found {
				var b struct {
					AppName string `json:"app_name"`
				}
				if json.Unmarshal([]byte(v), &b) == nil && b.AppName != "" {
					out["app_name"] = b.AppName
				}
			}
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	if a == nil || s.PackFS == nil {
		http.NotFound(w, r)
		return
	}
	p := ""
	switch r.PathValue("kind") {
	case "logo":
		p = a.Logo
	case "icon":
		p = a.Icon
	}
	if p == "" {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(s.PackFS, p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ct := "image/png"
	if strings.HasSuffix(strings.ToLower(p), ".svg") {
		ct = "image/svg+xml"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(data)
}
