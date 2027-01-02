package api

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

func TestSQLite_ConfigLayerAtomic(t *testing.T) {
	runLayerAtomic(t, testServerSQLiteReg, `CREATE TRIGGER boom BEFORE INSERT ON irmoq_config_layer WHEN NEW.path LIKE '%uz-Latn%' BEGIN SELECT RAISE(ABORT, 'sinov'); END`)
}

func TestIntegration_ConfigLayerAtomic(t *testing.T) {
	runLayerAtomic(t, testServerPostgresReg, `CREATE FUNCTION boom() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.path LIKE '%uz-Latn%' THEN RAISE EXCEPTION 'sinov'; END IF; RETURN NEW; END $$;
CREATE TRIGGER boom BEFORE INSERT ON irmoq_config_layer FOR EACH ROW EXECUTE FUNCTION boom()`)
}

// Bazadagi qatlamda bir neça fayl birga yoziladi: bittasi yozilmasa, birortasi ham qolmaydi (O117).
func runLayerAtomic(t *testing.T, server func(*testing.T, *metadata.SchemaRegistry, func() time.Time, func(*Server)) *httptest.Server, trigger string) {
	base := copySchemaToTemp(t)
	var store storage.Engine
	ts := server(t, mustLoad(t, base), nil, func(s *Server) { s.LayerBase = os.DirFS(base); store = s.Store })
	help := ts.URL + "/api/v1/configurator/help?key=catalogs/Units"
	if resp, b := doJSON(t, http.MethodPut, help, map[string]any{"texts": map[string]string{"ru": "eski"}}); resp.StatusCode != http.StatusOK {
		t.Fatalf("yordam: %d %v", resp.StatusCode, b)
	}
	if _, err := store.(interface{ DB() *sql.DB }).DB().Exec(trigger); err != nil {
		t.Fatal(err)
	}
	for range 6 { // tillar tasodifiy tartibda yozilardi
		if resp, b := doJSON(t, http.MethodPut, help, map[string]any{"texts": map[string]string{"ru": "", "en": "new", "uz-Cyrl": "янги", "uz-Latn": "yangi"}}); resp.StatusCode < 400 {
			t.Fatalf("xato kutilgan: %d %v", resp.StatusCode, b)
		}
		rows := layerRows(t, store)
		if len(rows) != 1 || string(rows["help/catalogs/Units.ru.md"].Content) != "eski\n" {
			t.Fatalf("yarmi yozildi: %v", rows)
		}
	}
}

// Bekor qiliş qatorni aynan tiklaydi: asosning qaysi versiyasidan olingani (base_hash) yöqolsa, yangilanişdagi ziddiyat körinmaydi.
func TestLayer_UndoKeepsBaseHash(t *testing.T) {
	base := copySchemaToTemp(t)
	units, err := os.ReadFile(base + "/catalogs/units.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m := &memLayer{files: map[string]storage.ConfigLayerFile{"catalogs/units.yaml": {Path: "catalogs/units.yaml", Content: append([]byte("# meniki\n"), units...), BaseHash: "eski"}}}
	undo, err := writeSchemaFilesUndo(layerFiles{base: os.DirFS(base), store: m, mu: new(sync.Mutex)}, "xato", map[string][]byte{"catalogs/units.yaml": units, "help/index.ru.md": []byte("x\n")}, nil)
	if err != nil || len(m.files) != 1 {
		t.Fatalf("yoziş: %v %v", m.files, err)
	}
	if err := undo(nil); err != nil {
		t.Fatal(err)
	}
	if f := m.files["catalogs/units.yaml"]; len(m.files) != 1 || f.BaseHash != "eski" || !strings.HasPrefix(string(f.Content), "# meniki") {
		t.Errorf("tiklanmadi: %+v", m.files)
	}
}

// Avvalgi holatga qaytariş ham ötmasa, bu xatoda aytiladi.
func TestLayer_UndoErrorReported(t *testing.T) {
	base := copySchemaToTemp(t)
	m := &memLayer{files: map[string]storage.ConfigLayerFile{}, breakAfter: true}
	err := writeSchemaFiles(layerFiles{base: os.DirFS(base), store: m, mu: new(sync.Mutex)}, map[string][]byte{"help/index.ru.md": []byte("x\n")}, nil)
	if err == nil || !strings.Contains(err.Error(), "disk töla") || !strings.Contains(err.Error(), "sxema tekşiruvdan ötmadi") {
		t.Errorf("qaytariş xatosi yaşirildi: %v", err)
	}
}

// memLayer - xotiradagi qatlam. breakAfter: birinçi yozuvdan keyin boşqa server buzuq fayl qöşadi va keyingi yozuvlar ötmaydi.
type memLayer struct {
	storage.ConfigLayerStore
	files      map[string]storage.ConfigLayerFile
	breakAfter bool
	full       bool
	freeUp     bool // bitta xatodan keyin yana yozsa böladi
	lost       bool // COMMIT javobi yöqoldi (bir marta); passed - yozuv ötgan
	passed     bool
	onUndo     func() // qaytariş tranzaksiyasidan oldin boşqa server işlaydi
}

func (m *memLayer) ConfigLayerFiles(context.Context) ([]storage.ConfigLayerFile, error) {
	var out []storage.ConfigLayerFile
	for _, f := range m.files {
		out = append(out, f)
	}
	return out, nil
}

func (m *memLayer) ChangeConfigLayerFiles(_ context.Context, puts []storage.ConfigLayerFile, removes []string) error {
	if m.full {
		m.full = !m.freeUp
		return errors.New("disk töla")
	}
	if m.lost && !m.passed {
		return storage.ErrCommitUnknown
	}
	for _, f := range puts {
		m.files[f.Path] = f
	}
	for _, p := range removes {
		delete(m.files, p)
	}
	if m.breakAfter {
		m.full = true
		m.files["catalogs/zz.yaml"] = storage.ConfigLayerFile{Path: "catalogs/zz.yaml", Content: []byte("buzuq")}
	}
	if m.lost {
		return storage.ErrCommitUnknown
	}
	return nil
}

func (m *memLayer) UndoConfigLayerFiles(ctx context.Context, puts []storage.ConfigLayerFile, removes []string, written map[string]time.Time) error {
	if do := m.onUndo; do != nil {
		m.onUndo = nil
		do()
	}
	paths := slices.Clone(removes)
	for _, f := range puts {
		paths = append(paths, f.Path)
	}
	for _, p := range paths {
		if f, have := m.files[p]; have == written[p].IsZero() || !f.UpdatedAt.Equal(written[p]) {
			return storage.ErrStaleState
		}
	}
	m.lost = false
	return m.ChangeConfigLayerFiles(ctx, puts, removes)
}

func (m *memLayer) PutConfigLayerFile(ctx context.Context, f storage.ConfigLayerFile) error {
	return m.ChangeConfigLayerFiles(ctx, []storage.ConfigLayerFile{f}, nil)
}

func (m *memLayer) DeleteConfigLayerFile(ctx context.Context, p string) error {
	return m.ChangeConfigLayerFiles(ctx, nil, []string{p})
}

// Yozuv ötmasa baza özgarmagan: qaytariladigan narsa yöq, boşqa server ham ayblanmaydi.
func TestLayer_FailedWriteNothingToUndo(t *testing.T) {
	for _, always := range []bool{false, true} { // keyingi yozuv ötadi yoki u ham ötmaydi
		m := &memLayer{files: map[string]storage.ConfigLayerFile{"help/a.ru.md": {Path: "help/a.ru.md", Content: []byte("eski")}}, full: true, freeUp: !always}
		l := layerFiles{base: os.DirFS(t.TempDir()), store: m, mu: new(sync.Mutex)}
		_, err := swapSchemaFiles(l, map[string][]byte{"help/a.ru.md": []byte("A"), "help/b.ru.md": []byte("A")}, nil, nil, nil)
		if err == nil || err.Error() != "fayl yozilmadi: disk töla" {
			t.Errorf("always=%v, xato: %v", always, err)
		}
		if len(m.files) != 1 || string(m.files["help/a.ru.md"].Content) != "eski" {
			t.Errorf("always=%v, fayllar: %v", always, m.files)
		}
	}
}

// Yozuvdan keyin boşqa server saqlagan faylni bekor qiliş bosib ketmaydi.
func TestLayer_UndoKeepsOthersChange(t *testing.T) {
	m := &memLayer{files: map[string]storage.ConfigLayerFile{"help/a.ru.md": {Path: "help/a.ru.md", Content: []byte("eski")}}}
	l := layerFiles{base: os.DirFS(t.TempDir()), store: m, mu: new(sync.Mutex)}
	undo, err := swapSchemaFiles(l, map[string][]byte{"help/a.ru.md": []byte("A"), "help/b.ru.md": []byte("A"), "help/c.ru.md": []byte("A")}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"help/a.ru.md", "help/b.ru.md"} {
		m.files[p] = storage.ConfigLayerFile{Path: p, Content: []byte("B")}
	}
	err = undo(errors.New("sabab"))
	if err == nil || !strings.Contains(err.Error(), "sabab") || !strings.Contains(err.Error(), "help/a.ru.md, help/b.ru.md") {
		t.Errorf("xato: %v", err)
	}
	if len(m.files) != 2 || string(m.files["help/a.ru.md"].Content) != "B" || string(m.files["help/b.ru.md"].Content) != "B" {
		t.Errorf("fayllar: %v", m.files)
	}
}

// Yozuv ötmadi, şu orada boşqa server faylga aynan şu mazmunni saqladi: u uniki, eski nusxa bilan almaştirilmaydi.
func TestLayer_FailedWriteKeepsSameContent(t *testing.T) {
	m := &memLayer{files: map[string]storage.ConfigLayerFile{"help/a.ru.md": {Path: "help/a.ru.md", Content: []byte("eski")}}, full: true, freeUp: true}
	l := layerFiles{base: os.DirFS(t.TempDir()), store: m, mu: new(sync.Mutex)}
	apply, undo, err := l.prepare(map[string][]byte{"help/a.ru.md": []byte("A"), "help/b.ru.md": []byte("A")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := apply(); err == nil {
		t.Fatal("yozuv ötdi, xato kutilgan")
	}
	for _, p := range []string{"help/a.ru.md", "help/b.ru.md"} {
		m.files[p] = storage.ConfigLayerFile{Path: p, Content: []byte("A")}
	}
	if err := undo(); err != nil {
		t.Errorf("qaytariş: %v", err)
	}
	if string(m.files["help/a.ru.md"].Content) != "A" || string(m.files["help/b.ru.md"].Content) != "A" {
		t.Errorf("boşqa serverning fayllari: %v", m.files)
	}
}

// COMMIT javobi yöqoldi. Ötgan bölsa qaytariladi; ötmagan bölsa va boşqa server aynan şu mazmunni saqlagan bölsa, u uniki.
func TestLayer_LostCommit(t *testing.T) {
	for _, passed := range []bool{true, false} {
		m := &memLayer{files: map[string]storage.ConfigLayerFile{"help/a.ru.md": {Path: "help/a.ru.md", Content: []byte("eski")}}, lost: true, passed: passed}
		l := layerFiles{base: os.DirFS(t.TempDir()), store: m, mu: new(sync.Mutex)}
		apply, undo, err := l.prepare(map[string][]byte{"help/a.ru.md": []byte("A"), "help/b.ru.md": []byte("A")}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := apply(); !errors.Is(err, storage.ErrCommitUnknown) {
			t.Fatalf("yoziş: %v", err)
		}
		if passed {
			if err := undo(); err != nil || len(m.files) != 1 || string(m.files["help/a.ru.md"].Content) != "eski" {
				t.Errorf("qaytariş: %v %v", err, m.files)
			}
			continue
		}
		for _, p := range []string{"help/a.ru.md", "help/b.ru.md"} {
			m.files[p] = storage.ConfigLayerFile{Path: p, Content: []byte("A"), UpdatedAt: time.Now().Add(time.Second)}
		}
		if err := undo(); !errors.Is(err, storage.ErrStaleState) {
			t.Errorf("qaytariş: %v", err)
		}
		if string(m.files["help/a.ru.md"].Content) != "A" || string(m.files["help/b.ru.md"].Content) != "A" {
			t.Errorf("boşqa serverning fayllari: %v", m.files)
		}
	}
}

// Boşqa server tekşiruv bilan qaytariş orasida yozdi: uning fayli bosilmaydi, qolgani qaytariladi.
func TestLayer_UndoRace(t *testing.T) {
	m := &memLayer{files: map[string]storage.ConfigLayerFile{"help/a.ru.md": {Path: "help/a.ru.md", Content: []byte("eski")}}}
	l := layerFiles{base: os.DirFS(t.TempDir()), store: m, mu: new(sync.Mutex)}
	apply, undo, err := l.prepare(map[string][]byte{"help/a.ru.md": []byte("A"), "help/b.ru.md": []byte("A")}, nil)
	if err = errors.Join(err, apply()); err != nil {
		t.Fatal(err)
	}
	m.onUndo = func() {
		m.files["help/a.ru.md"] = storage.ConfigLayerFile{Path: "help/a.ru.md", Content: []byte("B"), UpdatedAt: time.Now().Add(time.Second)}
	}
	if err := undo(); !errors.Is(err, storage.ErrStaleState) || !strings.Contains(err.Error(), "help/a.ru.md") || strings.Contains(err.Error(), "help/b.ru.md") {
		t.Errorf("qaytariş: %v", err)
	}
	if len(m.files) != 1 || string(m.files["help/a.ru.md"].Content) != "B" {
		t.Errorf("fayllar: %v", m.files)
	}
}
