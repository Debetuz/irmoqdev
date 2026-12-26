package api

import (
	"context"

	"github.com/Debetuz/irmoqdev/storage"
)

// Orqa sanali çiqim haqida ogohlantiriş (0.59). `non_negative` faqat joriy qoldiqni tekşiradi: 10:00 dagi çiqim 15:00 dagi
// kirimdan oldin tursa ham ötadi va bu keyin, qayta ötkazişda (`late`) bilinardi. Endi hujjat ötadi, lekin javobda
// `warnings` bor (posting.Input.CheckPast). Matnni interfeys tuzadi, huquq filtri - xatolardagidek (errinfo.go).

const warnPastShortage = "past_shortage"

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

// pastWarnings - foydalanuvçi köra oladigan maʼlumot. Yaşirinlari bitta umumiy ogohlantirişga yig'iladi: nomi ham, soni
// ham oçilmaydi.
func (s *Server) pastWarnings(ctx context.Context, found []*storage.ShortageError) []docWarning {
	var out []docWarning
	p, _ := ctx.Value(principalKey{}).(*principal)
	reg, hidden := s.reg(), false
	for _, se := range found {
		info := &errorInfo{}
		if s.shortageInfo(p, reg, se, info); info.Shortage == nil {
			hidden = true
			continue
		}
		out = append(out, docWarning{Code: warnPastShortage, Info: info})
	}
	if hidden {
		out = append(out, docWarning{Code: warnPastShortage, Info: &errorInfo{Restricted: true}})
	}
	return out
}
