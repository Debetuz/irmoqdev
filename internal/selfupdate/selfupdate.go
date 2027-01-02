// Package selfupdate - dasturni o'zidan yangilash (B74 / B50e, 2026-12-07; OneBase `update --from`).
//
// Yangilanish = yangi .exe fayl + imzolangan manifest (`<fayl>.update.json`). Manifest ed25519 bilan imzolanadi;
// ishonchli kalitlar - platformaga o'rnatilgan (PlatformKeys) va konfiguratsiyaning `app.yaml` `update.public_keys`.
// Imzosiz, boshqa mahsulot uchun yoki eski versiyali fayl rad etiladi.
//
// Almashtirish: ishlayotgan fayl `<exe>.old` ga ko'chiriladi (Windows ishlayotgan .exe nomini o'zgartirishga
// ruxsat beradi), yangisi uning o'rniga qo'yiladi. Keyin eski nusxa "nazoratchi" (watchdog) sifatida ishga
// tushadi: eski jarayon chiqishini kutadi, yangi dasturni ishga tushiradi va uning HTTP manzili javob berishini
// kutadi; javob bermasa - yangisini to'xtatadi, eski faylni joyiga qaytaradi va eski dasturni ishga tushiradi.
// Natija `<exe>.update.log` ga yoziladi.
package selfupdate

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"debug/pe"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// PlatformKeys - IRMOQ relizlarini imzolovchi ochiq kalitlar (base64, 32 bayt). Kalit almashtirilganda yangisi
// qo'shiladi, eskisi bir necha reliz davomida qoladi (eski imzoli fayllar ham tekshirilsin).
var PlatformKeys = []string{
	"gesyDFAJ4bnuq6DGtYutlMSrlvhWDwM7XKOmVJvEj1Q=", // 21ac6c4d6850, 2026-12-07
}

// PlatformProduct - platformaning o'zi (irmoq.exe, irmoq-gui.exe) mahsulot nomi.
const PlatformProduct = "irmoq"

// Manifest - yangilanish tavsifi. Signature va URL imzoga kirmaydi (URL - faqat yuklab olish manzili, fayl
// baribir SHA256 bilan tekshiriladi).
type Manifest struct {
	Product   string `json:"product"`
	Version   string `json:"version"`
	Platform  string `json:"platform"`
	File      string `json:"file"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	SignedAt  string `json:"signed_at"`
	KeyID     string `json:"key_id"`
	Signature string `json:"signature,omitempty"`
	URL       string `json:"url,omitempty"`
}

func (m Manifest) payload() []byte {
	c := m
	c.Signature, c.URL = "", ""
	b, _ := json.Marshal(c)
	return b
}

// KeyID - ochiq kalitning qisqa belgisi (sha256 ning birinchi 6 bayti).
func KeyID(pub ed25519.PublicKey) string {
	h := sha256.Sum256(pub)
	return hex.EncodeToString(h[:6])
}

// ParsePublicKey - base64 ochiq kalit.
func ParsePublicKey(s string) (ed25519.PublicKey, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("ochiq kalit noto'g'ri (base64, %d bayt kutiladi)", ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(b), nil
}

// GenerateKey - yangi kalit juftligi: maxfiy kalit (base64 seed) va ochiq kalit (base64).
func GenerateKey() (privB64, pubB64 string, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	return base64.StdEncoding.EncodeToString(priv.Seed()), base64.StdEncoding.EncodeToString(pub), nil
}

// LoadPrivateKey - fayldan maxfiy kalit (base64 seed; `#` bilan boshlangan qatorlar - izoh).
func LoadPrivateKey(path string) (ed25519.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		seed, err := base64.StdEncoding.DecodeString(line)
		if err != nil || len(seed) != ed25519.SeedSize {
			return nil, fmt.Errorf("%s: maxfiy kalit noto'g'ri", path)
		}
		return ed25519.NewKeyFromSeed(seed), nil
	}
	return nil, fmt.Errorf("%s: maxfiy kalit topilmadi", path)
}

// Sign - manifestni imzolaydi.
func Sign(priv ed25519.PrivateKey, m *Manifest) {
	m.KeyID = KeyID(priv.Public().(ed25519.PublicKey))
	if m.SignedAt == "" {
		m.SignedAt = time.Now().UTC().Format(time.RFC3339)
	}
	m.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(priv, m.payload()))
}

// VerifySignature - imzo berilgan kalitlardan biri bilan to'g'ri ekanini tekshiradi.
func (m Manifest) VerifySignature(keys []ed25519.PublicKey) error {
	if m.Signature == "" {
		return errors.New("yangilanish imzolanmagan (imzosiz fayl o'rnatilmaydi)")
	}
	sig, err := base64.StdEncoding.DecodeString(m.Signature)
	if err != nil {
		return errors.New("imzo buzilgan")
	}
	for _, k := range keys {
		if ed25519.Verify(k, m.payload(), sig) {
			return nil
		}
	}
	return fmt.Errorf("imzo ishonchli kalitlarning hech biriga mos emas (kalit %s)", m.KeyID)
}

// ParseManifest - JSON manifest.
func ParseManifest(data []byte) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("yangilanish tavsifi (update.json) o'qilmadi: %w", err)
	}
	if m.Product == "" || m.Version == "" || m.SHA256 == "" || m.Size <= 0 {
		return m, errors.New("yangilanish tavsifi to'liq emas (product, version, sha256, size)")
	}
	return m, nil
}

// HashFile - faylning SHA256 (hex) va hajmi.
func HashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// CompareVersions - nuqta bilan ajratilgan versiyalar ("1.1.0", "0.24.0.1"): -1, 0, 1. Yetishmagan qism - 0;
// son bo'lmagan qism matn sifatida solishtiriladi.
func CompareVersions(a, b string) int {
	as, bs := strings.Split(strings.TrimPrefix(a, "v"), "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < max(len(as), len(bs)); i++ {
		x, y := "0", "0"
		if i < len(as) {
			x = as[i]
		}
		if i < len(bs) {
			y = bs[i]
		}
		xi, e1 := strconv.Atoi(x)
		yi, e2 := strconv.Atoi(y)
		switch {
		case e1 == nil && e2 == nil:
			if xi != yi {
				if xi < yi {
					return -1
				}
				return 1
			}
		case x != y:
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// IsGUI - Windows .exe oynali (windowsgui) ekanini aniqlaydi; PE bo'lmasa false.
func IsGUI(path string) bool {
	f, err := pe.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	switch h := f.OptionalHeader.(type) {
	case *pe.OptionalHeader64:
		return h.Subsystem == pe.IMAGE_SUBSYSTEM_WINDOWS_GUI
	case *pe.OptionalHeader32:
		return h.Subsystem == pe.IMAGE_SUBSYSTEM_WINDOWS_GUI
	}
	return false
}

// Current - ishlayotgan dastur.
type Current struct {
	Exe      string // to'liq yo'l
	Product  string
	Version  string // mahsulot versiyasi (platformada - platforma versiyasi)
	Platform string
	Keys     []ed25519.PublicKey
}

// TrustedKeys - platforma kalitlari va qo'shimcha (konfiguratsiya) kalitlari; noto'g'rilari tashlanadi.
func TrustedKeys(extra ...string) []ed25519.PublicKey {
	var out []ed25519.PublicKey
	seen := map[string]bool{}
	for _, s := range append(append([]string{}, PlatformKeys...), extra...) {
		if k, err := ParsePublicKey(s); err == nil && !seen[string(k)] {
			seen[string(k)] = true
			out = append(out, k)
		}
	}
	return out
}

// Check - manifest shu dasturga mos va yangiroq ekanini tekshiradi (imzo, mahsulot, versiya).
func (c Current) Check(m Manifest) error {
	if err := m.VerifySignature(c.Keys); err != nil {
		return err
	}
	if !strings.EqualFold(m.Product, c.Product) {
		return fmt.Errorf("bu yangilanish boshqa dastur uchun (%s), joriy dastur - %s", m.Product, c.Product)
	}
	if !c.Newer(m) {
		return fmt.Errorf("yangilanish versiyasi (%s, platforma %s) joriydan yangi emas (%s, platforma %s)", m.Version, m.Platform, c.Version, c.Platform)
	}
	return nil
}

// Newer - manifest joriy dasturdan yangiroqmi: mahsulot versiyasi kattaroq yoki bir xil versiyada platforma yangiroq.
func (c Current) Newer(m Manifest) bool {
	switch CompareVersions(m.Version, c.Version) {
	case 1:
		return true
	case 0:
		return m.Platform != "" && c.Platform != "" && CompareVersions(m.Platform, c.Platform) > 0
	}
	return false
}

// Stage - yangi faylni tekshirib (hajm, SHA256, oynali/konsol turi) `<exe>.new` sifatida joyiga ko'chiradi.
func (c Current) Stage(m Manifest, newFile string) error {
	if err := c.Check(m); err != nil {
		return err
	}
	sum, size, err := HashFile(newFile)
	if err != nil {
		return err
	}
	if size != m.Size || !strings.EqualFold(sum, m.SHA256) {
		return errors.New("fayl yangilanish tavsifiga mos emas (hajm yoki SHA256 farq qiladi) - fayl buzilgan yoki boshqa")
	}
	if IsGUI(c.Exe) != IsGUI(newFile) {
		return errors.New("yangi fayl turi boshqa (oynali va konsol dastur almashtirilmaydi)")
	}
	staged := c.Exe + ".new"
	_ = os.Remove(staged)
	if err := copyFile(newFile, staged); err != nil {
		return fmt.Errorf("yangi faylni dastur papkasiga yozib bo'lmadi: %w", err)
	}
	if sum2, _, err := HashFile(staged); err != nil || sum2 != sum {
		_ = os.Remove(staged)
		return errors.New("yangi fayl nusxasi tekshiruvdan o'tmadi")
	}
	return nil
}

// Swap - `<exe>.new` ni ishga tushiriladigan qiladi: joriy fayl `<exe>.old` ga (avvalgi .old o'chiriladi).
func Swap(exe string) error {
	old := exe + ".old"
	if _, err := os.Stat(exe + ".new"); err != nil {
		return errors.New("tayyorlangan yangi fayl yo'q")
	}
	if err := patient(func() error { return os.Remove(old) }); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("eski nusxa (%s) o'chirilmadi: %w", filepath.Base(old), err)
	}
	if err := rename(exe, old); err != nil {
		return fmt.Errorf("joriy dasturni chetga surib bo'lmadi: %w", err)
	}
	if err := rename(exe+".new", exe); err != nil {
		_ = rename(old, exe)
		return fmt.Errorf("yangi faylni joyiga qo'yib bo'lmadi: %w", err)
	}
	return nil
}

// Rollback - `<exe>.old` ni joyiga qaytaradi (yangi fayl `<exe>.failed` bo'ladi).
func Rollback(exe string) error {
	if _, err := os.Stat(exe + ".old"); err != nil {
		return errors.New("eski nusxa yo'q")
	}
	_ = os.Remove(exe + ".failed")
	if err := rename(exe, exe+".failed"); err != nil && !os.IsNotExist(err) {
		return err
	}
	return rename(exe+".old", exe)
}

func rename(from, to string) error { return patient(func() error { return os.Rename(from, to) }) }

// patient - 5 soniyagaça qayta urinadi: antivirus hozir yozilgan .exe ni tekşirayotgan payt Windows uni almaştirişga bermaydi.
func patient(do func() error) (err error) {
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if err = do(); err == nil || os.IsNotExist(err) || runtime.GOOS != "windows" || time.Now().After(end) {
			return err
		}
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}

// ManifestFor - fayl uchun imzosiz manifest (hajm va SHA256 hisoblanadi).
func ManifestFor(path, product, ver, platform string) (Manifest, error) {
	sum, size, err := HashFile(path)
	if err != nil {
		return Manifest{}, err
	}
	return Manifest{Product: product, Version: ver, Platform: platform, File: filepath.Base(path), Size: size, SHA256: sum}, nil
}
