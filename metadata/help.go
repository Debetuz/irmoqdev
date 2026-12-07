package metadata

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
)

// Foydalanuvchi qo'llanmasi (B80, 2026-12-07; OneBase "Пользовательская справка конфигурации" namunasi).
//
//	help/index.<til>.md               umumiy qo'llanma ("Система -> Справка")
//	help/<guruh>/<Obyekt>.<til>.md    obyekt va uning formasi uchun yordam ("?" tugmasi)
//
// Guruhlar: catalogs, documents, registers, info_registers, accounting_registers, reports, dashboards,
// processors, tasks, journals. Til: ru, uz-Cyrl, uz-Latn, en (va boshqa BCP-47 belgilari). Matn - Markdown,
// interfeys uni HTMLsiz chizadi (sarlavha, ro'yxat, qalin, kod, havola). Yordam fayllari sxema versiyasiga
// kirmaydi (matnni tuzatish bazani yangilashni talab qilmaydi) va xatosi dasturni to'xtatmaydi - faqat
// ogohlantirish (HelpWarnings): yangilangan sxemada eski yordam fayli qolib ketishi mumkin.

// HelpText - til -> Markdown matn.
type HelpText map[string]string

// HelpIndexKey - umumiy qo'llanma kaliti reg.Help ichida.
const HelpIndexKey = "index"

// HelpMaxSize - bitta yordam faylining eng katta hajmi.
const HelpMaxSize = 256 << 10

// HelpGroups - yordam yozilishi mumkin bo'lgan obyekt guruhlari (API va rollar bilan bir xil nomlar).
var HelpGroups = []string{"catalogs", "documents", "registers", "info_registers", "accounting_registers", "reports",
	"dashboards", "processors", "tasks", "journals"}

var helpLangRe = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z]{2,4})?$`)

// HelpObjectName - guruhdagi obyektning sxemadagi aniq nomi (katta-kichik harf farqlanmaydi).
func (r *SchemaRegistry) HelpObjectName(group, name string) (string, bool) {
	var names []string
	switch group {
	case "catalogs":
		names = keys(r.Catalogs)
	case "documents":
		names = keys(r.Documents)
	case "registers":
		names = keys(r.Registers)
	case "info_registers":
		names = keys(r.InformationRegisters)
	case "accounting_registers":
		names = keys(r.AccountingRegisters)
	case "reports":
		names = keys(r.Reports)
	case "dashboards":
		names = keys(r.Dashboards)
	case "processors":
		names = keys(r.Processors)
	case "tasks":
		names = keys(r.Tasks)
	case "journals":
		names = keys(r.Journals)
	default:
		return "", false
	}
	for _, n := range names {
		if strings.EqualFold(n, name) {
			return n, true
		}
	}
	return "", false
}

func keys[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// HelpFor - matn tanlangan tilda: til -> en -> ru -> mavjud birinchisi (alifbo tartibida). Bo'sh - yo'q.
func (h HelpText) For(lang string) (string, string) {
	if t, ok := h[lang]; ok {
		return lang, t
	}
	for _, l := range []string{"en", "ru"} {
		if t, ok := h[l]; ok {
			return l, t
		}
	}
	langs := h.Langs()
	if len(langs) == 0 {
		return "", ""
	}
	return langs[0], h[langs[0]]
}

// Langs - mavjud tillar (alifbo tartibida).
func (h HelpText) Langs() []string {
	out := keys(h)
	sort.Strings(out)
	return out
}

// HelpPath - yordam faylining sxema ildiziga nisbatan yo'li (Konfigurator yozadi).
func HelpPath(key, lang string) string {
	if key == HelpIndexKey {
		return "help/index." + lang + ".md"
	}
	return "help/" + key + "." + lang + ".md"
}

// ValidHelpLang - til belgisi.
func ValidHelpLang(lang string) bool { return helpLangRe.MatchString(lang) }

// collectHelp - `help/` papkasini o'qiydi. Xato (fayl o'qilmadi) emas, noto'g'ri nom va noma'lum obyekt -
// ogohlantirish.
func collectHelp(fsys fs.FS, root string, reg *SchemaRegistry) (map[string]HelpText, []string) {
	dir := path.Join(root, "help")
	out := map[string]HelpText{}
	var warns []string
	add := func(key, lang, text string) {
		if out[key] == nil {
			out[key] = HelpText{}
		}
		out[key][lang] = text
	}
	split := func(file string) (base, lang string, ok bool) {
		if strings.ToLower(path.Ext(file)) != ".md" {
			return "", "", false
		}
		stem := strings.TrimSuffix(file, path.Ext(file))
		i := strings.LastIndex(stem, ".")
		if i <= 0 {
			return "", "", false
		}
		return stem[:i], stem[i+1:], ValidHelpLang(stem[i+1:])
	}
	read := func(rel string) (string, bool) {
		data, err := fs.ReadFile(fsys, path.Join(dir, rel))
		if err != nil {
			warns = append(warns, fmt.Sprintf("help/%s: %v", rel, err))
			return "", false
		}
		if len(data) > HelpMaxSize {
			warns = append(warns, fmt.Sprintf("help/%s: fayl juda katta (%d bayt, chegara %d)", rel, len(data), HelpMaxSize))
			return "", false
		}
		return strings.TrimPrefix(string(data), "\ufeff"), true
	}
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			warns = append(warns, "help: "+err.Error())
		}
		return nil, warns
	}
	for _, e := range entries {
		if !e.IsDir() {
			base, lang, ok := split(e.Name())
			if !ok || base != HelpIndexKey {
				warns = append(warns, fmt.Sprintf("help/%s: kutilgan nom index.<til>.md (masalan index.ru.md)", e.Name()))
				continue
			}
			if text, ok := read(e.Name()); ok {
				add(HelpIndexKey, lang, text)
			}
			continue
		}
		group := e.Name()
		known := false
		for _, g := range HelpGroups {
			known = known || g == group
		}
		if !known {
			warns = append(warns, fmt.Sprintf("help/%s: noma'lum guruh (%s)", group, strings.Join(HelpGroups, ", ")))
			continue
		}
		files, err := fs.ReadDir(fsys, path.Join(dir, group))
		if err != nil {
			warns = append(warns, fmt.Sprintf("help/%s: %v", group, err))
			continue
		}
		for _, f := range files {
			if f.IsDir() {
				continue
			}
			base, lang, ok := split(f.Name())
			if !ok {
				warns = append(warns, fmt.Sprintf("help/%s/%s: kutilgan nom <Obyekt>.<til>.md (masalan Sale.ru.md)", group, f.Name()))
				continue
			}
			name, ok := reg.HelpObjectName(group, base)
			if !ok {
				warns = append(warns, fmt.Sprintf("help/%s/%s: sxemada %s.%s yo'q", group, f.Name(), group, base))
				continue
			}
			if text, ok := read(group + "/" + f.Name()); ok {
				add(group+"/"+name, lang, text)
			}
		}
	}
	if len(out) == 0 {
		return nil, warns
	}
	return out, warns
}
