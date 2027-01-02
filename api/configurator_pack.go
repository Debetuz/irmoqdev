package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Debetuz/irmoqdev/internal/pack"
)

// POST /api/v1/configurator/pack {"out": "Savdo.exe", "lock": false} - Konfiguratordan tayyor dastur yig'ish
// (B48d, 1C "Создать файл поставки"): papkadagi sxema universal irmoq.exe nusxasiga qadoqlanadi (Go kerak
// emas). Faqat universal `irmoq run` rejimida (Server.PackBase berilgan); alohida irmoqapi.exe dan tayyor
// mahsulot chiqmaydi - 501. Natija `PackDir` papkasiga (standart: irmoq.exe yonidagi dist) yoziladi; faqat admin.

var packNameRe = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._-]{0,80}\.exe$`)

func (s *Server) handleConfiguratorPack(w http.ResponseWriter, r *http.Request) {
	if s.SchemaDir == "" || s.PackBase == "" {
		writeError(w, fmt.Errorf("%w: dastur yig'ish faqat universal irmoq.exe (`irmoq run -schema <papka>`) rejimida ishlaydi", errConfiguratorDisabled))
		return
	}
	var body struct {
		Out  string `json:"out"`
		Lock bool   `json:"lock"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeError(w, fmt.Errorf("so'rov tanasi: %w", err))
		return
	}
	body.Out = strings.TrimSpace(body.Out)
	if !strings.HasSuffix(strings.ToLower(body.Out), ".exe") {
		body.Out += ".exe"
	}
	if !packNameRe.MatchString(body.Out) {
		writeError(w, cfgFail(fmt.Errorf("fayl nomi %q noto'g'ri: harf, raqam, bo'sh joy, '.', '_' yoki '-' va .exe (papka yo'lisiz)", body.Out), "pack_name", "name", body.Out))
		return
	}
	dir := s.PackDir
	if dir == "" {
		dir = filepath.Join(filepath.Dir(s.PackBase), "dist")
	}
	res, err := pack.Pack(s.PackBase, []string{s.SchemaDir}, filepath.Join(dir, body.Out), pack.Options{Locked: body.Lock})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": res.Out, "files": res.Files, "size": res.ZipSize, "schema": res.Schema, "locked": body.Lock})
}
