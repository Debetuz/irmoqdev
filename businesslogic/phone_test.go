package businesslogic

import (
	"errors"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

func runPhone(c *PhoneCall, src string) error {
	_, err := RunProcessor(&metadata.SchemaRegistry{}, ProcessorContext{Processor: &metadata.ProcessorDef{Name: "P", TengoScript: src}, Call: c})
	return err
}

func TestPhoneCall(t *testing.T) {
	c := &PhoneCall{Event: "start", Fields: map[string]interface{}{"phone": "+998901234567", "languages": []interface{}{"ru", "en"}}}
	if err := runPhone(c, `if call.transcript == undefined && call.phone != "" { call.start({instructions: " salom " + call.languages[1], begin: "[go]"}) }`); err != nil {
		t.Fatal(err)
	}
	if c.Start == nil || *c.Start != (PhoneStart{Instructions: "salom en", Begin: "[go]"}) {
		t.Fatalf("%+v", c.Start)
	}
	c = &PhoneCall{Event: "start"}
	if err := runPhone(c, `call.refuse("iş vaqti emas")`); err != nil || c.Refused != "iş vaqti emas" {
		t.Fatalf("%v %q", err, c.Refused)
	}
	c = &PhoneCall{Event: "start"}
	if err := runPhone(c, `call.refuse()`); err != nil || c.Refused == "" {
		t.Fatalf("sababsiz rad: %v %q", err, c.Refused)
	}
	c = &PhoneCall{Event: "tool", Fields: map[string]interface{}{"rows": []interface{}{map[string]interface{}{"item": "id-1"}}},
		Ref: func(catalog, id string) (int64, error) {
			if catalog != "Items" {
				return 0, errors.New("yöq")
			}
			return 101, nil
		}}
	if err := runPhone(c, `call.reply({n: call.ref("Catalog.Items", call.rows[0].item)})
call.offer({rows: call.rows, total: "5"})`); err != nil || c.Reply["n"] != int64(101) || c.Offer["total"] != "5" {
		t.Fatalf("%v %v %v", err, c.Reply, c.Offer)
	}
	if err := runPhone(c, `call.callback(); reject("x")`); err == nil || !c.Callback {
		t.Fatalf("reject dan oldingi vaʼda yöqoldi: %v", err)
	}
}

func TestPhoneCall_Errors(t *testing.T) {
	for _, x := range []struct{ event, src, want string }{
		{"tool", `call.start({instructions: "x"})`, "call.event"},
		{"tool", `call.refuse("x")`, "call.event"},
		{"start", `call.reply({a: 1})`, "call.event"},
		{"end", `call.offer({a: 1})`, "call.event"},
		{"start", `call.callback()`, "call.event"},
		{"tool", `call.callback("x")`, "argument olmaydi"},
		{"start", `call.start("x")`, "call.start"},
		{"start", `call.start()`, "bitta {...}"},
		{"start", `call.start({instructions: "  "})`, "instructions böş"},
		{"start", `call.start({instructions: "x", voice: "y"})`, "nomaʼlum kalit"},
		{"start", `call.start({instructions: 5})`, "matn bölişi kerak"},
		{"end", `call.ref("Catalog.Items", "1")`, "faqat suhbat asbobida"},
		{"start", `call.start({instructions: "x"}); call.event = "end"`, ""},
		{"start", `http.get("http://127.0.0.1/")`, "ruxsat etilmagan"},
	} {
		c := &PhoneCall{Event: x.event}
		if err := runPhone(c, x.src); err == nil || !strings.Contains(err.Error(), x.want) {
			t.Errorf("%s %s: %v", x.event, x.src, err)
		}
	}
	long := &PhoneCall{Event: "start"}
	if err := runPhone(long, `t := "xxxxxxxxxxxxxxxx"; for i := 0; i < 12; i++ { t += t }; call.start({instructions: t})`); err == nil || !strings.Contains(err.Error(), "juda uzun") {
		t.Errorf("uzun körsatma: %v", err)
	}
	for _, src := range []string{`call.ref("Items", "1")`, `call.ref("Catalog.Items")`, `call.ref("Catalog.Items", "")`} {
		c := &PhoneCall{Event: "tool", Ref: func(string, string) (int64, error) { return 1, nil }}
		if err := runPhone(c, src); err == nil {
			t.Errorf("%s: xato yöq", src)
		}
	}
}
