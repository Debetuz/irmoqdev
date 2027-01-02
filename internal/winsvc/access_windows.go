package winsvc

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/Debetuz/irmoqdev/internal/secfile"
	"github.com/Debetuz/irmoqdev/internal/vault"
)

// serviceAccount - xizmatning öz hisobi: Windows uni xizmat bilan birga yaratadi, paroli yöq, huquqi faqat berilgan papkalarda.
func serviceAccount(name string) string { return `NT SERVICE\` + name }

func accountSID(account string) (*windows.SID, error) {
	sid, _, _, err := windows.LookupSID("", account)
	if err != nil {
		return nil, fmt.Errorf("%s hisobi topilmadi: %w", account, err)
	}
	return sid, nil
}

// openAccess - papkalarga yoziş huquqini beradi (içidagi hamma faylga ötadi), maxfiy fayllarni esa boşqalardan yopadi.
func openAccess(sid *windows.SID, dirs, secrets []string) error {
	for _, d := range dirs {
		if err := changeDirAccess(d, sid, windows.GRANT_ACCESS); err != nil {
			return fmt.Errorf("%s papkasiga ruxsat berilmadi: %w", d, err)
		}
	}
	for _, f := range secrets {
		if err := secfile.Allow(f, sid); err != nil {
			return fmt.Errorf("%s himoyalanmadi: %w", f, err)
		}
	}
	return nil
}

// closeAccess - openAccess ni qaytaradi: xizmat öçirilgaç dastur oddiy foydalanuvçida yana işlaşi uçun.
func closeAccess(sid *windows.SID, dirs, secrets []string) error {
	var errs []error
	for _, d := range dirs {
		if err := changeDirAccess(d, sid, windows.REVOKE_ACCESS); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, fmt.Errorf("%s: %w", d, err))
		}
	}
	for _, f := range secrets {
		if err := secfile.Release(f, sid); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", f, err))
		}
	}
	return errors.Join(errs...)
}

// changeDirAccess - papkaning mavjud ruxsatlariga bitta hisobnikini qöşadi yoki olib taşlaydi; içidagi fayllarga Windows tarqatadi.
func changeDirAccess(dir string, sid *windows.SID, mode windows.ACCESS_MODE) error {
	sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	old, _, err := sd.DACL()
	if old == nil || errors.Is(err, windows.ERROR_OBJECT_NOT_FOUND) { // ruxsat röyxati yöq (masalan FAT disk): hammaga oçiq
		return nil
	}
	if err != nil {
		return err
	}
	dacl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.GENERIC_READ | windows.GENERIC_WRITE | windows.GENERIC_EXECUTE | windows.DELETE,
		AccessMode:        mode,
		Inheritance:       windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT,
		Trustee: windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(sid)},
	}}, old)
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

// writeDSN - ulaniş satri faylini yozadi. Fayl avval yopiladi, keyin töldiriladi: parol oçiq holda bir lahza ham turmaydi.
func writeDSN(path, dsn string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err = secfile.Restrict(path); err == nil {
		_, err = f.WriteString(dsn)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("ulaniş satri fayli yozilmadi: %w", err)
	}
	return nil
}

// giveKey - örnatayotgan foydalanuvçining sirlar kalitini xizmatga ham yozadi: u şifrlagan telefon paroli va SI kaliti xizmatda ham
// oçiladi. Kalit yöq bölsa heç narsa qilinmaydi; yozilmasa xizmat baribir işlaydi, sirlar qayta kiritiladi.
func giveKey(in Installation, accounts []*windows.SID) {
	user, err := vault.DefaultFile()
	done := false
	if err == nil {
		done, err = vault.Share(vault.File{Path: user}, vault.File{Path: keyFile(in.Exe, in.Name),
			Guard: func(p string) error { return secfile.Restrict(p, accounts...) }})
	}
	if err != nil {
		fmt.Printf("DIQQAT: sirlar kaliti xizmatga ötmadi, telefon roboti paroli va SI kalitini dasturda qayta kiriting: %v\n", err)
	} else if done {
		fmt.Printf("sirlar kaliti xizmatga ham berildi: %s\n", keyFile(in.Exe, in.Name))
	}
}

// takeKey - giveKey ning teskarisi: xizmatda kiritilgan sirlar dastur oddiy oçilganda ham işlasin. Kalit ötmagunça fayl öçirilmaydi:
// undagi bitta kalit bu yerda oçilmasa ham (papka boşqa kompyuterdan köçirilgan) fayl qoladi, asl kompyuterda u kerak bölişi mumkin.
func takeKey(exe, name string) {
	file := keyFile(exe, name)
	user, err := vault.DefaultFile()
	if err == nil {
		_, err = vault.Share(vault.File{Path: file}, vault.File{Path: user})
	}
	locked := false
	if err == nil {
		if locked, err = vault.Locked(file); err == nil && !locked {
			err = os.Remove(file)
		}
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	}
	if locked {
		fmt.Printf("DIQQAT: faylda şu kompyuterda oçilmaydigan kalit bor, u öçirilmadi: %s\n", file)
	}
	if err != nil {
		fmt.Printf("DIQQAT: xizmatning sirlar kaliti qaytmadi (%s): %v\n", file, err)
	}
}

// installedArgs - örnatilgan xizmat buyruq satridan dastur yöli va argumentlari (RunArg va nomdan keyingilari).
func installedArgs(commandLine string) (exe string, args []string) {
	parts, err := windows.DecomposeCommandLine(commandLine)
	if err != nil || len(parts) < 3 || !strings.EqualFold(parts[1], RunArg) {
		return "", nil
	}
	return parts[0], parts[3:]
}
