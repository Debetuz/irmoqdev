package vault

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// DPAPI: kalit fayli şu Windows foydalanuvçisidan boşqasiga foydasiz. machine - şu kompyuterdan taşqarida foydasiz (xizmat fayli).
func protect(b []byte, machine bool) ([]byte, error) {
	flags := uint32(windows.CRYPTPROTECT_UI_FORBIDDEN)
	if machine {
		flags |= windows.CRYPTPROTECT_LOCAL_MACHINE
	}
	return dpapi(b, true, flags)
}

func unprotect(b []byte) ([]byte, error) { return dpapi(b, false, windows.CRYPTPROTECT_UI_FORBIDDEN) }

func dpapi(b []byte, seal bool, flags uint32) ([]byte, error) {
	if len(b) == 0 {
		return nil, ErrBroken
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	var err error
	if seal {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, flags, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, flags, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte{}, unsafe.Slice(out.Data, out.Size)...), nil
}
