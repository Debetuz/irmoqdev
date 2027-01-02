// Package vault - bazadagi sirlarni (parol, API kaliti) şifrlaydi (O148). Şifr kaliti bazadan TAŞQARIDA turadi: baza nusxasini
// olgan odam sirlarni öqiy olmaydi, boşqa kompyuterda oçilgan nusxa esa telefonga javob bera olmaydi.
//
// Kalit qayerdan olinadi:
//   - IRMOQ_SECRET_KEY muhit özgaruvçisi (kamida 32 belgi) - bitta bazaga bir neçta server ulanganda hammasida bir xil;
//   - bölmasa foydalanuvçi papkasidagi IRMOQ/secret.key fayli, birinçi kerak bölganda tuziladi. Windows'da u DPAPI bilan şu
//     foydalanuvçiga bog'langan, boşqa tizimda huquqi 0600.
//
// Kalit yöqolsa sirlar tiklanmaydi - qayta kiritiladi. Boşqa maʼlumot şifrlanmaydi.
package vault

import (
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
	"strings"
	"time"
)

// EnvKey - kalitni beradigan muhit özgaruvçisi.
const EnvKey = "IRMOQ_SECRET_KEY"

const prefix = "enc:v1:"

var (
	// ErrOtherKey - sir boşqa kalit bilan şifrlangan (baza boşqa kompyuterdan köçirilgan).
	ErrOtherKey = errors.New("sir boşqa kompyuterda şifrlangan, uni qayta kiriting")
	// ErrBroken - şifrlangan matn buzilgan yoki boşqa maydondan köçirilgan.
	ErrBroken = errors.New("şifrlangan sir buzilgan, uni qayta kiriting")
)

// Vault - bitta kalit.
type Vault struct {
	id   string
	aead cipher.AEAD
}

// Open - kalitni oladi; file böş bölsa DefaultFile.
func Open(file string) (*Vault, error) {
	if v := os.Getenv(EnvKey); v != "" {
		if len(v) < 32 {
			return nil, fmt.Errorf("%s juda qisqa: kamida 32 belgi kerak", EnvKey)
		}
		k := sha256.Sum256([]byte(v))
		return fromKey(k[:])
	}
	if file == "" {
		var err error
		if file, err = DefaultFile(); err != nil {
			return nil, err
		}
	}
	key, err := loadKey(file)
	if errors.Is(err, fs.ErrNotExist) {
		if err = createKey(file); err == nil || errors.Is(err, fs.ErrExist) { // boşqa nusxa bir vaqtda tuzgan bölişi mumkin
			key, err = loadKey(file)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("sirlar kaliti (%s): %w", file, err)
	}
	return fromKey(key)
}

// DefaultFile - kalit faylining odatdagi joyi.
func DefaultFile() (string, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("sirlar kaliti uçun papka topilmadi (%s ni bering): %w", EnvKey, err)
	}
	return filepath.Join(d, "IRMOQ", "secret.key"), nil
}

func fromKey(key []byte) (*Vault, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	a, err := cipher.NewGCM(b)
	if err != nil {
		return nil, err
	}
	h := sha256.Sum256(append([]byte("irmoq-key-id:"), key...))
	return &Vault{id: hex.EncodeToString(h[:4]), aead: a}, nil
}

func loadKey(file string) ([]byte, error) {
	var last error
	if st, err := os.Stat(file); err == nil && runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 { // nusxadan oçiq huquq bilan tiklangan
		if err := os.Chmod(file, 0o600); err != nil {
			return nil, fmt.Errorf("kalit faylini boşqalar öqiy oladi: %w", err)
		}
	}
	for range 20 { // boşqa nusxa hozir yozayotgan bölsa kutiladi
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		if b, err = base64.StdEncoding.DecodeString(strings.TrimSpace(string(b))); err == nil {
			if b, err = unprotect(b); err == nil && len(b) == 32 {
				return b, nil
			}
		}
		if last = err; last == nil {
			last = errors.New("kalit uzunligi notöğri")
		}
		time.Sleep(25 * time.Millisecond)
	}
	return nil, fmt.Errorf("kalit fayli öqilmadi: %w", last)
}

func createKey(file string) error {
	key := make([]byte, 32)
	rand.Read(key)
	p, err := protect(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(base64.StdEncoding.EncodeToString(p))
	return errors.Join(err, f.Sync(), f.Close())
}

// Seal - sirni şifrlaydi; böş matn böşligiça qoladi. name - sozlama nomi: şifrni boşqa maydonga köçirib bölmaydi.
func (v *Vault) Seal(name, plain string) string {
	if plain == "" {
		return ""
	}
	n := make([]byte, v.aead.NonceSize())
	rand.Read(n)
	return prefix + v.id + ":" + base64.StdEncoding.EncodeToString(v.aead.Seal(n, n, []byte(plain), []byte(name)))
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
	if id != v.id {
		return "", ErrOtherKey
	}
	b, err := base64.StdEncoding.DecodeString(data)
	n := v.aead.NonceSize()
	if err != nil || len(b) < n {
		return "", ErrBroken
	}
	out, err := v.aead.Open(nil, b[:n], b[n:], []byte(name))
	if err != nil {
		return "", ErrBroken
	}
	return string(out), nil
}
