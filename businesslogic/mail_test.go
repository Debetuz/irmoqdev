package businesslogic

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

type fakeMail struct{ got MailOptions }

func (f *fakeMail) Mailboxes() []string { return []string{"orders"} }
func (f *fakeMail) Receive(name string, o MailOptions) ([]MailMessage, error) {
	f.got = o
	return []MailMessage{
		{ID: "77:1", From: "a@x.uz", FromName: "Ali", To: []string{"o@x.uz"}, Subject: "Buyurtma", Text: "2 ta",
			Date:        time.Date(2026, 12, 18, 10, 30, 0, 0, time.Local),
			Attachments: []MailAttachment{{Name: "z.csv", ContentType: "text/csv", Data: []byte("a;1")}}},
		{ID: "77:2", Subject: "Sanasiz"},
	}, nil
}

func mailProcessor(t *testing.T, script string) (*metadata.SchemaRegistry, *metadata.ProcessorDef) {
	t.Helper()
	p := "kind: processor\nname: P\nscript_inline: |\n" + indentScript(script)
	reg, err := metadata.LoadFS(fstest.MapFS{"p.yaml": &fstest.MapFile{Data: []byte(p)}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	pd, _ := reg.Processor("P")
	return reg, pd
}

func TestMailReceive(t *testing.T) {
	script := `for m in mail.receive("ORDERS", {skip: ["77:0"], max: 5, max_size: 1000, mark_seen: true}) {
    a := m.attachments
    log(m.id + "|" + m.from_name + "|" + m.subject + "|" + (m.date == undefined ? "-" : m.date) + "|" + len(a))
    if len(a) > 0 { log(a[0].name + "|" + a[0].text + "|" + a[0].size + "|" + m.to[0]) }
}`
	reg, p := mailProcessor(t, script)
	f := &fakeMail{}
	res, err := RunProcessor(reg, ProcessorContext{Processor: p, Mail: f})
	if err != nil {
		t.Fatal(err)
	}
	want := "77:1|Ali|Buyurtma|2026-12-18T10:30:00Z|1,z.csv|a;1|3|o@x.uz,77:2||Sanasiz|-|0"
	if got := strings.Join(res.Log, ","); got != want {
		t.Fatalf("log:\n%s\n%s", got, want)
	}
	if f.got.Max != 5 || f.got.MaxSize != 1000 || !f.got.MarkSeen || len(f.got.Skip) != 1 {
		t.Fatalf("opts: %+v", f.got)
	}
}

func TestMailReceive_Errors(t *testing.T) {
	cases := map[string]string{
		`mail.receive("nope")`:                           "e'lon qilinmagan",
		`mail.receive("orders", {foo: 1})`:               "noma'lum parametr",
		`mail.receive("orders", {skip: "x"})`:            "massivi",
		`mail.receive("orders", {max: -1})`:              "musbat",
		`mail.receive()`:                                 "1-2 argument",
		`for i:=0; i<11; i++ { mail.receive("orders") }`: "10 tadan ortiq",
	}
	for src, want := range cases {
		reg, p := mailProcessor(t, src)
		_, err := RunProcessor(reg, ProcessorContext{Processor: p, Mail: &fakeMail{}})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", src, err)
		}
	}
	reg, p := mailProcessor(t, `mail.receive("orders")`)
	if _, err := RunProcessor(reg, ProcessorContext{Processor: p}); err == nil || !strings.Contains(err.Error(), "imkoni yo'q") {
		t.Errorf("Mail nil: %v", err)
	}
}
