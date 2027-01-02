// Package vault - bazadagi sirlarni (parol, API kaliti) şifrlaydi (O148). Şifr kaliti bazadan TAŞQARIDA turadi: baza nusxasini
// olgan odam sirlarni öqiy olmaydi, boşqa kompyuterda oçilgan nusxa esa telefonga javob bera olmaydi.
//
// Kalit qayerdan olinadi:
//   - IRMOQ_SECRET_KEY muhit özgaruvçisi (kamida 32 belgi) - bitta bazaga bir neçta server ulanganda hammasida bir xil;
//   - bölmasa foydalanuvçi papkasidagi IRMOQ/secret.key fayli, birinçi kerak bölganda tuziladi. Windows'da u DPAPI bilan şu
//     foydalanuvçiga bog'langan, boşqa tizimda huquqi 0600;
//   - Windows xizmatida - dastur yonidagi `<nom>-service.key` (UseService): xizmat örnatilganda foydalanuvçining kaliti unga ham
//     yoziladi, öçirilganda qaytadi (Share), sirlar qayta kiritilmaydi (O208).
//
// Faylda bir neçta kalit bölişi mumkin (har qatorda bittadan): yangi sir birinçisi bilan şifrlanadi, eskisi öz kaliti bilan oçiladi.
// Oçilmay qolgan fayl öçirilmaydi: yangi sir kiritilganda unga yangi kalit qöşiladi (Renew).
//
// Kalit yöqolsa sirlar tiklanmaydi - qayta kiritiladi. Boşqa maʼlumot şifrlanmaydi.
package vault

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// EnvKey - kalitni beradigan muhit özgaruvçisi.
const EnvKey = "IRMOQ_SECRET_KEY"

const prefix = "enc:v1:"

var (
	// ErrOtherKey - sir boşqa kalit bilan şifrlangan (baza boşqa kompyuterdan köçirilgan yoki dastur boşqa Windows hisobida oçilgan).
	ErrOtherKey = errors.New("sir boşqa kompyuterda yoki boşqa Windows hisobida şifrlangan, uni qayta kiriting")
	// ErrBroken - şifrlangan matn buzilgan yoki boşqa maydondan köçirilgan.
	ErrBroken = errors.New("şifrlangan sir buzilgan, uni qayta kiriting")
	// ErrUnreadable - kalit fayli bor, lekin içidagi kalit oçilmaydi: Windows paroli majburan almaştirilgan yoki fayl buzilgan.
	ErrUnreadable = errors.New("kalit fayli öqilmadi")
)

// Vault - kalitlar; yangi sir birinçisi bilan şifrlanadi.
type Vault struct {
	id   string
	keys map[string]cipher.AEAD
}

// File - kalit fayli.
type File struct {
	Path string
	// Guard - xizmatning fayli uçun: faylni boşqa hisoblardan yopadi, kalit yozilişidan OLDIN çaqiriladi. Bunday kalit DPAPI bilan
	// hisobga emas, kompyuterga bog'lanadi (uni foydalanuvçi yozadi, xizmat öqiydi), papka nusxasi boşqa kompyuterda foydasiz.
	// nil - foydalanuvçining öz fayli.
	Guard func(path string) error
}

var service File

// UseService - şu jarayon Windows xizmati: kalit uning öz faylida (Open dan oldin çaqiriladi).
func UseService(f File) { service = f }

// Open - kalitni oladi, fayl bölmasa tuzadi; file böş bölsa xizmat yoki foydalanuvçining odatdagi fayli.
func Open(file string) (*Vault, error) { return open(file, false) }

// Renew - Open, lekin kalit fayli oçilmasa (ErrUnreadable) unga yangi kalit qöşadi. Faqat yangi sir kiritilganda çaqiriladi: eski
// sirlar baribir oçilmayotgan edi.
func Renew(file string) (*Vault, error) { return open(file, true) }

func open(file string, renew bool) (*Vault, error) {
	if v := os.Getenv(EnvKey); v != "" {
		if len(v) < 32 {
			return nil, fmt.Errorf("%s juda qisqa: kamida 32 belgi kerak", EnvKey)
		}
		k := sha256.Sum256([]byte(v))
		return fromKeys([][]byte{k[:]})
	}
	files, err := places(file)
	if err != nil {
		return nil, err
	}
	var keys [][]byte
	var bad error
	for _, f := range files {
		k, err := load(f.Path)
		keys = append(keys, k...)
		if err != nil && !errors.Is(err, fs.ErrNotExist) && bad == nil {
			bad = fmt.Errorf("sirlar kaliti (%s): %w", f.Path, err)
		}
	}
	if len(keys) == 0 {
		if bad != nil && !(renew && errors.Is(bad, ErrUnreadable)) {
			return nil, bad
		}
		for _, f := range files { // xizmat faylini yopib bölmasa (masalan FAT disk) - xizmat hisobining öz papkasi
			if keys, err = grow(f); err == nil {
				break
			}
			err = fmt.Errorf("sirlar kaliti (%s): %w", f.Path, err)
		}
		if err != nil {
			return nil, err
		}
	}
	return fromKeys(keys)
}

// places - kalit qidiriladigan fayllar, yangi kalit birinçisiga yoziladi. Xizmatda ikkinçisi ham bor: 0.71.0 kalitni xizmat hisobining
// papkasiga yozgan.
func places(file string) ([]File, error) {
	if file != "" {
		return []File{{Path: file}}, nil
	}
	def, err := DefaultFile()
	if service.Path == "" {
		return []File{{Path: def}}, err
	}
	if err != nil {
		return []File{service}, nil
	}
	return []File{service, {Path: def}}, nil
}

// Share - from dagi kalitlarni to ga ham yozadi: ikkala tomon bir-birining sirlarini oçadi. false - from yöq.
func Share(from, to File) (bool, error) {
	keys, err := load(from.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err == nil {
		_, err = grow(to, keys...)
	}
	return err == nil, err
}

// DefaultFile - kalit faylining odatdagi joyi.
func DefaultFile() (string, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("sirlar kaliti uçun papka topilmadi (%s ni bering): %w", EnvKey, err)
	}
	return filepath.Join(d, "IRMOQ", "secret.key"), nil
}

func fromKeys(keys [][]byte) (*Vault, error) {
	v := &Vault{keys: map[string]cipher.AEAD{}}
	for _, key := range keys {
		b, err := aes.NewCipher(key)
		if err != nil {
			return nil, err
		}
		a, err := cipher.NewGCM(b)
		if err != nil {
			return nil, err
		}
		h := sha256.Sum256(append([]byte("irmoq-key-id:"), key...))
		id := hex.EncodeToString(h[:4])
		if v.keys[id] = a; v.id == "" {
			v.id = id
		}
	}
	return v, nil
}

// load - fayldagi oçiladigan kalitlar; bittasi ham oçilmasa ErrUnreadable.
func load(file string) ([][]byte, error) {
	if st, err := os.Stat(file); err == nil && runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 { // nusxadan oçiq huquq bilan tiklangan
		if err := os.Chmod(file, 0o600); err != nil {
			return nil, fmt.Errorf("kalit faylini boşqalar öqiy oladi: %w", err)
		}
	}
	var keys [][]byte
	missing := false
	err := retry(func() error {
		b, err := os.ReadFile(file)
		if missing = errors.Is(err, fs.ErrNotExist); missing {
			return nil
		}
		if err == nil {
			keys, err = parse(b)
		}
		return err
	})
	if missing {
		return nil, &fs.PathError{Op: "open", Path: file, Err: fs.ErrNotExist}
	}
	return keys, err
}

// retry - yarim soniyagaça qayta urinadi: boşqa nusxa faylni almaştirayotgan payt Windows uni öqişga ham, almaştirişga ham bermaydi.
func retry(do func() error) (err error) {
	for range 20 {
		if err = do(); err == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	return err
}

func openLine(line string) ([]byte, error) {
	k, err := base64.StdEncoding.DecodeString(line)
	if err == nil {
		k, err = unprotect(k)
	}
	if err == nil && len(k) != 32 {
		err = errors.New("kalit uzunligi notöğri")
	}
	return k, err
}

// Locked - faylda şu yerda oçilmaydigan kalit bor: boşqa kompyuterda yoki boşqa Windows hisobida şifrlangan. Share uni köçirmaydi.
func Locked(file string) (bool, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return false, err
	}
	for line := range strings.Lines(string(b)) {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if _, err := openLine(line); err != nil {
			return true, nil
		}
	}
	return false, nil
}

// parse - oçilgan kalitlar; oçilmagan qatorlar taşlab ketiladi, bittasi ham oçilmasa err - sababi.
func parse(b []byte) (keys [][]byte, err error) {
	err = fmt.Errorf("%w: fayl böş", ErrUnreadable)
	for line := range strings.Lines(string(b)) {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		k, e := openLine(line)
		if e != nil {
			err = fmt.Errorf("%w: %v", ErrUnreadable, e)
			continue
		}
		keys = append(keys, k)
	}
	if len(keys) > 0 {
		err = nil
	}
	return keys, err
}

// grow - faylga undagi yöq kalitlarni qöşadi; add berilmasa va oçiladigan kalit bölmasa yangisini tuzadi. Mavjud qatorlar (oçilmaydigani
// ham) qoladi: Windows paroli qaytarilsa eski sirlar yana oçiladi. Fayldagi hamma oçiladigan kalitni qaytaradi.
func grow(f File, add ...[]byte) (keys [][]byte, err error) {
	if err := os.MkdirAll(filepath.Dir(f.Path), 0o700); err != nil {
		return nil, err
	}
	tmp := f.Path + ".new"
	w, err := claim(tmp)
	if err != nil {
		return nil, err
	}
	defer func() {
		if w != nil { // almaştirilmadi
			_ = w.Close()
			_ = os.Remove(tmp)
		}
	}()
	var old []byte
	err = retry(func() (err error) {
		if old, err = os.ReadFile(f.Path); errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if keys, _ = parse(old); len(keys) == 0 && len(add) == 0 {
		k := make([]byte, 32)
		rand.Read(k)
		add = [][]byte{k}
	}
	text := strings.TrimSpace(string(old))
	before := len(keys)
	for _, k := range add {
		if slices.ContainsFunc(keys, func(x []byte) bool { return bytes.Equal(x, k) }) {
			continue
		}
		p, err := protect(k, f.Guard != nil)
		if err != nil {
			return nil, err
		}
		text = strings.TrimSpace(text + "\n" + base64.StdEncoding.EncodeToString(p))
		keys = append(keys, k)
	}
	if len(keys) == before {
		// Qöşadigan kalit yöq, lekin fayl bekitilmagan nusxadan kelgan bölişi mumkin: örnatiş (Share) uni baribir yopadi.
		if f.Guard != nil && len(add) > 0 {
			if err := f.Guard(f.Path); err != nil {
				return nil, fmt.Errorf("fayl boşqa hisoblardan yopilmadi: %w", err)
			}
		}
		return keys, nil
	}
	if f.Guard != nil {
		if err := f.Guard(tmp); err != nil {
			return nil, fmt.Errorf("fayl boşqa hisoblardan yopilmadi: %w", err)
		}
	}
	_, err = w.WriteString(text)
	if err = errors.Join(err, w.Sync(), w.Close()); err == nil {
		err = retry(func() error { return os.Rename(tmp, f.Path) })
	}
	if w = nil; err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return keys, nil
}

// claimLimit - egasi yöqolgan (dastur yarmida öçgan) .new fayli şundan keyin olib taşlanadi.
const claimLimit = 10 * time.Second

// claim - .new faylini yaratadi. Uni bitta nusxa yarata oladi, qolganlari kutadi va keyin natijasini körib işlaydi: ikki nusxa bir
// vaqtda yozib, birining kaliti yöqolmaydi.
func claim(tmp string) (*os.File, error) {
	refused := 0
	for end := time.Now().Add(2 * claimLimit); ; time.Sleep(25 * time.Millisecond) {
		w, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			return w, nil
		}
		if !errors.Is(err, fs.ErrExist) { // papka yopiq yoki .new hozir öçyapti: Windows ikkalasida ham "ruxsat yöq" deydi
			if refused++; refused == 20 {
				return nil, err
			}
			continue
		}
		if st, err := os.Stat(tmp); err == nil && time.Since(st.ModTime()) > claimLimit {
			_ = os.Remove(tmp)
		}
		if time.Now().After(end) {
			return nil, err
		}
	}
}

// Seal - sirni şifrlaydi; böş matn böşligiça qoladi. name - sozlama nomi: şifrni boşqa maydonga köçirib bölmaydi.
func (v *Vault) Seal(name, plain string) string {
	if plain == "" {
		return ""
	}
	a := v.keys[v.id]
	n := make([]byte, a.NonceSize())
	rand.Read(n)
	return prefix + v.id + ":" + base64.StdEncoding.EncodeToString(a.Seal(n, n, []byte(plain), []byte(name)))
}

// Unseal - şifrni oçadi. Şifrlanmagan matn - ErrBroken: oçiq yozilgan sir jimgina qabul qilinmaydi.
func (v *Vault) Unseal(name, sealed string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	rest, ok := strings.CutPrefix(sealed, prefix)
	id, data, ok2 := strings.Cut(rest, ":")
	if !ok || !ok2 {
		return "", ErrBroken
	}
	a := v.keys[id]
	if a == nil {
		return "", ErrOtherKey
	}
	b, err := base64.StdEncoding.DecodeString(data)
	n := a.NonceSize()
	if err != nil || len(b) < n {
		return "", ErrBroken
	}
	out, err := a.Open(nil, b[:n], b[n:], []byte(name))
	if err != nil {
		return "", ErrBroken
	}
	return string(out), nil
}
