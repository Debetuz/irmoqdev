package api

import (
	"context"
	"net/http"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/storage"
)

// Oldingi sanadagi minus haqida ogohlantiriş (0.59). `non_negative` faqat joriy qoldiqni tekşiradi: 10:00 dagi çiqim 15:00
// dagi kirimdan oldin tursa ham ötadi va bu keyin, qayta ötkazişda (`late`) bilinardi. Endi hujjat ötadi, lekin javobda
// `warnings` bor (storage.PastShortages). Matnni interfeys tuzadi, huquq filtri - xatolardagidek (errinfo.go).

const (
	warnPastShortage = "past_shortage" // hujjatning öz sanasida qoldiq yetmagan
	warnPastNegative = "past_negative" // tahrir yoki bekor qiliş kirimni olib qöydi: `at` dan boşlab qoldiq minusda (O31)
)

// docWarning - ötkazilgan hujjat haqida ogohlantiriş: xato javobidagi `code` va `info` şaklida, texnik matnsiz.
type docWarning struct {
	Code string     `json:"code"`
	Info *errorInfo `json:"info"`
}

type pastCheckKey struct{}

// withPastCheck - postStoredCtx'dan ogohlantiriş söraydi; topilganlar qaytgan röyxatga yig'iladi. Çaqirilmagan yöllar
// (bazalar almaşuvi, 1C'dan yuklaş) tekşirmaydi: u yerda ogohlantirişni öqiydigan odam yöq.
func withPastCheck(ctx context.Context) (context.Context, *[]*storage.ShortageError) {
	found := new([]*storage.ShortageError)
	return context.WithValue(ctx, pastCheckKey{}, found), found
}

func pastCheckOf(ctx context.Context) *[]*storage.ShortageError {
	found, _ := ctx.Value(pastCheckKey{}).(*[]*storage.ShortageError)
	return found
}

// withUnpostPast - bekor qiliş uçun şuning özi; amal ötmasa röyxat böş qoladi.
func withUnpostPast(ctx context.Context) (context.Context, *[]*storage.ShortageError) {
	found := new([]*storage.ShortageError)
	return document.WithPastCheck(ctx, func(list []*storage.ShortageError) { *found = list }), found
}

// writeUnposted - bekor qiliş va öçirişga belgilaş javobi: aytadigan narsa bölmasa avvalgidek 204.
func (s *Server) writeUnposted(w http.ResponseWriter, r *http.Request, past []*storage.ShortageError) {
	if warns := s.pastWarnings(r.Context(), past); len(warns) > 0 {
		writeJSON(w, http.StatusOK, map[string]any{"warnings": warns})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// pastWarnings - foydalanuvçi köra oladigan maʼlumot. Yaşirinlari (har kod uçun) bitta umumiy ogohlantirişga yig'iladi: nomi
// ham, soni ham oçilmaydi.
func (s *Server) pastWarnings(ctx context.Context, found []*storage.ShortageError) []docWarning {
	var out []docWarning
	p, _ := ctx.Value(principalKey{}).(*principal)
	reg, hidden := s.reg(), map[string]bool{}
	for _, se := range found {
		code := warnPastShortage
		if !se.At.IsZero() {
			code = warnPastNegative
		}
		info := &errorInfo{}
		if s.shortageInfo(p, reg, se, info); info.Shortage == nil {
			hidden[code] = true
			continue
		}
		out = append(out, docWarning{Code: code, Info: info})
	}
	for _, code := range []string{warnPastShortage, warnPastNegative} {
		if hidden[code] {
			out = append(out, docWarning{Code: code, Info: &errorInfo{Restricted: true}})
		}
	}
	return out
}
