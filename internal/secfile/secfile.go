// Package secfile - maxfiy fayllar (parol xeşlari, 2FA va SSO kalitlari) ni yoziş.
//
// Windows'da 0o600 heç narsani çeklamaydi: fayl papka ruxsatlarini oladi. Xizmat öz hisobida (NT SERVICE\<nom>) işlaganda bunday fayl
// faqat tizim, administratorlar va xizmatga oçiladi (O161). Stol dasturida fayl papka ruxsatlari bilan qoladi: bir kompyuterda ikki
// Windows foydalanuvçisi bitta dasturni oçsa, ikkalasining jarayoni ham şu faylni öqişi kerak. Boşqalardan yopiş uçun dasturni
// xizmat qilib örnatiş yoki papkaga ruxsatni çeklaş kerak.
package secfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// WriteFile - faylni bir harakatda almaştiradi (vaqtinçalik fayl + rename): yoziş yarmida uzilsa eskisi butun qoladi. Ruxsatlari
// yopilgan fayl almaştirilganda ham yopiq qoladi.
func WriteFile(path string, data []byte) error { return WriteLike(path, path, data) }

// Check - fayl bor, lekin bu hisobga yopiq bölsa tuşunarli xato: xizmat uçun yopilgan bazani foydalanuvçi qölda oçgan.
func Check(path string) error {
	f, err := os.Open(path)
	if err == nil {
		return f.Close()
	}
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("foydalanuvçilar fayli bu Windows hisobiga yopiq, baza xizmat orqali oçiladi: xizmatni işga tuşiring (service start), brauzerdan kiring yoki xizmatni öçiring (service uninstall): %w", err)
	}
	return nil
}

// WriteLike - WriteFile, lekin ruxsatlar namunasi boşqa fayl (model): zaxira nusxasi asli kabi yopiq böladi.
func WriteLike(path, model string, data []byte) error {
	tmp := path + ".tmp"
	// Ruxsat maʼlumotdan OLDIN qöyiladi: fayl oçiq holda bir lahza ham turmasin. Eski .tmp qolgan bölsa uning ruxsatlari ham.
	if st, err := os.Lstat(tmp); err == nil && !st.IsDir() {
		_ = os.Remove(tmp)
	}
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	protect(tmp, model)
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}
