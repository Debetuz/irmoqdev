package pack

import (
	"bytes"
	"fmt"
	"io/fs"

	"github.com/tc-hib/winres"
	winver "github.com/tc-hib/winres/version"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Windows resurslari (B48c): qadoqlangan dastur Explorer'da va "Свойства" oynasida o'z nomi, ishlab
// chiqaruvchisi, versiyasi va belgisi bilan ko'rinadi (irmoq.exe niki emas). Tashqi dastur yoki C
// kompilyatori kerak emas: .rsrc bo'limi Go'da qayta yoziladi (github.com/tc-hib/winres, 0BSD).
// Manba dastur raqamli imzolangan bo'lsa imzo olib tashlanadi (qadoqdan keyin qayta imzolash kerak).

// appTitle - dastur nomi (ru -> en -> birinchi sinonim), nashr bilan.
func appTitle(a *metadata.AppDef) string {
	pick := func(ls metadata.LocalizedString) string {
		for _, l := range []string{"ru", "en", "uz-Latn", "uz-Cyrl"} {
			if v := ls[l]; v != "" {
				return v
			}
		}
		for _, v := range ls {
			return v
		}
		return ""
	}
	t := pick(a.Synonyms)
	if e := pick(a.Edition); e != "" && t != "" {
		t += " (" + e + ")"
	}
	return t
}

// applyResources - base (PE) ga belgi va versiya ma'lumotini yozadi; PE bo'lmasa o'zgarishsiz qaytaradi.
func applyResources(base []byte, reg *metadata.SchemaRegistry, src fs.FS, outName string) ([]byte, error) {
	a := reg.App
	if a == nil || len(base) < 2 || base[0] != 'M' || base[1] != 'Z' {
		return base, nil
	}
	rs, err := winres.LoadFromEXE(bytes.NewReader(base))
	if err != nil {
		rs = &winres.ResourceSet{}
	}
	if a.ExeIcon != "" {
		data, err := fs.ReadFile(src, a.ExeIcon)
		if err != nil {
			return nil, fmt.Errorf("pack: exe_icon %s o'qilmadi: %w", a.ExeIcon, err)
		}
		ico, err := winres.LoadICO(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("pack: exe_icon %s - .ico fayl emas: %w", a.ExeIcon, err)
		}
		if err := rs.SetIcon(winres.Name("APP"), ico); err != nil {
			return nil, err
		}
	}
	ver := a.Version
	if ver == "" {
		ver = "1.0.0"
	}
	title := appTitle(a)
	vi := winver.Info{}
	vi.SetFileVersion(ver)
	vi.SetProductVersion(ver)
	for k, v := range map[string]string{
		winver.ProductName: title, winver.FileDescription: title, winver.CompanyName: a.Vendor,
		winver.LegalCopyright: a.Copyright, winver.OriginalFilename: outName, winver.InternalName: outName,
		winver.Comments: "IRMOQ platformasida (irmoq pack)",
	} {
		if v != "" {
			if err := vi.Set(winver.LangNeutral, k, v); err != nil {
				return nil, err
			}
		}
	}
	rs.SetVersionInfo(vi)
	var out bytes.Buffer
	if err := rs.WriteToEXE(&out, bytes.NewReader(base), winres.WithAuthenticode(winres.RemoveSignature)); err != nil {
		return nil, fmt.Errorf("pack: Windows resurslari yozilmadi: %w", err)
	}
	return out.Bytes(), nil
}
