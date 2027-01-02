package uitest

import "testing"

// confirms - keyingi confirm savollariga javob; söralgan matnlar window.asked da yiğiladi.
func (p *page) confirms(yes bool) {
	p.t.Helper()
	p.do(`(() => { window.asked = []; window.confirm = (m) => { window.asked.push(m); return ` + js(yes) + `; }; })()`)
}

func (p *page) confirmed(want ...string) {
	p.t.Helper()
	list := "["
	for _, k := range want {
		list += `t("` + k + `"),`
	}
	if got := p.str(`JSON.stringify(window.asked) === JSON.stringify(` + list + `])`); got != "true" {
		p.t.Errorf("savollar: %s, kutilgan %v", p.str(`JSON.stringify(window.asked)`), want)
	}
}

// Formani bazadan qayta oçadigan amal (bekor qiliş, belgilaş, asosida kiritiş) saqlanmagan özgarişni jimgina yöqotmaydi.
func TestUI_ActionKeepsUnsaved(t *testing.T) {
	a := startApp(t)
	r := a.seed()
	post := func() string { return a.receiptID(r, "100", true) }
	p := newPage(t, a.url)
	state := func(id string) (posted, deleted bool) {
		var h struct {
			Header struct{ Posted, Deleted bool }
		}
		a.call("GET", "/documents/Receipt/"+id, nil, &h)
		return h.Header.Posted, h.Header.Deleted
	}
	// Birinçi jadval - harakatlar: qatorda kiritiş maydoni yöq.
	qty := `[...document.querySelectorAll("main tbody tr")].find((r) => r.querySelectorAll("input").length > 2)?.children[2].querySelector("input:not([type=hidden])")`
	val := `decNorm(normNum(` + qty + `?.value || "0"))`
	for _, c := range []struct {
		what, btn string
		done      func(id string) bool
	}{
		{"bekor qiliş", cmd("unpost"), func(id string) bool { posted, _ := state(id); return !posted }},
		{"belgilaş", cmd("mark"), func(id string) bool { _, deleted := state(id); return deleted }},
	} {
		id := post()
		p.open("/#/document/Receipt/" + id)
		p.until(c.what+": forma", val+` === "100" && !!`+c.btn)
		p.fill("miqdor", qty, "77")
		p.confirms(false)
		p.click(c.what, c.btn)
		p.confirmed("form.unsaved_action")
		if c.done(id) || p.str(val) != "77" {
			t.Errorf("%s: rad etilgan savoldan keyin amal bajarildi yoki yozilgani yöqoldi (%s)", c.what, p.str(val))
		}
		p.confirms(true)
		p.click(c.what, c.btn)
		p.until(c.what+": forma bazadagi holatda", val+` === "100"`)
		p.confirmed("form.unsaved_action")
		if !c.done(id) {
			t.Errorf("%s: tasdiqdan keyin bajarilmadi", c.what)
		}
	}

	id := post()
	p.open("/#/document/Receipt/" + id)
	based := cmd("based_on:Sale")
	p.until("asosida kiritiş", val+` === "100" && !!`+based)
	p.fill("miqdor", qty, "77")
	p.confirms(false)
	p.do(based + `.click()`) // tugma yopiq menyuda
	p.confirmed("form.unsaved_action")
	if got := p.str(val + ` + " " + location.hash`); got != "77 #/document/Receipt/"+id {
		t.Errorf("asosida kiritiş: rad etilgan savoldan keyin %q", got)
	}
	p.confirms(true)
	p.do(based + `.click()`)
	p.until("yangi sotuv", `location.hash === "#/document/Sale/new" && `+val+` === "100"`)

	// Özgariş yöq - savol ham yöq.
	p.open("/#/document/Receipt/" + post())
	p.until("forma", val+` === "100" && !!`+cmd("unpost"))
	p.confirms(false)
	p.click("bekor qiliş", cmd("unpost"))
	p.until("bekor böldi", `!!`+cmd("post"))
	p.confirmed()
}
