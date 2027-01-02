package businesslogic

import (
	"fmt"
	"strings"

	"github.com/d5/tengo/v2"
)

// Telefon roboti (O148, app.yaml phone_lines): liniya işlovlarida `call` nomi bor.
//
//	handler, call.event == "start":  call.start({instructions: "...", begin: "..."}) yoki call.refuse("sabab")
//	asbob, call.event == "tool":     params, call.rows -> call.reply({...}); taklif bölsa call.offer({...});
//	                                 call.callback() - mijozga "sotuvçi qayta qönğiroq qiladi" deyiladi, xodim xabar olsin
//	handler, call.event == "end":    call.reason, call.duration, call.transcript, call.orders - xabar, eslatma
//
// Skript SI ga faqat call.reply dagi narsani beradi. Bazadagi id örniga call.ref("Catalog.Items", id) bergan qisqa raqam
// ketadi: SI uni `type: ref` argumentida qaytaradi, platforma esa faqat şu suhbatda berilgan raqamni qabul qiladi.

// PhoneCall - bitta bajarilişning kirişi va natijasi.
type PhoneCall struct {
	// Event - start | tool | end; Fields - skriptga öz nomi bilan beriladigan qiymatlar (line, id, phone, phone_trust, ...).
	Event  string
	Fields map[string]interface{}
	// Ref - element uçun qisqa raqam (suhbat davomida bir xil).
	Ref func(catalog, id string) (int64, error)

	// Natija.
	Start   *PhoneStart
	Refused string
	Reply   map[string]interface{}
	Offer   map[string]interface{}
	// Callback - sotuvçi qayta qönğiroq qilişi kerak; skript keyin reject qilsa ham saqlanadi.
	Callback bool
}

// PhoneStart - suhbat körsatmasi.
type PhoneStart struct {
	Instructions string
	Begin        string // birinçi turtki ("mijoz liniyada, salomlaş"); böş - platformaniki
}

const (
	phoneMaxInstructions = 60000
	phoneMaxBegin        = 2000
)

// phoneReadFields - skript öqiydigan hamma nomlar: eʼlon qilinmagani (masalan start da transcript) undefined böladi.
var phoneReadFields = []string{"line", "id", "test", "phone", "phone_trust", "languages", "tool", "rows", "offered", "heard", "answer", "reason", "duration", "transcript", "orders"}

func newCallGlobal(c *PhoneCall) (tengo.Object, error) {
	m := map[string]tengo.Object{"event": &tengo.String{Value: c.Event}}
	for _, k := range phoneReadFields {
		v, err := goToTengoSafe(c.Fields[k])
		if err != nil {
			return nil, fmt.Errorf("call.%s: %w", k, err)
		}
		m[k] = v
	}
	fn := func(name string, f func(args []tengo.Object) (tengo.Object, error)) {
		m[name] = &tengo.UserFunction{Name: name, Value: func(args ...tengo.Object) (tengo.Object, error) {
			v, err := f(args)
			if err != nil {
				return nil, fmt.Errorf("call.%s: %w", name, err)
			}
			if v == nil {
				v = tengo.UndefinedValue
			}
			return v, nil
		}}
	}
	only := func(event string) error {
		if c.Event != event {
			return fmt.Errorf("faqat call.event == %q bölganda (hozir %q)", event, c.Event)
		}
		return nil
	}
	oneMap := func(args []tengo.Object) (map[string]interface{}, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("bitta {...} argument kerak, %d ta berildi", len(args))
		}
		return mapArgToGo(args[0])
	}
	fn("start", func(args []tengo.Object) (tengo.Object, error) {
		if err := only("start"); err != nil {
			return nil, err
		}
		in, err := oneMap(args)
		if err != nil {
			return nil, err
		}
		s := &PhoneStart{}
		for k, v := range in {
			t, ok := v.(string)
			switch {
			case !ok:
				return nil, fmt.Errorf("%s matn bölişi kerak", k)
			case k == "instructions":
				s.Instructions = strings.TrimSpace(t)
			case k == "begin":
				s.Begin = strings.TrimSpace(t)
			default:
				return nil, fmt.Errorf("nomaʼlum kalit %q (instructions, begin)", k)
			}
		}
		if s.Instructions == "" {
			return nil, fmt.Errorf("instructions böş: robot nima sotişini va qanday gaplaşişini şu matndan biladi")
		}
		if len([]rune(s.Instructions)) > phoneMaxInstructions || len([]rune(s.Begin)) > phoneMaxBegin {
			return nil, fmt.Errorf("körsatma juda uzun (instructions %d, begin %d belgigaça)", phoneMaxInstructions, phoneMaxBegin)
		}
		c.Start = s
		return nil, nil
	})
	fn("refuse", func(args []tengo.Object) (tengo.Object, error) {
		if err := only("start"); err != nil {
			return nil, err
		}
		if c.Refused = "script"; len(args) > 0 {
			if t, ok := tengo.ToString(args[0]); ok && strings.TrimSpace(t) != "" {
				c.Refused = strings.TrimSpace(t)
			}
		}
		return nil, nil
	})
	fn("reply", func(args []tengo.Object) (tengo.Object, error) {
		if err := only("tool"); err != nil {
			return nil, err
		}
		v, err := oneMap(args)
		if err == nil {
			c.Reply = v
		}
		return nil, err
	})
	fn("offer", func(args []tengo.Object) (tengo.Object, error) {
		if err := only("tool"); err != nil {
			return nil, err
		}
		v, err := oneMap(args)
		if err == nil {
			c.Offer = v
		}
		return nil, err
	})
	fn("callback", func(args []tengo.Object) (tengo.Object, error) {
		if err := only("tool"); err != nil {
			return nil, err
		}
		if len(args) > 0 {
			return nil, fmt.Errorf("argument olmaydi")
		}
		c.Callback = true
		return nil, nil
	})
	fn("ref", func(args []tengo.Object) (tengo.Object, error) {
		if c.Ref == nil {
			return nil, fmt.Errorf("faqat suhbat asbobida")
		}
		if len(args) != 2 {
			return nil, fmt.Errorf("ref(\"Catalog.<Nom>\", id) 2 ta argument talab qiladi")
		}
		target, ok1 := tengo.ToString(args[0])
		id, ok2 := tengo.ToString(args[1])
		cat, ok3 := strings.CutPrefix(target, "Catalog.")
		if !ok1 || !ok2 || !ok3 || cat == "" || id == "" {
			return nil, fmt.Errorf("birinçi argument \"Catalog.<Nom>\", ikkinçisi element id si bölişi kerak")
		}
		n, err := c.Ref(cat, id)
		if err != nil {
			return nil, err
		}
		return &tengo.Int{Value: n}, nil
	})
	return &tengo.ImmutableMap{Value: m}, nil
}
