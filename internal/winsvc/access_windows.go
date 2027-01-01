package winsvc

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/Debetuz/irmoqdev/internal/secfile"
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
func openAccess(sid *windows.SID, dirs []string) error {
	for _, d := range dirs {
		if err := changeDirAccess(d, sid, windows.GRANT_ACCESS); err != nil {
			return fmt.Errorf("%s papkasiga ruxsat berilmadi: %w", d, err)
		}
	}
	for _, f := range secretFiles(dirs) {
		if err := secfile.Restrict(f, sid); err != nil {
			return fmt.Errorf("%s himoyalanmadi: %w", f, err)
		}
	}
	return nil
}

// closeAccess - openAccess ni qaytaradi: xizmat öçirilgaç dastur oddiy foydalanuvçida yana işlaşi uçun.
func closeAccess(sid *windows.SID, dirs []string) error {
	var errs []error
	for _, d := range dirs {
		if err := changeDirAccess(d, sid, windows.REVOKE_ACCESS); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, fmt.Errorf("%s: %w", d, err))
		}
	}
	for _, f := range secretFiles(dirs) {
		if err := secfile.Inherit(f); err != nil {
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

// installedArgs - örnatilgan xizmat buyruq satridan dastur yöli va argumentlari (RunArg va nomdan keyingilari).
func installedArgs(commandLine string) (exe string, args []string) {
	parts, err := windows.DecomposeCommandLine(commandLine)
	if err != nil || len(parts) < 3 || !strings.EqualFold(parts[1], RunArg) {
		return "", nil
	}
	return parts[0], parts[3:]
}
