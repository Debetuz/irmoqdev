package api

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Bosma şaklning ikkilik fayllari: maket rasmi (.png, .jpg) va Excel blank (.xlsx) sxema papkasiga Konfiguratordan
// yuklanadi (2027-01-01, O108, O109).
//
//	POST /api/v1/configurator/assets?path=templates/logo.png  (tana - fayl) -> {"path": "templates/logo.png"}
//
// Mavjud fayl hech qaçon almaştirilmaydi: mazmuni bir xil bölsa öşa yöl qaytadi, boşqa bölsa nomiga raqam qöşiladi.

const maxAssetSize = 5 << 20

var assetNameRe = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

func (s *Server) handleConfiguratorAsset(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAssetSize))
	if err != nil {
		badRequest(w, fmt.Sprintf("fayl öqilmadi yoki %d MB dan katta", maxAssetSize>>20))
		return
	}
	rel, err := s.saveAsset(sf, r.URL.Query().Get("path"), data)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": rel})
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
	case ".xlsx":
		if _, err := xlsx.Placeholders(data); err != nil {
			return "", fmt.Errorf("%s: Excel fayli öqilmadi: %w", file, err)
		}
	default:
		return "", fmt.Errorf("%q: faqat .xlsx, .png va .jpg fayl yuklanadi", raw)
	}
	base := strings.Trim(assetNameRe.ReplaceAllString(strings.TrimSuffix(file, path.Ext(file)), "_"), "_")
	if base == "" {
		base = "fayl"
	}
	var parts []string
	for _, p := range strings.Split(strings.Trim(dir, "/"), "/") {
		if p = strings.Trim(assetNameRe.ReplaceAllString(p, "_"), "_"); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		parts = []string{"templates"}
	}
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
