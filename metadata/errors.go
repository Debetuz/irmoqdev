package metadata

import (
	"fmt"
	"sort"
	"strings"
)

// SchemaError — sxemadagi bitta aniq muammo. Manzil (File + Path) har doim
// to'ldiriladi: fail-fast xabari foydalanuvchiga qayerni tuzatishni aytishi shart.
type SchemaError struct {
	File string // "registers/stock.yaml"
	Path string // "dimensions[1].ref"
	Msg  string

	// Code, Args - köp uçraydigan xatolarning barqaror kodi va qiymatlari: Konfigurator ularni foydalanuvçi tilida aytadi
	// (`cfg.note_se_<kod>`, O156). Böş - faqat Msg.
	Code string
	Args map[string]any
}

func (e SchemaError) Error() string {
	switch {
	case e.File != "" && e.Path != "":
		return fmt.Sprintf("%s: %s: %s", e.File, e.Path, e.Msg)
	case e.File != "":
		return fmt.Sprintf("%s: %s", e.File, e.Msg)
	case e.Path != "":
		return fmt.Sprintf("%s: %s", e.Path, e.Msg)
	default:
		return e.Msg
	}
}

// SchemaErrors — yig'ilgan xatolar to'plami.
//
// Bitta-bitta yiqilish o'rniga barcha xatolar yig'ib, bir marta chiqariladi:
// AI Configurator yoki odam sxemani bir yurishda to'liq tuzata olsin.
type SchemaErrors []SchemaError

func (es SchemaErrors) Error() string {
	if len(es) == 0 {
		return "metadata: xatosiz"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "metadata: sxemada %d ta xato:", len(es))
	for _, e := range es {
		b.WriteString("\n  - ")
		b.WriteString(e.Error())
	}
	return b.String()
}

// ErrorsOrNil — bo'sh to'plam uchun nil qaytaradi (typed-nil tuzog'idan qochish).
func (es SchemaErrors) ErrorsOrNil() error {
	if len(es) == 0 {
		return nil
	}
	return es
}

// errorList — yuklash davomida xatolarni yig'uvchi ichki yordamchi.
type errorList struct {
	file string
	errs *SchemaErrors
	need *PlatformNeed // ixtiyoriy: işlatilgan kalitlar versiyasi (platformneed.go)
}

func (l errorList) addf(path, format string, args ...any) {
	*l.errs = append(*l.errs, SchemaError{
		File: l.file,
		Path: path,
		Msg:  fmt.Sprintf(format, args...),
	})
}

// addc - addf + kod (SchemaError.Code). args: nom, qiymat, nom, qiymat ...
func (l errorList) addc(path, code string, args []any, format string, a ...any) {
	l.addf(path, format, a...)
	e := &(*l.errs)[len(*l.errs)-1]
	e.Code, e.Args = code, map[string]any{}
	for i := 0; i+1 < len(args); i += 2 {
		e.Args[args[i].(string)] = args[i+1]
	}
}

func (l errorList) withFile(file string) errorList {
	return errorList{file: file, errs: l.errs, need: l.need}
}

// sortErrors — xato ro'yxatini deterministik tartibga soladi (fayl, keyin path).
func sortErrors(es SchemaErrors) SchemaErrors {
	sort.SliceStable(es, func(i, j int) bool {
		if es[i].File != es[j].File {
			return es[i].File < es[j].File
		}
		return es[i].Path < es[j].Path
	})
	return es
}
