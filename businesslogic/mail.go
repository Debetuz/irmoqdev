package businesslogic

import (
	"fmt"
	"strings"
	"time"

	"github.com/d5/tengo/v2"

	"github.com/Debetuz/irmoqdev/internal/textenc"
)

// Kiruvçi poçta (2026-12-18): `mail.receive(quti[, {skip, max, max_size, mark_seen}])` - app.yaml mailboxes da e'lon
// qilingan qutidan xatlarni öqiydi. businesslogic tarmoqni va sozlamani bilmaydi: server, login va parolni chaqiruvçi
// (api) qöşadi. Xatlar serverdan öçirilmaydi - "yangi"ligini skript özi yuritadi (olinganlar identifikatorini hujjat
// yoki ma'lumotnomada saqlab, keyingi safar `skip` da beradi).

// MailOptions - mail.receive parametrlari.
type MailOptions struct {
	Skip     []string
	Max      int
	MaxSize  int64
	MarkSeen bool
}

// MailMessage - öqilgan xat.
type MailMessage struct {
	ID, MessageID, From, FromName string
	To                            []string
	Subject                       string
	Date                          time.Time // nol - sarlavhada sana yöq
	Text, HTML                    string
	Attachments                   []MailAttachment
}

// MailAttachment - xat ilovasi.
type MailAttachment struct {
	Name, ContentType string
	Data              []byte
}

// MailReader - poçta qutilarini öqiş (api tomonidan beriladi).
type MailReader interface {
	Mailboxes() []string
	Receive(name string, opts MailOptions) ([]MailMessage, error)
}

const mailMaxCalls = 10 // bitta skript ijrosida eng köp mail.receive çaqiruvi

func newMailGlobal(r MailReader) *tengo.ImmutableMap {
	calls := 0
	return &tengo.ImmutableMap{Value: map[string]tengo.Object{
		"receive": &tengo.UserFunction{Name: "receive", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) < 1 || len(args) > 2 {
				return nil, fmt.Errorf("mail.receive(quti[, {skip, max, max_size, mark_seen}]) 1-2 argument talab qiladi")
			}
			name, ok := args[0].(*tengo.String)
			if !ok || strings.TrimSpace(name.Value) == "" {
				return nil, fmt.Errorf("mail.receive: quti nomi matn bo'lishi kerak")
			}
			if r == nil {
				return nil, fmt.Errorf("mail.receive: bu skriptda pochta o'qish imkoni yo'q (faqat ishlov skriptlarida)")
			}
			box := ""
			for _, b := range r.Mailboxes() {
				if strings.EqualFold(b, name.Value) {
					box = b
				}
			}
			if box == "" {
				return nil, fmt.Errorf("mail.receive: %q qutisi app.yaml mailboxes da e'lon qilinmagan (bor: %s)", name.Value, strings.Join(r.Mailboxes(), ", "))
			}
			var opts MailOptions
			if len(args) == 2 {
				if err := mailOptions(args[1], &opts); err != nil {
					return nil, fmt.Errorf("mail.receive: %w", err)
				}
			}
			calls++
			if calls > mailMaxCalls {
				return nil, fmt.Errorf("mail.receive: bitta ishlovda %d tadan ortiq chaqiruv", mailMaxCalls)
			}
			msgs, err := r.Receive(box, opts)
			if err != nil {
				return nil, fmt.Errorf("mail.receive(%s): %w", box, err)
			}
			arr := make([]tengo.Object, 0, len(msgs))
			for _, m := range msgs {
				arr = append(arr, mailObject(m))
			}
			return &tengo.ImmutableArray{Value: arr}, nil
		}},
	}}
}

func mailOptions(o tengo.Object, opts *MailOptions) error {
	if o == tengo.UndefinedValue {
		return nil
	}
	var m map[string]tengo.Object
	switch v := o.(type) {
	case *tengo.Map:
		m = v.Value
	case *tengo.ImmutableMap:
		m = v.Value
	default:
		return fmt.Errorf("2-argument xarita bo'lishi kerak: {skip, max, max_size, mark_seen}")
	}
	for k, v := range m {
		switch k {
		case "skip":
			var items []tengo.Object
			switch a := v.(type) {
			case *tengo.Array:
				items = a.Value
			case *tengo.ImmutableArray:
				items = a.Value
			case *tengo.Undefined:
			default:
				return fmt.Errorf("skip - olingan xatlar identifikatorlari massivi bo'lishi kerak")
			}
			for _, it := range items {
				s, ok := tengo.ToString(it)
				if !ok {
					return fmt.Errorf("skip massivida matn bo'lmagan qiymat")
				}
				opts.Skip = append(opts.Skip, s)
			}
		case "max":
			n, ok := tengo.ToInt64(v)
			if !ok || n < 0 {
				return fmt.Errorf("max - musbat butun son bo'lishi kerak")
			}
			opts.Max = int(n)
		case "max_size":
			n, ok := tengo.ToInt64(v)
			if !ok || n < 0 {
				return fmt.Errorf("max_size - baytlarda musbat butun son bo'lishi kerak")
			}
			opts.MaxSize = n
		case "mark_seen":
			opts.MarkSeen = !v.IsFalsy()
		default:
			return fmt.Errorf("noma'lum parametr %q (skip, max, max_size, mark_seen)", k)
		}
	}
	return nil
}

func mailObject(m MailMessage) tengo.Object {
	to := make([]tengo.Object, 0, len(m.To))
	for _, a := range m.To {
		to = append(to, &tengo.String{Value: a})
	}
	atts := make([]tengo.Object, 0, len(m.Attachments))
	for _, a := range m.Attachments {
		text, enc := textenc.Auto(a.Data)
		atts = append(atts, &tengo.ImmutableMap{Value: map[string]tengo.Object{
			"name":         &tengo.String{Value: a.Name},
			"content_type": &tengo.String{Value: a.ContentType},
			"size":         &tengo.Int{Value: int64(len(a.Data))},
			"text":         &tengo.String{Value: text},
			"encoding":     &tengo.String{Value: enc},
			"bytes":        &tengo.Bytes{Value: a.Data},
		}})
	}
	var date tengo.Object = tengo.UndefinedValue
	if !m.Date.IsZero() {
		l := m.Date.Local() // "devor soati" (metadata.WallClock bilan bir xil yozuv)
		date = &tengo.String{Value: time.Date(l.Year(), l.Month(), l.Day(), l.Hour(), l.Minute(), l.Second(), 0, time.UTC).Format(time.RFC3339)}
	}
	return &tengo.ImmutableMap{Value: map[string]tengo.Object{
		"id":          &tengo.String{Value: m.ID},
		"message_id":  &tengo.String{Value: m.MessageID},
		"from":        &tengo.String{Value: m.From},
		"from_name":   &tengo.String{Value: m.FromName},
		"to":          &tengo.ImmutableArray{Value: to},
		"subject":     &tengo.String{Value: m.Subject},
		"date":        date,
		"text":        &tengo.String{Value: m.Text},
		"html":        &tengo.String{Value: m.HTML},
		"attachments": &tengo.ImmutableArray{Value: atts},
	}}
}
