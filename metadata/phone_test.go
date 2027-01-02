package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

const phoneYAML = `kind: app
phone_lines:
  - name: sales
    handler: Processor.Call
    role: Robot
    languages: [uz-Cyrl, ru]
    prices: {audio_in: "3", text_out: "4.5"}
    tools:
      - {processor: Find, description: "Finds."}
      - processor: Quote
        description: "Counts."
        rows: [{name: item, type: ref, ref: Catalog.Items}, {name: quantity, type: decimal, precision: 15, scale: 3, optional: true}]
        offer: true
      - {processor: Order, description: "Saves.", needs_offer: true}
`

func loadPhone(app string, more map[string]string) (*SchemaRegistry, error) {
	fs := fstest.MapFS{}
	put := func(n, s string) { fs[n] = &fstest.MapFile{Data: []byte(s)} }
	put("app.yaml", app)
	put("catalogs/items.yaml", "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n")
	put("roles/robot.yaml", "kind: role\nname: Robot\npermissions:\n  catalogs: {Items: [read]}\n")
	put("processors/call.yaml", "kind: processor\nname: Call\nscript_inline: |\n  x := call.event\n")
	put("processors/find.yaml", "kind: processor\nname: Find\nparams:\n  - {name: text, type: string, length: 50}\nscript_inline: |\n  call.reply({a: 1})\n")
	put("processors/quote.yaml", "kind: processor\nname: Quote\nscript_inline: |\n  call.offer({a: 1})\n")
	put("processors/order.yaml", "kind: processor\nname: Order\nscript_inline: |\n  call.reply({a: 1})\n")
	for n, s := range more {
		put(n, s)
	}
	return LoadFS(fs, ".")
}

func TestPhoneLines(t *testing.T) {
	reg, err := loadPhone(phoneYAML, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := reg.PhoneLine("SALES")
	if l == nil || l.Handler != "Call" || l.Role != "Robot" || len(l.Languages) != 2 || l.Prices.AudioIn != "3" || l.Prices.AudioOut != "" || len(l.Tools) != 3 ||
		len(l.Tools[1].Rows) != 2 || !l.Tools[1].Rows[1].Optional || !l.Tools[1].Offer || !l.Tools[2].NeedsOffer {
		t.Fatalf("%+v", l)
	}
	for p, want := range map[string]bool{"call": true, "QUOTE": true, "Boşqa": false} {
		if got := reg.PhoneLineOf(p) != nil; got != want {
			t.Errorf("%s: %v", p, got)
		}
	}
	if reg.PhoneLine("yöq") != nil || (*SchemaRegistry)(nil).PhoneLines() != nil {
		t.Error("yöq liniya")
	}
	if none, err := loadPhone("kind: app\n", nil); err != nil || none.PhoneLines() != nil {
		t.Errorf("eʼlonsiz: %v", err)
	}
}

// Xato sxema yuklaşda aytiladi, qönğiroq paytida emas.
func TestPhoneLines_Errors(t *testing.T) {
	re := func(a, b string) string { return strings.Replace(phoneYAML, a, b, 1) }
	for _, x := range []struct {
		name, app, want string
		more            map[string]string
	}{
		{"nom", re("name: sales", "name: 1sales"), "identifikator", nil},
		{"takror liniya", phoneYAML + "  - {name: Sales, handler: Processor.Call, role: Robot, languages: [ru]}\n", "takrorlanmoqda", nil},
		{"handler şakli", re("Processor.Call", "Call"), "Processor.<Nom>", nil},
		{"handler yöq", re("Processor.Call", "Processor.Yoq"), "bunday işlov yöq", nil},
		{"handler parametrli", phoneYAML, "parametrsiz", map[string]string{"processors/call.yaml": "kind: processor\nname: Call\nparams:\n  - {name: a, type: bool}\nscript_inline: |\n  x := 1\n"}},
		{"rol yöq", re("    role: Robot\n", ""), "role majburiy", nil},
		{"notaniş rol", re("role: Robot", "role: Boss"), "bunday rol yöq", nil},
		{"yaşirin maydonli rol", phoneYAML, "hidden_fields", map[string]string{"roles/robot.yaml": "kind: role\nname: Robot\npermissions:\n  catalogs: {Items: [read]}\nhidden_fields:\n  catalogs: {Items: [title]}\n"}},
		{"tilsiz", re("    languages: [uz-Cyrl, ru]\n", ""), "languages böş", nil},
		{"til belgisi", re("[uz-Cyrl, ru]", "[özbek]"), "til belgisi", nil},
		{"takror til", re("[uz-Cyrl, ru]", "[ru, ru]"), "takrorlanmoqda", nil},
		{"nutq tili", re("    prices:", "    speech_language: özbekça\n    prices:"), "speech_language", nil},
		{"narx", re(`"4.5"`, `"-1"`), "prices.text_out", nil},
		{"katta narx", re(`"4.5"`, `"1e9999"`), "prices.text_out", nil},
		{"tavsifsiz", re(`, description: "Finds."`, ""), "description majburiy", nil},
		{"takror asbob", re("processor: Order", "processor: find"), "takrorlanmoqda", nil},
		{"taklifsiz yoziş", re("        offer: true\n", ""), "needs_offer bor", nil},
		{"ikkalasi", re("offer: true", "offer: true\n        needs_offer: true"), "birga bölmaydi", nil},
		{"handler asbob", re("processor: Find", "processor: Call"), "ham handler, ham asbob", nil},
		{"platforma asbobi", re("processor: Find", "processor: end_call"), "işlov nomi kerak", nil},
		{"qator turi", re("type: ref, ref: Catalog.Items", "type: timestamp"), "telefonda faqat", nil},
		{"qator havolasi", re("ref: Catalog.Items", "ref: Catalog.Yoq"), "bunday maʼlumotnoma yöq", nil},
		{"parametr turi", phoneYAML, "telefonda faqat", map[string]string{"processors/find.yaml": "kind: processor\nname: Find\nparams:\n  - {name: day, type: timestamp}\nscript_inline: |\n  x := 1\n"}},
		{"natijali asbob", phoneYAML, "result, background va ai_tool", map[string]string{"processors/find.yaml": "kind: processor\nname: Find\nresult:\n  - {name: a, type: bool}\nscript_inline: |\n  x := 1\n"}},
		{"bot işlovçisi", phoneYAML + "telegram_bots:\n  - {name: bot, link: users, handler: Processor.Call}\n", "Telegram boti işlovçisi", nil},
		{"nomaʼlum kalit", re("    role: Robot", "    rol: Robot"), "rol", nil},
	} {
		t.Run(x.name, func(t *testing.T) {
			_, err := loadPhone(x.app, x.more)
			if err == nil || !strings.Contains(err.Error(), x.want) {
				t.Fatalf("kutilgan %q: %v", x.want, err)
			}
		})
	}
}
