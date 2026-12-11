package businesslogic

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/d5/tengo/v2"

	"github.com/Debetuz/irmoqdev/metadata"
)

func outboxRun(t *testing.T, src string) ([]OutboxMessage, error) {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"app.yaml": &fstest.MapFile{Data: []byte("kind: app\noutbox_endpoints:\n  - {name: soliq}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	var list []OutboxMessage
	s := tengo.NewScript([]byte(src))
	if err := s.Add("outbox", newOutboxGlobal(reg, &list)); err != nil {
		t.Fatal(err)
	}
	if err := s.Add("decimal", NewDecimalConstructor()); err != nil {
		t.Fatal(err)
	}
	_, err = s.Run()
	return list, err
}

func TestOutboxSend(t *testing.T) {
	list, err := outboxRun(t, `outbox.send("SOLIQ", {path: "/inv", method: "put", body: {n: 1, sum: decimal("12.50")}, headers: {"X-Tag": "a"}, key: "k1"})
outbox.send("soliq", {body: "raw"})`)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Endpoint != "soliq" || list[0].Method != "PUT" || list[0].Path != "/inv" || list[0].Key != "k1" ||
		list[0].Body != `{"n":1,"sum":"12.5"}` || list[0].Headers["X-Tag"] != "a" || list[1].Method != "POST" || list[1].Body != "raw" {
		t.Fatalf("list = %+v", list)
	}
	for src, want := range map[string]string{
		`outbox.send("nope", {})`:                                            "e'lon qilinmagan",
		`outbox.send("soliq", {path: "http://x/y"})`:                         "nisbiy",
		`outbox.send("soliq", {path: "inv"})`:                                "nisbiy",
		`outbox.send("soliq", {method: "TRACE"})`:                            "method",
		`outbox.send("soliq", {headers: {Authorization: "Bearer x"}})`:       "Authorization",
		`outbox.send("soliq", {headers: {"Idempotency-Key": "x"}})`:          "Idempotency-Key",
		`outbox.send("soliq", {body: {sum: 1.5}})`:                           "float",
		`outbox.send("soliq", {bodyy: 1})`:                                   "noma'lum kalit",
		`outbox.send("soliq", {key: ""})`:                                    "key",
		`outbox.send("soliq", {key: "a"}); outbox.send("soliq", {key: "a"})`: "ikki marta",
		`outbox.send("soliq")`:                                               "2 ta argument",
	} {
		if _, err := outboxRun(t, src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v (%q kutilgandi)", src, err, want)
		}
	}
}

// B73: outbox.email - xat navbatga EMAIL usuli bilan, JSON tanasi bilan; noto'g'ri manzil va bo'ş to rad etiladi.
func TestOutboxEmail(t *testing.T) {
	list, err := outboxRun(t, `outbox.email("soliq", {to: ["a@b.uz", "c@d.uz"], cc: "e@f.uz", subject: "Счёт №1", text: "Salom", key: "m1"})`)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Method != EmailMethod || list[0].Key != "m1" ||
		list[0].Body != `{"to":["a@b.uz","c@d.uz"],"cc":["e@f.uz"],"subject":"Счёт №1","text":"Salom"}` {
		t.Fatalf("%+v", list)
	}
	for _, bad := range []string{
		`outbox.email("soliq", {subject: "x"})`,
		`outbox.email("soliq", {to: "not-an-email"})`,
		`outbox.email("soliq", {to: "a@b.uz", subject: "x\ny"})`,
		`outbox.email("soliq", {to: "a@b.uz\nBcc: x@y.uz"})`,
		`outbox.email("nosuch", {to: "a@b.uz"})`,
		`outbox.email("soliq", {to: "a@b.uz", html: "<b>"})`,
	} {
		if _, err := outboxRun(t, bad); err == nil {
			t.Errorf("rad etilişi kerak: %s", bad)
		}
	}
}
