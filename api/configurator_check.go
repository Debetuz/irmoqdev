package api

import (
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/schemacheck"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Konfigurator: saqlamasdan tekşiriş va testlar (2026-12-26).
//
//	POST /api/v1/configurator/check  {files: [{path, content}], script, where} -> {problems: [...]}
//	  files  - muharrirda oçiq, hali saqlanmagan matnlar: sxema ular bilan yuklanadi, skriptlar kompilyatsiya qilinadi;
//	  script - faylsiz bitta skript (xossalar oynasi), files bilan birga berilmaydi; where - uning sxemadagi joyi
//	           (schemacheck.Where: {kind, name, parent, key, source}), berilmasa hamma global nomlar qabul qilinadi;
//	  ikkalasi ham böş - butun konfiguratsiya (barça skriptlar bilan).
//	GET  /api/v1/configurator/tests             -> {tests: [nom]}
//	POST /api/v1/configurator/tests/{name}/run  -> bitta test natijasi (conftest.Result)

type checkRequest struct {
	Files  []checkFile       `json:"files"`
	Script string            `json:"script"`
	Where  schemacheck.Where `json:"where"`
}

type checkFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

func (s *Server) handleConfiguratorCheck(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	var req checkRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if req.Script != "" {
		fsys, err := s.checkFS(sf, nil)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"problems": schemacheck.CheckText(fsys, req.Script, req.Where)})
		return
	}
	drafts := map[string]string{}
	var only []string
	for _, f := range req.Files {
		rel, err := resolveSchemaFile(f.Path)
		if err != nil {
			writeError(w, err)
			return
		}
		drafts[rel] = f.Content
		only = append(only, rel)
	}
	writeJSON(w, http.StatusOK, map[string]any{"problems": s.checkFiles(sf, drafts, only...)})
}

// checkFS - amaldagi sxema (paketlari bilan) ustiga saqlanmagan matnlar.
func (s *Server) checkFS(sf schemaFiles, drafts map[string]string) (fs.FS, error) {
	var fsys fs.FS
	var err error
	if d, ok := sf.(dirFiles); ok {
		fsys, err = schemacheck.DirFS(d.root)
	} else {
		fsys, err = sf.FS()
	}
	if err != nil || len(drafts) == 0 {
		return fsys, err
	}
	m := fstest.MapFS{}
	for p, c := range drafts {
		m[p] = &fstest.MapFile{Data: []byte(c), Mode: 0o644}
	}
	return metadata.NewOverlayFS(fsys, m), nil
}

func (s *Server) checkFiles(sf schemaFiles, drafts map[string]string, only ...string) []schemacheck.Problem {
	fsys, err := s.checkFS(sf, drafts)
	if err != nil {
		return []schemacheck.Problem{{Severity: "error", Message: err.Error()}}
	}
	return schemacheck.Check(fsys, only...)
}

var errNoConfigTests = fmt.Errorf("%w: testlar faqat `irmoq run -schema <papka>` rejimida işga tuşiriladi", errConfiguratorDisabled)

func (s *Server) handleConfiguratorTests(w http.ResponseWriter, r *http.Request) {
	names, err := s.configTests()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tests": names})
}

func (s *Server) configTests() ([]string, error) {
	if s.SchemaDir == "" || s.RunConfigTest == nil {
		return nil, errNoConfigTests
	}
	names := []string{}
	// Nomlar `irmoq test` dagi bilan bir xil: ost papkadagi test - "sales/discount" (conftest.TestName).
	_ = fs.WalkDir(os.DirFS(s.SchemaDir), "tests", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil //nolint:nilerr // tests/ yöq - röyxat böş
		case d.IsDir() && strings.HasPrefix(d.Name(), "."):
			return fs.SkipDir
		case !d.IsDir() && strings.EqualFold(path.Ext(p), ".tengo"):
			names = append(names, strings.TrimSuffix(strings.TrimPrefix(p, "tests/"), path.Ext(p)))
		}
		return nil
	})
	return names, nil
}

func (s *Server) handleConfiguratorTestRun(w http.ResponseWriter, r *http.Request) {
	names, err := s.configTests()
	if err != nil {
		writeError(w, err)
		return
	}
	name := r.PathValue("name")
	found := false
	for _, n := range names {
		found = found || n == name
	}
	if !found {
		writeError(w, fmt.Errorf("%w: tests/%s.tengo", storage.ErrNotFound, name))
		return
	}
	s.testMu.Lock()
	defer s.testMu.Unlock()
	res, err := s.RunConfigTest(r.Context(), s.SchemaDir, name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
