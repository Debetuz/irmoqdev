package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Konfigurator sxema fayllari bilan shu interfeys orqali ishlaydi (B64, 2026-12-01). Ikki rejim:
//
//   - papka (`irmoq run -schema <papka>`): fayllar diskda, git ostida - avvalgi xatti-harakat;
//   - bazadagi qatlam (Savdo.exe va boshqa yig'ilgan dasturlar): asos konfiguratsiya dastur ichida
//     (faqat o'qish), o'zgarishlar `irmoq_config_layer` jadvaliga yoziladi. Asos faylini o'zgartirish
//     uning nusxasini qatlamga yozadi (asosdagi xeshi bilan - yetkazuvchi yangilanishida ziddiyatni
//     aniqlash uchun). Asos faylini O'CHIRIB bo'lmaydi (loyiha qarori), qulflangan (pullik) nashrda
//     asos fayli umuman qatlamga nusxalanmaydi - faqat yangi fayllar.
//
// Yo'llar - nisbiy, "/" bilan (catalogs/Items.yaml); tekshiruvi resolveSchemaFile'da.
type schemaFiles interface {
	Read(rel string) ([]byte, error) // yo'q bo'lsa fs.ErrNotExist
	Write(rel string, data []byte) error
	Remove(rel string) error
	FS() (fs.FS, error) // amaldagi sxema ko'rinishi
	Load() (*metadata.SchemaRegistry, error)
	// prepare - bir neça faylni birga yoziş va öçiriş (swapSchemaFiles). Hali heç narsa yozilmaydi; undo avvalgi holatni tiklaydi.
	prepare(writes map[string][]byte, removes []string) (apply, undo func() error, err error)
}

var (
	// errBaseFileDelete — qatlam rejimida asos (yetkazuvchi) faylini o'chirishga urinish.
	errBaseFileDelete = errors.New("asos konfiguratsiya faylini o'chirib bo'lmaydi (faqat o'zgartirish yoki yangi obyekt qo'shish mumkin)")
	// errLockedBaseFile — qulflangan nashrda asos faylini o'zgartirishga urinish.
	errLockedBaseFile = errors.New("bu nashrning konfiguratsiyasi yopiq: asos faylini o'zgartirib bo'lmaydi - yangi obyekt yoki document_extension qo'shing")
)

// dirFiles — papka rejimi.
type dirFiles struct{ root string }

// local - diskdagi yöl. Papkadan taşqariga çiqadigani rad etiladi: yöl sxemaning özidan ham keladi (`script: <fayl>`).
func (d dirFiles) local(rel string) (string, error) {
	if !filepath.IsLocal(filepath.FromSlash(rel)) {
		return "", fmt.Errorf("%q: %w", rel, fs.ErrInvalid)
	}
	return d.full(rel), nil
}

func (d dirFiles) full(rel string) string { return filepath.Join(d.root, filepath.FromSlash(rel)) }

func (d dirFiles) Read(rel string) ([]byte, error) {
	p, err := d.local(rel)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}

func (d dirFiles) Write(rel string, data []byte) error {
	p, err := d.local(rel)
	if err != nil {
		return err
	}
	return replaceFile(p, data)
}

// replaceFile - faylni butun almaştiradi: yangi mazmun yonidagi vaqtinçalik faylga yozilib, diskka tuşgaç nomi almaşadi. Joyida
// yozilsa, yarmida uzilgan yoziş (tok öçişi, disk tölişi) buzuq sxema qoldirardi va dastur qayta oçilmasdi.
func replaceFile(path string, data []byte) (err error) {
	path = linkTarget(path) // havola örniga oddiy fayl qöyilmasin
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("papka yaratilmadi: %w", err)
	}
	// Bor faylning huquqi saqlanadi, yozişga yopiği almaştirilmaydi.
	perm, have := fs.FileMode(0o644), false
	switch old, oerr := os.OpenFile(path, os.O_WRONLY, 0); {
	case oerr == nil:
		st, serr := old.Stat()
		if err := errors.Join(serr, old.Close()); err != nil {
			return err
		}
		perm, have = st.Mode().Perm(), true
	case !errors.Is(oerr, fs.ErrNotExist):
		return oerr
	}
	// Nomi doimiy (yozuvçilar navbatda, schemaWrite), uzilgan yozişdan qolgani öçiriladi. Kengaytmasi .yaml emas va nuqta bilan
	// boşlanadi - sxemaga ham, versiyalar tarixiga ham kirmaydi. Asl fayldan kengroq huquq bilan bir lahza ham oçilmaydi.
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp")
	if err := os.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	first := perm
	if have {
		first = 0o600
	}
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, first)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp)
		}
	}()
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if have {
		if err = os.Chmod(tmp, perm); err != nil {
			return err
		}
	}
	// Windows: faylni muharrir yoki antivirus oçib turgan bölsa almaştiriş rad etiladi, odatda bir lahzaga.
	for i := 0; ; i++ {
		if err = os.Rename(tmp, path); err == nil || i == 20 {
			return err
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// linkTarget - havola körsatgan fayl (u hali yöq bölsa ham).
func linkTarget(path string) string {
	for range 40 {
		if real, err := filepath.EvalSymlinks(path); err == nil {
			return real
		}
		to, err := os.Readlink(path)
		if err != nil {
			break
		}
		if !filepath.IsAbs(to) {
			to = filepath.Join(filepath.Dir(path), to)
		}
		path = to
	}
	return path
}

func (d dirFiles) Remove(rel string) error {
	p, err := d.local(rel)
	if err != nil {
		return err
	}
	return os.Remove(p)
}

func (d dirFiles) FS() (fs.FS, error) { return os.DirFS(d.root), nil }

func (d dirFiles) Load() (*metadata.SchemaRegistry, error) { return metadata.LoadDir(d.root) }

// layerFiles — bazadagi qatlam rejimi.
type layerFiles struct {
	base   fs.FS
	store  storage.ConfigLayerStore
	locked bool
	mu     *sync.Mutex // bitta serverda yozuvlar ketma-ket (o'qib-yozish oralig'ida poyga bo'lmasin)
}

func layerFileMap(files []storage.ConfigLayerFile) map[string]storage.ConfigLayerFile {
	m := make(map[string]storage.ConfigLayerFile, len(files))
	for _, f := range files {
		m[f.Path] = f
	}
	return m
}

func (l layerFiles) files() (map[string]storage.ConfigLayerFile, error) {
	files, err := l.store.ConfigLayerFiles(context.Background())
	if err != nil {
		return nil, fmt.Errorf("konfiguratsiya qatlami o'qilmadi: %w", err)
	}
	return layerFileMap(files), nil
}

func (l layerFiles) Read(rel string) ([]byte, error) {
	m, err := l.files()
	if err != nil {
		return nil, err
	}
	if f, ok := m[rel]; ok {
		return f.Content, nil
	}
	if l.locked {
		if _, err := fs.Stat(l.base, rel); err == nil {
			return nil, cfgFail(errLockedBaseFile, "base_locked", "file", rel)
		}
	}
	return fs.ReadFile(l.base, rel)
}

func contentHash(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// change - özgariş qatlamda nimani yozib, nimani öçiradi (m - hozirgi qatorlari).
func (l layerFiles) change(m map[string]storage.ConfigLayerFile, writes map[string][]byte, removes []string) (puts []storage.ConfigLayerFile, drop []string, err error) {
	for _, rel := range removes {
		if _, err := fs.Stat(l.base, rel); err == nil {
			return nil, nil, cfgFail(fmt.Errorf("%s: %w", rel, errBaseFileDelete), "base_delete", "file", rel)
		}
		if _, ok := m[rel]; ok {
			drop = append(drop, rel)
		}
	}
	for _, rel := range slices.Sorted(maps.Keys(writes)) {
		data := writes[rel]
		old, have := m[rel]
		baseData, baseErr := fs.ReadFile(l.base, rel)
		if baseErr == nil && l.locked {
			return nil, nil, cfgFail(fmt.Errorf("%s: %w", rel, errLockedBaseFile), "base_locked", "file", rel)
		}
		if baseErr == nil && bytes.Equal(baseData, data) {
			// Asos bilan bir xil - nusxa keraksiz (yetkazuvchi variantiga qaytarish ham shu).
			if have {
				drop = append(drop, rel)
			}
			continue
		}
		f := storage.ConfigLayerFile{Path: rel, Content: data}
		if have {
			f.BaseHash = old.BaseHash // nusxa qaysi asos versiyasidan olingani o'zgarmaydi
		} else if baseErr == nil {
			f.BaseHash = contentHash(baseData)
		}
		puts = append(puts, f)
	}
	return puts, drop, nil
}

// prepare - hamma fayl bitta tranzaksiyada yoziladi. Bekor qiliş qatorlarni aynan tiklaydi: mazmundan qayta yozilsa, asosning
// qaysi versiyasidan olingani (BaseHash) yöqolardi.
func (l layerFiles) prepare(writes map[string][]byte, removes []string) (apply, undo func() error, err error) {
	m, err := l.files()
	if err != nil {
		return nil, nil, err
	}
	if _, _, err := l.change(m, writes, removes); err != nil {
		return nil, nil, err
	}
	var back []storage.ConfigLayerFile
	var added []string
	wrote := map[string]time.Time{} // yozuv belgisi (UpdatedAt): boşqa server aynan şu mazmunni yozsa ham belgisi boşqa; öçirilgani bu yerda yöq
	apply = func() error {
		l.mu.Lock()
		defer l.mu.Unlock()
		m, err := l.files()
		if err != nil {
			return err
		}
		puts, drop, err := l.change(m, writes, removes)
		if err != nil || len(puts)+len(drop) == 0 {
			return err
		}
		now := time.Now().UTC()
		for i, f := range puts {
			puts[i].UpdatedAt, wrote[f.Path] = now, now
			if old, ok := m[f.Path]; ok {
				back = append(back, old)
			} else {
				added = append(added, f.Path)
			}
		}
		for _, rel := range drop {
			back = append(back, m[rel])
		}
		err = l.store.ChangeConfigLayerFiles(context.Background(), puts, drop)
		if err != nil && !errors.Is(err, storage.ErrCommitUnknown) { // heç narsa yozilmadi: şu mazmunni endi boşqa server saqlagan bölişi mumkin
			back, added = nil, nil
		}
		return err
	}
	undo = func() error {
		if len(back)+len(added) == 0 {
			return nil
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		var others []string
		for range 5 { // tekşiruvdan keyin boşqa server yozib ulgursa, yangi holat böyiça qaytadan
			if others, err = l.revert(back, added, wrote); !errors.Is(err, storage.ErrStaleState) {
				break
			}
		}
		if err != nil {
			return err
		}
		if len(others) == 0 {
			return nil
		}
		return fmt.Errorf("%w: boşqa serverda özgartirilgan: %s", storage.ErrStaleState, strings.Join(others, ", "))
	}
	return apply, undo, nil
}

// revert - back (avvalgi qatorlar) va added (qöşilgan fayllar) ni qaytaradi. Şu orada boşqa server özgartirgani uniki: tegilmaydi, others.
func (l layerFiles) revert(back []storage.ConfigLayerFile, added []string, wrote map[string]time.Time) (others []string, err error) {
	m, err := l.files()
	if err != nil {
		return nil, err
	}
	ours := func(rel string) bool {
		now, have := m[rel]
		at, put := wrote[rel]
		if have == put && now.UpdatedAt.Equal(at) {
			return true
		}
		others = append(others, rel)
		return false
	}
	var puts []storage.ConfigLayerFile
	for _, f := range back {
		if now, have := m[f.Path]; have && now.BaseHash == f.BaseHash && bytes.Equal(now.Content, f.Content) {
			continue // yozuv ötmagan: avvalgi holat joyida
		}
		if ours(f.Path) {
			puts = append(puts, f)
		}
	}
	var drop []string
	for _, rel := range added {
		if _, have := m[rel]; have && ours(rel) {
			drop = append(drop, rel)
		}
	}
	if len(puts)+len(drop) == 0 {
		return others, nil
	}
	return others, l.store.UndoConfigLayerFiles(context.Background(), puts, drop, wrote)
}

func (l layerFiles) Write(rel string, data []byte) error {
	apply, _, err := l.prepare(map[string][]byte{rel: data}, nil)
	if err != nil {
		return err
	}
	return apply()
}

func (l layerFiles) Remove(rel string) error {
	if _, err := l.Read(rel); errors.Is(err, fs.ErrNotExist) {
		return fs.ErrNotExist
	}
	apply, _, err := l.prepare(nil, []string{rel})
	if err != nil {
		return err
	}
	return apply()
}

func (l layerFiles) FS() (fs.FS, error) {
	m, err := l.files()
	if err != nil {
		return nil, err
	}
	return metadata.NewOverlayFS(l.base, layerMapFS(m)), nil
}

func (l layerFiles) Load() (*metadata.SchemaRegistry, error) {
	fsys, err := l.FS()
	if err != nil {
		return nil, err
	}
	return metadata.LoadFS(fsys, ".")
}

func layerMapFS(m map[string]storage.ConfigLayerFile) fs.FS {
	out := fstest.MapFS{}
	for p, f := range m {
		out[path.Clean(p)] = &fstest.MapFile{Data: f.Content, Mode: 0o644}
	}
	return out
}

// LayerFS — qatlam fayllaridan fs.FS (standalone ishga tushishda sxemani yuklash uchun).
func LayerFS(files []storage.ConfigLayerFile) fs.FS { return layerMapFS(layerFileMap(files)) }

// schemaFiles — joriy rejimdagi fayllar; Konfigurator mavjud bo'lmasa errConfiguratorDisabled.
func (s *Server) schemaFiles() (schemaFiles, error) {
	if s.SchemaDir != "" {
		return dirFiles{root: s.SchemaDir}, nil
	}
	if s.LayerBase != nil {
		ls, ok := s.Store.(storage.ConfigLayerStore)
		if !ok {
			return nil, errConfiguratorDisabled
		}
		return layerFiles{base: s.LayerBase, store: ls, locked: s.LayerLocked, mu: &s.layerMu}, nil
	}
	return nil, errConfiguratorDisabled
}

// tooLarge - tana çegaradan (max bayt) katta bölsa 413 yozadi.
func tooLarge(w http.ResponseWriter, err error, max int) bool {
	if !errors.As(err, new(*http.MaxBytesError)) {
		return false
	}
	writeJSON(w, http.StatusRequestEntityTooLarge, errorBody{Error: fmt.Sprintf("yuborilgan maʼlumot %d MB dan katta", max>>20), Code: "request_too_large"})
	return true
}

// schemaWrite - sxema fayllarini yozadigan yöllar uçun: öqiş, tekşiriş va yoziş bitta navbatda, bir vaqtda kelgan ikki saqlaş
// bir-birining özgarişini öçirmaydi. Tana navbatdan oldin öqiladi - sekin mijoz boşqalarni kuttirmaydi.
func (s *Server) schemaWrite(next http.HandlerFunc) http.HandlerFunc {
	return s.withAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, layerArchiveMax+1<<20))
			if tooLarge(w, err, layerArchiveMax) {
				return
			}
			if err != nil {
				writeError(w, fmt.Errorf("sörov tanasi öqilmadi: %w", err))
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		// Javob xotirada yiğilib, navbatdan keyin yuboriladi: uni sekin olayotgan mijoz ham boşqalarni kuttirmaydi.
		rec := httptest.NewRecorder()
		func() {
			s.schemaMu.Lock()
			defer s.schemaMu.Unlock()
			next(&msgWriter{ResponseWriter: rec, viewer: viewerOf(w)}, r)
		}()
		maps.Copy(w.Header(), rec.Header())
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
	})
}

// configuratorEnabled — /metadata uchun.
func (s *Server) configuratorEnabled() bool {
	_, err := s.schemaFiles()
	return err == nil
}

// SetLayerError — qatlam bilan sxema yuklanmagani haqidagi xabar (bo'sh - xato yo'q).
func (s *Server) SetLayerError(msg string) { s.setLayerError(msg) }

func (s *Server) setLayerError(msg string) { s.layerErr.Store(&msg) }

func (s *Server) layerError() string {
	if p := s.layerErr.Load(); p != nil {
		return *p
	}
	return ""
}

// configLayerJSON — /metadata uchun: qatlam rejimi (papka rejimida va oddiy foydalanuvchiga - nil).
func (s *Server) configLayerJSON(ctx context.Context, p *principal) any {
	if s.SchemaDir != "" || s.LayerBase == nil || (p != nil && !p.Admin) {
		return nil
	}
	return map[string]any{"locked": s.LayerLocked, "error": s.layerError(), "conflicts": s.layerConflicts(ctx)}
}

// SetIndexProblems — takrorlar tufayli yoqilmagan noyob indekslar (B66), administratorga ko'rsatiladi.
func (s *Server) SetIndexProblems(problems []storage.IndexProblem) {
	lines := make([]string, len(problems))
	for i, p := range problems {
		lines[i] = p.String()
	}
	s.ixProblems.Store(&lines)
}

func (s *Server) indexProblems(p *principal) []string { return adminList(p, &s.ixProblems) }

// SetChartProblems - sxemadagi balansdan taşqari belgilar bazaga yozilmagan (rad etilgan yoki server uni özi yozmaydi):
// dastur bazadagi belgilar bilan işlayapti. Administratorga körsatiladi; muvaffaqiyatli "▶" tozalaydi.
func (s *Server) SetChartProblems(lines []string) { s.markProb.Store(&lines) }

func (s *Server) chartProblems(p *principal) []string { return adminList(p, &s.markProb) }

func adminList(p *principal, list *atomic.Pointer[[]string]) []string {
	if p != nil && !p.Admin {
		return nil
	}
	if v := list.Load(); v != nil && len(*v) > 0 {
		return *v
	}
	return nil
}
