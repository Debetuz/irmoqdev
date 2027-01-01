// Package launcher — IRMOQ Launcher (2026-09-18): 1C'dagi "Список
// информационных баз" (ma'lumotlar bazalari ro'yxati) tengdoshi. Bir nechta
// IRMOQ "bazasi" (sxema papkasi + saqlash backend'i + port) RO'YXATINI
// yuritadi, har birini alohida jarayon (`cmd/irmoqapi`) sifatida ishga
// tushiradi/to'xtatadi, va har biriga "Ishga tushirish" (runtime, 1C'dagi
// "Предприятие") va "Konfigurator" havolalarini beradi.
//
// Launcher o'zi HECH QANDAY biznes ma'lumot bilan ishlamaydi — faqat
// jarayonlarni boshqaradi. Veb-asosli (mavjud IRMOQ UI'lari bilan bir xil
// naqsh: go:embed, vanilla JS, Node/npm yo'q) — alohida GUI freymvork
// (Windows Forms/WPF/Fyne) ATAYLAB tanlanmadi: bu Pure Go/CGo yo'q qoidasini
// (AGENTS.md) buzmasdan, mavjud stackka mos keladi.
package launcher

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/internal/secfile"
)

// Base — ro'yxatdagi bitta "ma'lumotlar bazasi": sxema papkasi + saqlash
// backend'i + manzil. 1C'dagi bitta "информационная база" yozuviga mos.
type Base struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	SchemaDir string `json:"schema_dir"`
	Backend   string `json:"backend"` // "sqlite" | "postgres"
	DB        string `json:"db"`      // sqlite: fayl yo'li; postgres: DSN
	Addr      string `json:"addr"`    // masalan "127.0.0.1:8081"
	// Lang — interfeys tili (irmoqapi -lang): ru | uz-Latn | uz-Cyrl | en |
	// sxemadagi til paketi. Bo'sh — dasturning standarti (ruscha).
	Lang string `json:"lang,omitempty"`
	// LAN — lokal tarmoqqa ochish (B68): boshqa kompyuterlar brauzerdan kiradi (foydalanuvchilar majburiy).
	LAN       bool      `json:"lan,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Store — bazalar ro'yxatini disk faylida saqlaydigan, tranzaksiyasiz
// (bitta Launcher jarayoni, bitta foydalanuvchi — 1C launcher ham xuddi
// shunday) oddiy JSON ombor.
type Store struct {
	Path string
}

// DefaultConfigPath — standart joylashuv: foydalanuvchi profilida, loyiha
// papkasidan MUSTAQIL (Launcher — global vosita, bitta repo'ga bog'liq
// emas — xuddi 1C launcher'ning o'zi ham istalgan konfiguratsiya bilan
// ishlagani kabi).
func DefaultConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("launcher: foydalanuvchi papkasi topilmadi: %w", err)
	}
	return filepath.Join(home, ".irmoq", "launcher.json"), nil
}

func NewStore(path string) *Store { return &Store{Path: path} }

// Load — ro'yxatni o'qiydi. Fayl hali yo'q bo'lsa — bo'sh ro'yxat (xato
// emas): birinchi ishga tushirish holati.
func (s *Store) Load() ([]Base, error) {
	data, err := os.ReadFile(s.Path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("launcher: ro'yxat o'qilmadi (%s): %w", s.Path, err)
	}
	var bases []Base
	if err := json.Unmarshal(data, &bases); err != nil {
		return nil, fmt.Errorf("launcher: ro'yxat fayli buzilgan (%s): %w", s.Path, err)
	}
	return bases, nil
}

func (s *Store) save(bases []Base) error {
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return fmt.Errorf("launcher: papka yaratilmadi: %w", err)
	}
	data, err := json.MarshalIndent(bases, "", "  ")
	if err != nil {
		return fmt.Errorf("launcher: ro'yxat kodlanmadi: %w", err)
	}
	if err := secfile.WriteFile(s.Path, data); err != nil { // içida PostgreSQL paroli bölişi mumkin
		return fmt.Errorf("launcher: ro'yxat yozilmadi: %w", err)
	}
	return nil
}

// Add — yangi bazani ro'yxatga qo'shadi. Sxema papkasi HAQIQATAN mavjud
// bo'lishi tekshiriladi (fayl darajasida — metadata.LoadDir bilan to'liq
// validatsiya emas, chunki bu Launcher'ning ishi emas: `-check`/`irmoqapi`
// o'zi ishga tushganda buni qiladi va aniq xato beradi).
func (s *Store) Add(b Base) (Base, error) {
	b.Name = strings.TrimSpace(b.Name)
	if b.Name == "" {
		return Base{}, fmt.Errorf("nomi bo'sh bo'lishi mumkin emas")
	}
	if strings.TrimSpace(b.SchemaDir) == "" {
		return Base{}, fmt.Errorf("sxema papkasi ko'rsatilmagan")
	}
	if info, err := os.Stat(b.SchemaDir); err != nil || !info.IsDir() {
		return Base{}, fmt.Errorf("sxema papkasi topilmadi: %s", b.SchemaDir)
	}
	switch b.Backend {
	case "sqlite", "postgres":
	case "":
		b.Backend = "sqlite"
	default:
		return Base{}, fmt.Errorf("noma'lum backend %q (sqlite yoki postgres)", b.Backend)
	}
	if err := validLang(b.Lang); err != nil {
		return Base{}, err
	}
	if strings.TrimSpace(b.DB) == "" {
		return Base{}, fmt.Errorf("\"db\" ko'rsatilmagan (sqlite: fayl yo'li, postgres: DSN)")
	}
	if strings.TrimSpace(b.Addr) == "" {
		return Base{}, fmt.Errorf("manzil (\"addr\") ko'rsatilmagan (masalan 127.0.0.1:8081)")
	}

	bases, err := s.Load()
	if err != nil {
		return Base{}, err
	}
	for _, x := range bases {
		if strings.EqualFold(x.Name, b.Name) {
			return Base{}, fmt.Errorf("bu nom bilan baza allaqachon ro'yxatda bor: %s", b.Name)
		}
		if x.Addr == b.Addr {
			return Base{}, fmt.Errorf("bu manzil %q allaqachon %q bazasi tomonidan band", b.Addr, x.Name)
		}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Base{}, fmt.Errorf("id yaratilmadi: %w", err)
	}
	b.ID = id.String()
	b.CreatedAt = time.Now()
	bases = append(bases, b)
	if err := s.save(bases); err != nil {
		return Base{}, err
	}
	return b, nil
}

// Remove — ro'yxatdan olib tashlaydi (jarayonga tegmaydi — chaqiruvchi
// avval to'xtatishi kerak, qarang Manager.Stop).
func (s *Store) Remove(id string) error {
	bases, err := s.Load()
	if err != nil {
		return err
	}
	out := bases[:0]
	found := false
	for _, b := range bases {
		if b.ID == id {
			found = true
			continue
		}
		out = append(out, b)
	}
	if !found {
		return fmt.Errorf("baza topilmadi: %s", id)
	}
	return s.save(out)
}

func (s *Store) Get(id string) (Base, error) {
	bases, err := s.Load()
	if err != nil {
		return Base{}, err
	}
	for _, b := range bases {
		if b.ID == id {
			return b, nil
		}
	}
	return Base{}, fmt.Errorf("baza topilmadi: %s", id)
}

// Update ?" mavjud bazaning sozlamalarini tahrirlaydi.
func (s *Store) Update(id string, b Base) (Base, error) {
	b.Name = strings.TrimSpace(b.Name)
	if b.Name == "" {
		return Base{}, fmt.Errorf("nomi bo'sh bo'lishi mumkin emas")
	}
	if strings.TrimSpace(b.SchemaDir) == "" {
		return Base{}, fmt.Errorf("sxema papkasi ko'rsatilmagan")
	}
	if info, err := os.Stat(b.SchemaDir); err != nil || !info.IsDir() {
		return Base{}, fmt.Errorf("sxema papkasi topilmadi: %s", b.SchemaDir)
	}
	switch b.Backend {
	case "sqlite", "postgres":
	case "":
		b.Backend = "sqlite"
	default:
		return Base{}, fmt.Errorf("noma'lum backend %q (sqlite yoki postgres)", b.Backend)
	}
	if err := validLang(b.Lang); err != nil {
		return Base{}, err
	}
	if strings.TrimSpace(b.DB) == "" {
		return Base{}, fmt.Errorf("\"db\" ko'rsatilmagan (sqlite: fayl yo'li, postgres: DSN)")
	}
	if strings.TrimSpace(b.Addr) == "" {
		return Base{}, fmt.Errorf("manzil (\"addr\") ko'rsatilmagan (masalan 127.0.0.1:8081)")
	}

	bases, err := s.Load()
	if err != nil {
		return Base{}, err
	}
	idx := -1
	for i, x := range bases {
		if x.ID == id {
			idx = i
		} else {
			if strings.EqualFold(x.Name, b.Name) {
				return Base{}, fmt.Errorf("bu nom bilan boshqa baza allaqachon ro'yxatda bor: %s", b.Name)
			}
			if x.Addr == b.Addr {
				return Base{}, fmt.Errorf("bu manzil %q allaqachon %q bazasi tomonidan band", b.Addr, x.Name)
			}
		}
	}
	if idx == -1 {
		return Base{}, fmt.Errorf("baza topilmadi: %s", id)
	}

	// Eski created_at saqlanib qoladi
	b.ID = bases[idx].ID
	b.CreatedAt = bases[idx].CreatedAt
	bases[idx] = b

	if err := s.save(bases); err != nil {
		return Base{}, err
	}
	return b, nil
}

var langRe = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// validLang — bo'sh (standart) yoki til belgisi (ru, uz-Latn, kk...).
func validLang(l string) error {
	if l != "" && !langRe.MatchString(l) {
		return fmt.Errorf("noto'g'ri til belgisi %q (masalan ru, uz-Latn, uz-Cyrl, en)", l)
	}
	return nil
}
