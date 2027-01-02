// Package pack - konfiguratsiyani tayyor dastur ichiga qadoqlash (B48b, 2026-12-01; 1C "поставка"):
// universal `irmoq.exe` o'zining nusxasini oladi va OXIRIGA konfiguratsiyani zip qilib qo'shadi. Go va C
// kompilyatori kerak emas, 1-2 soniya. Ishga tushganda dastur o'z faylining oxiriga qaraydi: qadoq bo'lsa -
// shu konfiguratsiya bilan tayyor mahsulot (Savdo.exe) bo'lib ishlaydi, bo'lmasa - oddiy irmoq.exe.
//
// Fayl tuzilishi: [dastur][zip][izoh: zip uzunligi uint64 LE][bayroqlar uint64 LE]["IRMOQPK1"].
// Windows .exe oxiridagi qo'shimcha ma'lumotni (overlay) yuklovchi e'tiborga olmaydi. Raqamli imzo
// (Authenticode) qadoqdan KEYIN qo'yiladi - aks holda imzo buziladi.
package pack

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/Debetuz/irmoqdev/bi" // dataset ko'rsatkiçlarini sxema yuklanişida tekşirish (0.30)
	"github.com/Debetuz/irmoqdev/metadata"
	_ "github.com/Debetuz/irmoqdev/query" // query: manbali hisobotlarni sxema yuklanishida tekshirish uchun
)

const (
	magic       = "IRMOQPK1"
	trailerSize = 8 + 8 + len(magic)
	// FlagLocked - "Konfiguratsiyani ochish" (unpack) taqiqlangan (pullik nashr). Bu oddiy foydalanuvchini
	// to'xtatadi, tajribali dasturchini emas: haqiqiy himoya - litsenziya kaliti (B41/B46).
	FlagLocked uint64 = 1
)

// ErrLocked - qadoq ochishga yopiq.
var ErrLocked = errors.New("bu dasturning konfiguratsiyasi yopiq (pullik nashr): ochib bo'lmaydi")

// Info - qadoq haqida.
type Info struct {
	Size   int64 // zip hajmi
	Locked bool
}

// readTrailer - fayl oxiridagi izoh; qadoq yo'q bo'lsa ok=false.
func readTrailer(f io.ReaderAt, size int64) (zipOff, zipLen int64, flags uint64, ok bool, err error) {
	if size < int64(trailerSize) {
		return 0, 0, 0, false, nil
	}
	buf := make([]byte, trailerSize)
	if _, err := f.ReadAt(buf, size-int64(trailerSize)); err != nil {
		return 0, 0, 0, false, err
	}
	if string(buf[16:]) != magic {
		return 0, 0, 0, false, nil
	}
	zipLen = int64(binary.LittleEndian.Uint64(buf[0:8]))
	flags = binary.LittleEndian.Uint64(buf[8:16])
	zipOff = size - int64(trailerSize) - zipLen
	if zipLen <= 0 || zipOff <= 0 {
		return 0, 0, 0, false, fmt.Errorf("pack: qadoq izohi buzilgan")
	}
	return zipOff, zipLen, flags, true, nil
}

// MaxConfig - qadoqdagi konfiguratsiya chegarasi (xotiraga o'qiladi).
const MaxConfig = 256 << 20

// Open - exePath ichidagi konfiguratsiya (fs.FS, zip ildizi = sxema ildizi). Qadoq yo'q bo'lsa ok=false.
// Konfiguratsiya xotiraga o'qiladi va fayl darhol yopiladi: ishlab turgan dastur o'z faylini ochiq ushlab
// turmasligi kerak, aks holda Windows uni qayta nomlashga yo'l qo'ymaydi va dastur o'zini yangilay olmaydi
// (B74, 2026-12-07 brauzer sinovida topilgan). closer moslik uchun qoldirilgan (hech narsa qilmaydi).
func Open(exePath string) (fsys fs.FS, info Info, ok bool, closer io.Closer, err error) {
	f, err := os.Open(exePath)
	if err != nil {
		return nil, Info{}, false, nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, Info{}, false, nil, err
	}
	off, n, flags, ok, err := readTrailer(f, st.Size())
	if err != nil || !ok {
		return nil, Info{}, false, nil, err
	}
	if n > MaxConfig {
		return nil, Info{}, false, nil, fmt.Errorf("pack: qadoqdagi konfiguratsiya juda katta (%d bayt)", n)
	}
	buf := make([]byte, n)
	if _, err := f.ReadAt(buf, off); err != nil {
		return nil, Info{}, false, nil, fmt.Errorf("pack: qadoq o'qilmadi: %w", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf), n)
	if err != nil {
		return nil, Info{}, false, nil, fmt.Errorf("pack: qadoqdagi zip o'qilmadi: %w", err)
	}
	return zr, Info{Size: n, Locked: flags&FlagLocked != 0}, true, io.NopCloser(nil), nil
}

// baseBytes - dastur fayli qadoqsiz (agar qadoqlangan bo'lsa - qadoq olib tashlanadi).
func baseBytes(exePath string) ([]byte, error) {
	data, err := os.ReadFile(exePath)
	if err != nil {
		return nil, err
	}
	off, _, _, ok, err := readTrailer(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	if ok {
		data = data[:off]
	}
	return data, nil
}

// SkipFile - qadoqqa kirmaydigan fayllar: yashirin papkalar (.git), baza va zaxira fayllari, sinov yozuvlari,
// konfiguratsiya testlari (tests/), foydalanuvçilar fayli (SecretFile).
func SkipFile(p string) bool {
	// Konfiguratsiya testlari (`irmoq test`, B78) - ishlab chiqish vositasi, dasturga kirmaydi.
	if p == "tests" || strings.HasPrefix(p, "tests/") {
		return true
	}
	for _, part := range strings.Split(p, "/") {
		if strings.HasPrefix(part, ".") && part != "." {
			return true
		}
	}
	low := strings.ToLower(p)
	for _, ext := range []string{".db", ".db-wal", ".db-shm", ".exe", ".log"} {
		if strings.HasSuffix(low, ext) {
			return true
		}
	}
	return SecretFile(p)
}

// viaLink - dir içidagi p ga yölda havola bormi: özi yoki papkalaridan biri. d.Type() faqat faylning özini aytadi: bir qatlamda havola,
// boşqasida oddiy bölgan papka birlaşmada oddiy körinadi.
func viaLink(dir, p string) bool {
	for ; p != "."; p = path.Dir(p) {
		if st, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(p))); err != nil || !st.Mode().IsRegular() && !st.IsDir() {
			return true
		}
	}
	return false
}

// LinkInside - dir içidagi p havolasi (symlink) şu papkadagi oddiy faylga olib boradimi va u fayl skip böyiça taşlab ketilmaydimi.
// Nom tekşiruvi havolaning öz nomini köradi: «releases.md» ortida parol fayli yoki begona fayl turişi mumkin (O238).
func LinkInside(dir, p string, skip func(string) bool) bool {
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	file, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(p)))
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(root, file)
	if err != nil || !filepath.IsLocal(rel) || skip(filepath.ToSlash(rel)) {
		return false
	}
	st, err := os.Stat(file)
	return err == nil && st.Mode().IsRegular()
}

// SecretFile - foydalanuvçilar va SSO fayli (parol xeşlari, 2FA va OIDC kalitlari): dastur içiga ham, konfiguratsiya
// versiyalariga ham kirmaydi. Nomning oxiri qaraladi: `auth.json`, `<baza>.auth.json`, `launcher_auth.json` (O133). Davomi bor
// nom ham: yarim yozilgan `.tmp` va tiklaşdan oldingi `.before-restore-...` nusxasi.
// Tiklaşdan oldingi baza nusxasi (`<baza>.before-restore-...`) ham şu yerda: uning kengaytmasi `.db` emas. Windows xizmatining fayllari
// (`<nom>-service.key`, `.dsn`) ham: sirlar kaliti va PostgreSQL paroli.
func SecretFile(p string) bool {
	low := strings.ToLower(path.Base(p))
	if strings.Contains(low, ".before-restore-") || strings.Contains(low, "-service.key") || strings.HasSuffix(low, "-service.dsn") {
		return true
	}
	for _, name := range []string{"auth.json", "oidc.json"} {
		if strings.HasSuffix(low, name) || strings.Contains(low, name+".") {
			return true
		}
	}
	return false
}

// Options - qadoqlash sozlamalari.
type Options struct {
	Locked bool // "Konfiguratsiyani ochish" taqiqlanadi
}

// Result - qadoqlash natijasi.
type Result struct {
	Out     string
	Files   int
	ZipSize int64
	Schema  string // sxema versiyasi
}

// Pack - baseExe (odatda universal irmoq.exe) nusxasiga layers (asos + qatlamlar, B40) konfiguratsiyasini
// qo'shib out faylini yozadi. Avval sxema to'liq tekshiriladi (xato bo'lsa hech narsa yozilmaydi).
func Pack(baseExe string, layers []string, out string, opts Options) (Result, error) {
	if len(layers) == 0 {
		return Result{}, fmt.Errorf("pack: sxema papkasi berilmagan")
	}
	reg, err := metadata.LoadDirs(layers...)
	if err != nil {
		return Result{}, fmt.Errorf("pack: sxema xatolari:\n%w", err)
	}
	absBase, _ := filepath.Abs(baseExe)
	absOut, _ := filepath.Abs(out)
	if strings.EqualFold(absBase, absOut) {
		return Result{}, fmt.Errorf("pack: natija fayli manba dastur bilan bir xil bo'lmasligi kerak")
	}
	base, err := baseBytes(baseExe)
	if err != nil {
		return Result{}, fmt.Errorf("pack: manba dastur o'qilmadi: %w", err)
	}

	// Paketlar (2026-12-12): app.yaml `packages:` papkalari ham dastur içiga yiğiladi (eng pastki qatlam).
	all, _, err := metadata.ExpandLayers(layers)
	if err != nil {
		return Result{}, fmt.Errorf("pack: paketlar: %w", err)
	}
	fss := make([]fs.FS, len(all))
	for i, l := range all {
		fss[i] = os.DirFS(l)
	}
	src := metadata.NewOverlayFS(fss...)
	if base, err = applyResources(base, reg, src, filepath.Base(absOut)); err != nil {
		return Result{}, err
	}
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	files := 0
	err = fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		if SkipFile(p) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		for i := len(all) - 1; i >= 0; i-- { // yuqori qatlamdagi yozuv işlatiladi (OverlayFS)
			if _, err := os.Lstat(filepath.Join(all[i], filepath.FromSlash(p))); err == nil {
				if viaLink(all[i], p) && !LinkInside(all[i], p, SkipFile) {
					return fmt.Errorf("%s: havola konfiguratsiya papkasidagi oddiy faylga olib bormaydi, örniga faylning özini qöying", p)
				}
				break
			}
		}
		data, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: p, Method: zip.Deflate, Modified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
		files++
		return nil
	})
	if err != nil {
		return Result{}, fmt.Errorf("pack: konfiguratsiya fayllari o'qilmadi: %w", err)
	}
	if err := zw.Close(); err != nil {
		return Result{}, err
	}
	var trailer [trailerSize]byte
	binary.LittleEndian.PutUint64(trailer[0:8], uint64(zbuf.Len()))
	var flags uint64
	if opts.Locked {
		flags |= FlagLocked
	}
	binary.LittleEndian.PutUint64(trailer[8:16], flags)
	copy(trailer[16:], magic)

	if err := os.MkdirAll(filepath.Dir(absOut), 0o755); err != nil {
		return Result{}, err
	}
	tmp := absOut + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return Result{}, err
	}
	for _, part := range [][]byte{base, zbuf.Bytes(), trailer[:]} {
		if _, err := f.Write(part); err != nil {
			f.Close()
			os.Remove(tmp)
			return Result{}, err
		}
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return Result{}, err
	}
	if err := os.Rename(tmp, absOut); err != nil {
		os.Remove(tmp)
		return Result{}, fmt.Errorf("pack: %s yozilmadi (dastur ishlab turgan bo'lishi mumkin): %w", absOut, err)
	}
	return Result{Out: absOut, Files: files, ZipSize: int64(zbuf.Len()), Schema: reg.Version}, nil
}

// Unpack - qadoqlangan dasturdagi konfiguratsiyani dir papkasiga chiqaradi (mavjud fayllar ustidan
// yozilmaydi). Yopiq qadoq - ErrLocked.
func Unpack(exePath, dir string) (int, error) {
	fsys, info, ok, closer, err := Open(exePath)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, fmt.Errorf("pack: %s ichida konfiguratsiya yo'q (oddiy irmoq.exe)", exePath)
	}
	defer closer.Close()
	if info.Locked {
		return 0, ErrLocked
	}
	n := 0
	err = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		dst := filepath.Join(dir, filepath.FromSlash(p))
		if _, err := os.Stat(dst); err == nil {
			return fmt.Errorf("pack: %s allaqachon mavjud (ustidan yozilmaydi)", dst)
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		n++
		return os.WriteFile(dst, data, 0o644)
	})
	return n, err
}
