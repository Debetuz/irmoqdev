package api

import (
	"archive/zip"
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"sync"

	"github.com/Debetuz/irmoqdev/internal/printdoc"
	"github.com/Debetuz/irmoqdev/storage"
)

// O'rnatilgan veb-interfeys (2026-09-14, foydalanuvchi tasdiqlagan:
// "dasturga o'rnatilgan oddiy veb-UI"). Uchta statik fayl dastur ichiga
// go:embed bilan kiradi — alohida o'rnatish, Node.js yoki build bosqichi yo'q.
// Interfeys faqat mavjud JSON API'ni chaqiradi (yangi biznes qoida yo'q),
// formalarni GET /api/v1/metadata'dan avtomatik quradi.

//go:embed ui/index.html ui/app.js ui/style.css ui/configurator.html ui/configurator*.js ui/configurator.css
var uiFiles embed.FS

// Konfigurator kod muharriri (2026-12-26): Monaco dastur içida - internet kerak emas, versiya qotirilgan
// (ui/monaco/README.md). Manzilda versiya bor, şuning uçun brauzer fayllarni doimiy keşlaydi.
//
//go:embed ui/monaco/monaco.zip
var monacoZip []byte

const monacoVersion = "0.52.2"

var monacoFiles = sync.OnceValues(func() (*zip.Reader, error) {
	return zip.NewReader(bytes.NewReader(monacoZip), int64(len(monacoZip)))
})

// GET /ui/monaco/{version}/{path...}
func (s *Server) handleMonacoAsset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("path")
	ctype := map[string]string{".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".ttf": "font/ttf"}[path.Ext(name)]
	zr, err := monacoFiles()
	if err != nil {
		writeError(w, fmt.Errorf("kod muharriri arxivi oçilmadi: %w", err))
		return
	}
	data, err := fs.ReadFile(zr, name)
	if err != nil || ctype == "" || r.PathValue("version") != monacoVersion {
		writeError(w, fmt.Errorf("%w: ui/monaco/%s", storage.ErrNotFound, name))
		return
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

// GET /ui/print-font/{name} - bosma varaq şrifti (regular, bold, italic): brauzer va PDF bir xil harf çizsin.
func (s *Server) handlePrintFont(w http.ResponseWriter, r *http.Request) {
	data := printdoc.Font(r.PathValue("name"))
	if data == nil {
		writeError(w, fmt.Errorf("%w: ui/print-font/%s", storage.ErrNotFound, r.PathValue("name")))
		return
	}
	w.Header().Set("Content-Type", "font/ttf")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

// uiAssetTypes — ruxsat etilgan fayllar va ularning Content-Type'i. mime
// paketiga tayanilmaydi: Windows'da u reestrdan noto'g'ri tur (masalan .js
// uchun text/plain) olishi mumkin.
var uiAssetTypes = map[string]string{
	"app.js":          "text/javascript; charset=utf-8",
	"style.css":       "text/css; charset=utf-8",
	"configurator.js": "text/javascript; charset=utf-8",
	// Yordamçi qismlar: configurator.html ularni configurator.js dan OLDIN ulaydi.
	"configurator_code.js":      "text/javascript; charset=utf-8",
	"configurator_tools.js":     "text/javascript; charset=utf-8",
	"configurator_forms.js":     "text/javascript; charset=utf-8",
	"configurator_view.js":      "text/javascript; charset=utf-8",
	"configurator_scripts.js":   "text/javascript; charset=utf-8",
	"configurator_relations.js": "text/javascript; charset=utf-8",
	"configurator_query.js":     "text/javascript; charset=utf-8",
	"configurator.css":          "text/css; charset=utf-8",
}

// GET / — interfeysning asosiy sahifasi.
func (s *Server) handleUIIndex(w http.ResponseWriter, r *http.Request) {
	serveUIFile(w, "index.html", "text/html; charset=utf-8")
}

// GET /configurator — sxema muharriri (2026-09-18, qarang configurator.go).
// SchemaDir bo'sh bo'lsa ham sahifa ochiladi — ichida foydali xato
// ko'rsatiladi (API chaqiruvlari 501 qaytaradi), alohida marshrut kerak emas.
func (s *Server) handleConfiguratorIndex(w http.ResponseWriter, r *http.Request) {
	serveUIFile(w, "configurator.html", "text/html; charset=utf-8")
}

// GET /ui/{file} — interfeys skripti va uslubi.
func (s *Server) handleUIAsset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	ctype, ok := uiAssetTypes[name]
	if !ok {
		writeError(w, fmt.Errorf("%w: ui/%s", storage.ErrNotFound, name))
		return
	}
	serveUIFile(w, name, ctype)
}

func serveUIFile(w http.ResponseWriter, name, ctype string) {
	data, err := uiFiles.ReadFile("ui/" + name)
	if err != nil {
		writeError(w, fmt.Errorf("ui/%s o'qilmadi: %w", name, err))
		return
	}
	w.Header().Set("Content-Type", ctype)
	// Dastur qayta yig'ilganda brauzer eski skriptni keshdan olmasligi uchun.
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	noFraming(w)
	_, _ = w.Write(data)
}

// noFraming - sahifani boşqa sayt öz içiga joylaştirolmaydi (O166): aks holda u kirgan foydalanuvçiga körinmaydigan oynada tugma
// bostira olardi. Konfigurator özining jonli körinişini (şu manzildagi iframe) oçaveradi.
func noFraming(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
}

// sameOriginMiddleware (2026-09-14) — interfeys qo'shilgach dastur brauzerda
// ochiq turadi: foydalanuvchi boshqa saytni ochganda o'sha sayt
// 127.0.0.1:8080'ga yashirin POST/PUT yubora olmasligi (CSRF) uchun
// o'zgartiruvchi so'rov boshqa manbadan kelsa — 403. Brauzer bo'lmagan
// mijozlar (curl, testlar) Sec-Fetch-Site/Origin yubormaydi — ularga ta'sir
// yo'q. O'qish (GET) so'rovlari o'tkaziladi: CORS sarlavhasi yo'qligi uchun
// boshqa sayt javobni o'qiy olmaydi.
func sameOriginMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if crossOrigin(r) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "boshqa manbadan (sayt/port) kelgan o'zgartiruvchi so'rov rad etildi", "code": "cross_origin"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// crossOrigin — so'rov brauzerdagi BOSHQA manbadan kelganmi. "same-site"
// ham rad etiladi: shu kompyuterdagi boshqa port (boshqa dastur) brauzer
// nazdida bir xil "site" hisoblanadi.
func crossOrigin(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return true
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Host != r.Host {
			return true
		}
	}
	return false
}
