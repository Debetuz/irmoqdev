package api

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/internal/printdoc"
)

// scriptPrint — işlov skriptida `print.pdf(obyekt, id, shakl[, til])` (0.30): GET .../print.pdf bilan AYNAN bir xil yo'l
// (bosma shakl maketi, skripti, til, joriy foydalanuvchining yashirin maydonlari), faqat natija skriptga fayl bo'lib
// qaytadi (masalan, `telegram.send(..., {file: f})`). Qator çeklovi bu yerda qo'llanmaydi: yozuv id'sini
// skript tanlaydi (`query` esa foydalanuvçi doirasida öqiydi, rls_script.go), yashirin maydonlar olib tashlanadi.
func (s *Server) scriptPrint(ctx context.Context) businesslogic.PrintRenderer {
	return &printRenderer{s: s, ctx: ctx}
}

type printRenderer struct {
	s   *Server
	ctx context.Context
}

// scriptPDFMax — bitta PDF chegarasi (xotira va Telegram 50 MB çegarasidan ancha past).
const scriptPDFMax = 20 << 20

func (p *printRenderer) PDF(object, id, form, lang string) (string, []byte, error) {
	q := url.Values{"form": {form}}
	if lang != "" {
		q.Set("lang", lang)
	}
	kind := "document"
	if name, ok := strings.CutPrefix(object, "Catalog."); ok {
		kind, object = "catalog", name
	}
	r, err := http.NewRequestWithContext(p.ctx, http.MethodGet, "/?"+q.Encode(), nil)
	if err != nil {
		return "", nil, err
	}
	o, err := p.s.printOwner(kind, strings.TrimPrefix(object, "Document."))
	if err != nil {
		return "", nil, err
	}
	pf, err := findPrintForm(o, form, layoutForm)
	if err != nil {
		return "", nil, err
	}
	src, err := p.s.readPrintSource(r, o, id)
	if err != nil {
		return "", nil, err
	}
	maskMap(src.fields, src.hidden)
	sheet, name, err := p.s.buildSheet(r, src, pf, p.s.printLang(r))
	if err != nil {
		return "", nil, err
	}
	var buf bytes.Buffer
	if err := printdoc.PDF(sheet, &buf); err != nil {
		return "", nil, err
	}
	if buf.Len() > scriptPDFMax {
		return "", nil, fmt.Errorf("PDF juda katta (%d bayt)", buf.Len())
	}
	return name + ".pdf", buf.Bytes(), nil
}
