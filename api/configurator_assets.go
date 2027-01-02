package api

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strings"
	"sync"

	"github.com/Debetuz/irmoqdev/internal/printdoc"
	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Bosma şaklning ikkilik fayllari: maket rasmi (.png, .jpg) va Excel blank (.xlsx) sxema papkasiga Konfiguratordan
// yuklanadi (2027-01-01, O108, O109).
//
//	POST /api/v1/configurator/assets?path=templates/logo.png  (tana - fayl) -> {"path": "templates/logo.png"}
//
//	GET /api/v1/configurator/assets?path=templates/x.xlsx -> fayl (blankni yuklab olib tahrirlaş uçun)
//	POST /api/v1/configurator/print-layout/{kind}/{name}  {"template": "templates/x.xlsx"} -> {"layout", "notes"}: blankdan maket
//
// Mavjud fayl hech qaçon almaştirilmaydi: mazmuni bir xil bölsa öşa yöl qaytadi, boşqa bölsa nomiga raqam qöşiladi.

const maxAssetSize = 5 << 20

var (
	assetMu     sync.Mutex
	assetNameRe = regexp.MustCompile(`[^A-Za-z0-9_-]+`)
	// deviceNameRe - Windows qurilma nomlari: bunday nomli fayl diskka yozilmaydi.
	deviceNameRe = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])$`)
)

func (s *Server) handleConfiguratorAsset(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAssetSize))
	if tooLarge(w, err, maxAssetSize) {
		return
	}
	if err != nil {
		writeError(w, fmt.Errorf("fayl öqilmadi: %w", err))
		return
	}
	rel, err := s.saveAsset(sf, r.URL.Query().Get("path"), data)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": rel})
}

func (s *Server) handleConfiguratorAssetFile(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	types := map[string]string{".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg"}
	ct := types[strings.ToLower(path.Ext(p))]
	if ct == "" || !fs.ValidPath(p) {
		badRequest(w, fmt.Sprintf("%q: faqat .xlsx, .png va .jpg fayl", p))
		return
	}
	data, err := s.openSchemaFile(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			err = fmt.Errorf("%w: %s", storage.ErrNotFound, p)
		}
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(p)}))
	_, _ = w.Write(data)
}

// handlePrintLayoutDraft - Excel blankdan maket (O109). Heç narsa yozilmaydi: maketni muharrir saqlaydi.
func (s *Server) handlePrintLayoutDraft(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Template string `json:"template"`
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
	if !fs.ValidPath(body.Template) || !strings.EqualFold(path.Ext(body.Template), ".xlsx") {
		badRequest(w, fmt.Sprintf("template %q - sxema ichidagi .xlsx yöl bölişi kerak", body.Template))
		return
	}
	data, err := s.openSchemaFile(body.Template)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			err = fmt.Errorf("%w: %s", storage.ErrNotFound, body.Template)
		}
		writeError(w, err)
		return
	}
	d, err := printdoc.FromBlank(data, o, func(ph string) string { return metadata.TemplatePlaceholderError(s.reg(), o, ph) })
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// saveAsset - faylni tekşirib sxemaga yozadi va yakuniy yölini qaytaradi.
func (s *Server) saveAsset(sf schemaFiles, raw string, data []byte) (string, error) {
	dir, file := path.Split(path.Clean("/" + strings.ReplaceAll(raw, "\\", "/")))
	ext := strings.ToLower(path.Ext(file))
	switch ext {
	case ".png", ".jpg", ".jpeg":
		if err := metadata.CheckPrintImage(data); err != nil {
			return "", fmt.Errorf("%s: %w", file, err)
		}
		if _, _, err := image.Decode(bytes.NewReader(data)); err != nil { // çala yuklangan fayl çop etişda jim böş qolardi
			return "", fmt.Errorf("%s: rasm buzilgan: %w", file, err)
		}
	case ".xlsx":
		if _, err := xlsx.Placeholders(data); err != nil {
			return "", fmt.Errorf("%s: Excel fayli öqilmadi: %w", file, err)
		}
	default:
		return "", cfgFail(fmt.Errorf("%q: faqat .xlsx, .png va .jpg fayl yuklanadi", raw), "asset_type", "file", raw)
	}
	clean := func(name string) string {
		name = strings.Trim(assetNameRe.ReplaceAllString(name, "_"), "_")
		if deviceNameRe.MatchString(name) {
			name += "_"
		}
		return name
	}
	base := clean(strings.TrimSuffix(file, path.Ext(file)))
	if base == "" {
		base = "fayl"
	}
	var parts []string
	for _, p := range strings.Split(strings.Trim(dir, "/"), "/") {
		if p = clean(p); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		parts = []string{"templates"}
	}
	assetMu.Lock() // bir vaqtda kelgan ikki fayl bitta nomni olmasin
	defer assetMu.Unlock()
	for n := 1; n < 1000; n++ {
		name := base
		if n > 1 {
			name = fmt.Sprintf("%s_%d", base, n)
		}
		rel := path.Join(append(parts, name+ext)...)
		old, err := sf.Read(rel)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if err := sf.Write(rel, data); err != nil {
				return "", fmt.Errorf("fayl yozilmadi: %w", err)
			}
			return rel, nil
		case err == nil && bytes.Equal(old, data):
			return rel, nil
		case err != nil && !errors.Is(err, errLockedBaseFile):
			return "", err
		}
	}
	return "", fmt.Errorf("%s: böş nom topilmadi", file)
}
