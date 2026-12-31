package businesslogic

import (
	"fmt"
	"strings"

	"github.com/d5/tengo/v2"
)

// PrintRenderer — skriptda `print.pdf(...)` (0.30): hujjat yoki maʼlumotnomaning maketli bosma shaklini serverda PDF qiladi.
// Amalga oshirish api paketida (bosma shakl, til, yashirin maydonlar o'sha yerda); businesslogic uni bilmaydi.
// object - "Document.X" yoki "Catalog.X".
type PrintRenderer interface {
	PDF(object, id, form, lang string) (name string, data []byte, err error)
}

// newPrintGlobal — `print.pdf("Document.Sale", id, "Invoice"[, "uz-Latn"])` -> {name, bytes, mime, size}.
// Natija `telegram.send(..., {file: f})` va `ai.extract(f, ...)` qabul qiladigan fayl shaklida.
func newPrintGlobal(r PrintRenderer) tengo.Object {
	pdf := &tengo.UserFunction{Name: "pdf", Value: func(args ...tengo.Object) (tengo.Object, error) {
		if r == nil {
			return nil, fmt.Errorf("print.pdf: bu kontekstda bosma shakl yo'q")
		}
		if len(args) < 3 || len(args) > 4 {
			return nil, fmt.Errorf("print.pdf(obyekt, id, shakl[, til]) — 3 yoki 4 argument")
		}
		strs := make([]string, len(args))
		for i, a := range args {
			s, ok := tengo.ToString(a)
			if !ok || a == tengo.UndefinedValue {
				return nil, fmt.Errorf("print.pdf: %d-argument matn bo'lishi kerak", i+1)
			}
			strs[i] = strings.TrimSpace(s)
		}
		obj := strs[0]
		if kind, _, ok := strings.Cut(obj, "."); !ok {
			obj = "Document." + obj
		} else if kind != "Document" && kind != "Catalog" {
			return nil, fmt.Errorf("print.pdf: faqat hujjat yoki maʼlumotnoma bosma shakli (\"Document.X\", \"Catalog.X\"), berilgani: %q", strs[0])
		}
		lang := ""
		if len(strs) == 4 {
			lang = strs[3]
		}
		name, data, err := r.PDF(obj, strs[1], strs[2], lang)
		if err != nil {
			return nil, fmt.Errorf("print.pdf: %w", err)
		}
		return &tengo.ImmutableMap{Value: map[string]tengo.Object{
			"name":  &tengo.String{Value: name},
			"bytes": &tengo.Bytes{Value: data},
			"mime":  &tengo.String{Value: "application/pdf"},
			"size":  &tengo.Int{Value: int64(len(data))},
		}}, nil
	}}
	return &tengo.ImmutableMap{Value: map[string]tengo.Object{"pdf": pdf}}
}
