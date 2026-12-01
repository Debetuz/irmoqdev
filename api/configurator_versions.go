package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Konfiguratsiya versiyalari tarixi (B54, 2026-12-01; OneBase "История версий конфигурации"). Sxema papkadagi
// fayllar; har versiya - shu papkadagi `.irmoq-history/<id>.zip` (yashirin papka: git'ga va `irmoq pack` ga
// kirmaydi) va `.irmoq-history/index.json`. Surat "▶" (qayta yuklash) muvaffaqiyatli bo'lganda avtomatik va
// "Сохранить версию" bilan qo'lda olinadi.
//
//	GET  /api/v1/configurator/versions                 - ro'yxat (eng yangisi birinchi)
//	POST /api/v1/configurator/versions {note}          - joriy holatning surati
//	GET  /api/v1/configurator/versions/{id}/diff       - shu versiya -> joriy holat (?to=<id> - boshqa versiya)
//	POST /api/v1/configurator/versions/{id}/rollback   - qaytarish: avval joriy holat surati, keyin fayllar
//	                                                     tiklanadi va sxema tekshiriladi (xato bo'lsa qaytariladi)

const historyDir = ".irmoq-history"

type configVersion struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	User      string    `json:"user,omitempty"`
	Note      string    `json:"note,omitempty"`
	Files     int       `json:"files"`
	Size      int64     `json:"size"`
}

// versionedFile - tarixga kiradigan fayl: yashirin papkalar, baza, foydalanuvchilar va OIDC fayllarisiz.
func versionedFile(p string) bool {
	for _, part := range strings.Split(p, "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	low := strings.ToLower(path.Base(p))
	for _, ext := range []string{".db", ".db-wal", ".db-shm", ".exe", ".log", ".tmp"} {
		if strings.HasSuffix(low, ext) {
			return false
		}
	}
	return low != "auth.json" && low != "oidc.json"
}

// historyFiles - papkadagi tarixga kiradigan fayllar (nisbiy yo'l -> mazmun).
func historyFiles(dir string) (map[string][]byte, error) {
	out := map[string][]byte{}
	err := fs.WalkDir(os.DirFS(dir), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		if !versionedFile(p) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
		if err != nil {
			return err
		}
		out[p] = data
		return nil
	})
	return out, err
}

func (s *Server) historyIndex() ([]configVersion, error) {
	data, err := os.ReadFile(filepath.Join(s.SchemaDir, historyDir, "index.json"))
	if os.IsNotExist(err) {
		return []configVersion{}, nil
	}
	if err != nil {
		return nil, err
	}
	var out []configVersion
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("%s/index.json buzilgan: %w", historyDir, err)
	}
	return out, nil
}

// snapshotSchema - joriy sxema papkasining surati; oxirgi versiya bilan bir xil bo'lsa yangisi yozilmaydi.
func (s *Server) snapshotSchema(user, note string) (*configVersion, error) {
	files, err := historyFiles(s.SchemaDir)
	if err != nil {
		return nil, err
	}
	idx, err := s.historyIndex()
	if err != nil {
		return nil, err
	}
	if len(idx) > 0 {
		if prev, err := s.versionFiles(idx[0].ID); err == nil && sameFiles(prev, files) {
			return &idx[0], nil
		}
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for p := range files {
		names = append(names, p)
	}
	sort.Strings(names)
	for _, p := range names {
		w, err := zw.Create(p)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(files[p]); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	now := time.Now()
	v := configVersion{ID: strings.ReplaceAll(now.Format("20060102-150405.000"), ".", "-"), CreatedAt: now.UTC(), User: user, Note: note, Files: len(files), Size: int64(buf.Len())}
	dir := filepath.Join(s.SchemaDir, historyDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, v.ID+".zip"), buf.Bytes(), 0o644); err != nil {
		return nil, err
	}
	idx = append([]configVersion{v}, idx...)
	data, _ := json.MarshalIndent(idx, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "index.json"), data, 0o644); err != nil {
		return nil, err
	}
	return &v, nil
}

func sameFiles(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || !bytes.Equal(v, w) {
			return false
		}
	}
	return true
}

var versionIDRe = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[0-9]{3}$`)

func (s *Server) versionFiles(id string) (map[string][]byte, error) {
	if !versionIDRe.MatchString(id) {
		return nil, fmt.Errorf("%w: versiya %q", storage.ErrNotFound, id)
	}
	data, err := os.ReadFile(filepath.Join(s.SchemaDir, historyDir, id+".zip"))
	if os.IsNotExist(err) {
		return nil, fmt.Errorf("%w: versiya %s", storage.ErrNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(rc, 16<<20))
		rc.Close()
		if err != nil {
			return nil, err
		}
		out[f.Name] = b
	}
	return out, nil
}

func (s *Server) handleVersionsList(w http.ResponseWriter, r *http.Request) {
	if s.SchemaDir == "" {
		if l, err := s.layerMode(); err == nil {
			s.layerVersionsList(w, r, l)
			return
		}
		writeError(w, errConfiguratorDisabled)
		return
	}
	idx, err := s.historyIndex()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, idx)
}

func (s *Server) handleVersionsCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Note string `json:"note"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	if s.SchemaDir == "" {
		if l, err := s.layerMode(); err == nil {
			s.layerVersionsCreate(w, r, l, strings.TrimSpace(body.Note))
			return
		}
		writeError(w, errConfiguratorDisabled)
		return
	}
	v, err := s.snapshotSchema(principalName(r), strings.TrimSpace(body.Note))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func principalName(r *http.Request) string {
	if p := principalOf(r); p != nil {
		return p.Name
	}
	return ""
}

type fileDiff struct {
	Path   string `json:"path"`
	Status string `json:"status"` // added | removed | changed
	Diff   string `json:"diff,omitempty"`
}

func (s *Server) handleVersionsDiff(w http.ResponseWriter, r *http.Request) {
	if s.SchemaDir == "" {
		if l, err := s.layerMode(); err == nil {
			s.layerVersionsDiff(w, r, l)
			return
		}
		writeError(w, errConfiguratorDisabled)
		return
	}
	from, err := s.versionFiles(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	var to map[string][]byte
	if t := r.URL.Query().Get("to"); t != "" && t != "current" {
		to, err = s.versionFiles(t)
	} else {
		to, err = historyFiles(s.SchemaDir)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, diffFileSets(from, to))
}

func diffFileSets(from, to map[string][]byte) []fileDiff {
	var out []fileDiff
	names := map[string]bool{}
	for p := range from {
		names[p] = true
	}
	for p := range to {
		names[p] = true
	}
	keys := make([]string, 0, len(names))
	for p := range names {
		keys = append(keys, p)
	}
	sort.Strings(keys)
	for _, p := range keys {
		a, inA := from[p]
		b, inB := to[p]
		switch {
		case !inA:
			out = append(out, fileDiff{Path: p, Status: "added", Diff: lineDiff(nil, b)})
		case !inB:
			out = append(out, fileDiff{Path: p, Status: "removed", Diff: lineDiff(a, nil)})
		case !bytes.Equal(a, b):
			out = append(out, fileDiff{Path: p, Status: "changed", Diff: lineDiff(a, b)})
		}
	}
	if out == nil {
		out = []fileDiff{}
	}
	return out
}

// lineDiff - qatorlar farqi ("  " o'zgarmagan, "- " olib tashlangan, "+ " qo'shilgan); faqat o'zgarishlar va
// atrofidagi 2 qator. Ikkilik yoki juda katta fayl uchun qisqa izoh.
func lineDiff(a, b []byte) string {
	if bytes.IndexByte(a, 0) >= 0 || bytes.IndexByte(b, 0) >= 0 {
		return "(ikkilik fayl)"
	}
	split := func(x []byte) []string {
		if len(x) == 0 {
			return nil
		}
		return strings.Split(strings.ReplaceAll(strings.TrimRight(string(x), "\n"), "\r\n", "\n"), "\n")
	}
	A, B := split(a), split(b)
	if len(A)*len(B) > 4_000_000 {
		return fmt.Sprintf("(katta fayl: %d -> %d qator)", len(A), len(B))
	}
	// LCS jadvali
	n, m := len(A), len(B)
	lcs := make([][]int32, n+1)
	for i := range lcs {
		lcs[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if A[i] == B[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}
	type op struct {
		k byte
		s string
	}
	var ops []op
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && A[i] == B[j]:
			ops = append(ops, op{' ', A[i]})
			i++
			j++
		case j < m && (i == n || lcs[i][j+1] >= lcs[i+1][j]):
			ops = append(ops, op{'+', B[j]})
			j++
		default:
			ops = append(ops, op{'-', A[i]})
			i++
		}
	}
	keep := make([]bool, len(ops))
	for k, o := range ops {
		if o.k != ' ' {
			for d := -2; d <= 2; d++ {
				if k+d >= 0 && k+d < len(ops) {
					keep[k+d] = true
				}
			}
		}
	}
	var sb strings.Builder
	gap := false
	for k, o := range ops {
		if !keep[k] {
			gap = true
			continue
		}
		if gap && sb.Len() > 0 {
			sb.WriteString("...\n")
		}
		gap = false
		sb.WriteByte(o.k)
		sb.WriteByte(' ')
		sb.WriteString(o.s)
		sb.WriteByte('\n')
	}
	return sb.String()
}

func (s *Server) handleVersionsRollback(w http.ResponseWriter, r *http.Request) {
	if s.SchemaDir == "" {
		if l, err := s.layerMode(); err == nil {
			s.layerVersionsRollback(w, r, l)
			return
		}
		writeError(w, errConfiguratorDisabled)
		return
	}
	id := r.PathValue("id")
	target, err := s.versionFiles(id)
	if err != nil {
		writeError(w, err)
		return
	}
	before, err := s.snapshotSchema(principalName(r), "qaytarishdan oldin ("+id+")")
	if err != nil {
		writeError(w, fmt.Errorf("joriy holat surati olinmadi, hech narsa o'zgarmadi: %w", err))
		return
	}
	cur, err := historyFiles(s.SchemaDir)
	if err != nil {
		writeError(w, err)
		return
	}
	apply := func(files map[string][]byte, remove map[string][]byte) error {
		for p := range remove {
			if _, keep := files[p]; !keep {
				if err := os.Remove(filepath.Join(s.SchemaDir, filepath.FromSlash(p))); err != nil && !os.IsNotExist(err) {
					return err
				}
			}
		}
		for p, data := range files {
			dst := filepath.Join(s.SchemaDir, filepath.FromSlash(p))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(dst, data, 0o644); err != nil {
				return err
			}
		}
		return nil
	}
	if err := apply(target, cur); err != nil {
		_ = apply(cur, target)
		writeError(w, fmt.Errorf("fayllar tiklanmadi, joriy holat qaytarildi: %w", err))
		return
	}
	if _, err := metadata.LoadDir(s.SchemaDir); err != nil {
		_ = apply(cur, target)
		writeError(w, fmt.Errorf("%s versiyasi joriy platformada yuklanmadi, joriy holat qaytarildi:\n%w", id, err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"restored": id, "before": before.ID,
		"note": "fayllar tiklandi; kuchga kirishi uchun ▶ (qayta yuklash) bosing"})
}
