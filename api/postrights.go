package api

import (
	"fmt"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Ötkaziş huquqining bölaklari (0.59, metadata.ActionPostOnly va boşqalar). Ötkaziş, bekor qiliş va ötkazilganni
// özgartiriş marşrutda tekşiriladi (needFor), hujjat holati yoki sanasiga bog'liqlari - şu yerda:
//   - ötkazilgan hujjatni öçirişga belgilaş uni bekor qiladi: `unpost` kerak;
//   - sanasi bugundan oldingi hujjatni ötkaziş va özgartiriş: `backdate` kerak.
// Tizim bajaradigan ötkazişlar (umumiy qayta ötkaziş, almaşuv, reglament işi, işlov) tekşirilmaydi: ularning öz ruxsati bor.

// deniedError - foydalanuvçida hujjatning şu amaliga huquq yöq; interfeys sababni action böyiça aytadi (info.denied).
type deniedError struct {
	doc, action string
}

func (e *deniedError) Error() string {
	return fmt.Sprintf("%v: Document.%s uçun %q huquqi kerak", errForbidden, e.doc, e.action)
}

func (e *deniedError) Unwrap() error { return errForbidden }

// deniedAction - xabarda alohida aytiladigan amallar; qolganlari umumiy "ruxsat yöq".
func deniedAction(group, action string) string {
	if group == metadata.PermDocuments {
		switch action {
		case metadata.ActionPost, metadata.ActionUnpost, metadata.ActionEditPosted, metadata.ActionBackdate:
			return action
		}
	}
	return ""
}

// requireAction - amalga huquq bor va hujjat (fields) şu huquqning qator doirasida.
func (p *principal) requireAction(doc *metadata.DocumentDef, action string, fields map[string]any) error {
	if p.can(metadata.PermDocuments, doc.Name, action) && p.scope(metadata.PermDocuments, doc.Name, action).matches(fields) {
		return nil
	}
	return &deniedError{doc: doc.Name, action: action}
}

// requireBackdate - sanalardan biri bugundan oldin bölsa `backdate` kerak.
func (s *Server) requireBackdate(p *principal, doc *metadata.DocumentDef, fields map[string]any, dates ...time.Time) error {
	for _, d := range dates {
		if !d.IsZero() && beforeToday(d, s.now()) {
			return p.requireAction(doc, metadata.ActionBackdate, fields)
		}
	}
	return nil
}

// beforeToday - sana bugungi kundan oldin; soliştiriş isOperative bilan bir xil ("devor soati").
func beforeToday(d, now time.Time) bool {
	dy, dm, dd := d.UTC().Date() // bazada saqlanadigan kun: "+14:00" bilan kelgan "bugun" aslida keçagi kun bölişi mumkin
	ny, nm, nd := now.Date()
	return time.Date(dy, dm, dd, 0, 0, 0, 0, time.UTC).Before(time.Date(ny, nm, nd, 0, 0, 0, 0, time.UTC))
}

func docDateOf(fields map[string]any) time.Time {
	d, _ := fields[metadata.DocumentDateColumn].(time.Time)
	return d
}
