package secfile

import (
	"errors"
	"io/fs"
	"log"
	"strings"

	"golang.org/x/sys/windows"
)

// protect - tmp fayliga ruxsat qöyadi: model yopiq bölsa uniki, aks holda jarayon xizmatning öz hisobida işlasa - Restrict.
func protect(tmp, model string) {
	dacl, err := ownDACL(model)
	switch {
	case err != nil:
	case dacl != nil:
		err = setDACL(tmp, dacl)
	default:
		var me *windows.SID
		if me, err = currentUser(); err == nil && strings.HasPrefix(me.String(), serviceSIDs) {
			err = Restrict(tmp, me)
		}
	}
	if err != nil { // masalan FAT disk yoki tarmoqdagi zaxira papkasi: ruxsat tuşunçasi yöq, saqlaş töxtamasin
		log.Printf("DIQQAT: %s boşqa hisoblardan yopilmadi: %v", tmp, err)
	}
}

// serviceSIDs - xizmat hisoblari (NT SERVICE\<nom>) SID'larining boşi.
const serviceSIDs = "S-1-5-80-"

// Restrict - faylni papka ruxsatlaridan uzadi: töliq huquq tizim va administratorlarda, özgartiriş huquqi berilgan hisoblarda.
func Restrict(path string, accounts ...*windows.SID) error {
	entry := func(sid *windows.SID, mask windows.ACCESS_MASK) windows.EXPLICIT_ACCESS {
		return windows.EXPLICIT_ACCESS{AccessPermissions: mask, AccessMode: windows.GRANT_ACCESS, Trustee: windows.TRUSTEE{
			TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeValue: windows.TrusteeValueFromSID(sid)}}
	}
	var list []windows.EXPLICIT_ACCESS
	for _, t := range []windows.WELL_KNOWN_SID_TYPE{windows.WinLocalSystemSid, windows.WinBuiltinAdministratorsSid} {
		sid, err := windows.CreateWellKnownSid(t)
		if err != nil {
			return err
		}
		list = append(list, entry(sid, windows.GENERIC_ALL))
	}
	for _, sid := range accounts {
		list = append(list, entry(sid, windows.GENERIC_READ|windows.GENERIC_WRITE|windows.DELETE))
	}
	dacl, err := windows.ACLFromEntries(list, nil)
	if err != nil {
		return err
	}
	return setDACL(path, dacl)
}

// Inherit - Restrict ni bekor qiladi: faylda yana papka ruxsatlari işlaydi.
func Inherit(path string) error {
	sd, err := windows.SecurityDescriptorFromString("D:") // böş röyxat: faqat papkadan oladigani qoladi
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.UNPROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

func setDACL(path string, dacl *windows.ACL) error {
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

// ownDACL - faylning öz (papkadan olinmaydigan) ruxsatlari. nil - fayl yöq yoki ruxsatlari papkaniki.
func ownDACL(path string) (*windows.ACL, error) {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	control, _, err := sd.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		return nil, err
	}
	dacl, _, err := sd.DACL()
	return dacl, err
}

func currentUser() (*windows.SID, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return u.User.Sid, nil
}
