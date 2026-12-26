package uitest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// as - kiriş belgisi bilan GET.
func (a *app) as(token, path string, out any) {
	a.t.Helper()
	req, _ := http.NewRequest("GET", a.url+"/api/v1"+path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil || resp.StatusCode != http.StatusOK {
		a.t.Fatalf("%s: %s %v", path, resp.Status, err)
	}
}

// "Hozir falonçi tahrirlamoqda" (0.59): ikki foydalanuvçi, ikki alohida brauzer.
func TestUI_Editing(t *testing.T) {
	a := rightsApp(t)
	r := a.seed()
	bank := a.create("/catalogs/MoneyPlaces", map[string]any{"title": "Asosiy bank hisobi"})
	id := a.create("/documents/CashOut", map[string]any{"header": map[string]any{"place": bank, "amount": "1000", "date": time.Now().Format("2006-01-02") + "T10:00:00Z"},
		"sections": map[string]any{"goods": []any{map[string]any{"item": r.item, "quantity": "1"}}}})
	tokens := a.users([][2]string{{"boss", "admin"}, {"ali", "Full"}, {"vali", "Full"}})
	form := func(name string) *page {
		t.Helper()
		p := newPage(t, a.url)
		p.expectError("401")
		p.open("/")
		if err := p.eval(fmt.Sprintf(`(localStorage.setItem("irmoq_token", %s), localStorage.setItem("irmoq_lang", "uz-Cyrl"))`, js(tokens[name])), nil); err != nil {
			t.Fatal(err)
		}
		p.open("/#/")
		p.open("/#/document/CashOut/" + id)
		p.until("forma va oqim", `live.connectedOnce && document.querySelector("main input[type=datetime-local]") && dirtyGuard && dirtyGuard.snap !== null`)
		return p
	}
	bar := `document.querySelector("main .live-editing")`
	qty := cell(0, 1)
	none := func(p *page, what string) {
		t.Helper()
		time.Sleep(600 * time.Millisecond)
		if got := p.str(`String(` + bar + `?.textContent)`); got != "undefined" {
			t.Errorf("%s: ogohlantiriş %q", what, got)
		}
	}

	ali, vali := form("ali"), form("vali")
	none(ali, "ikkalasi şunçaki oçgan")
	none(vali, "ikkalasi şunçaki oçgan")

	// Ali miqdorni özgartirdi: Vali saqlaşdan oldin biladi, Alining özida heç narsa çiqmaydi.
	ali.fill("miqdor", qty, "2")
	vali.until("ogohlantiriş", bar+`?.textContent.includes("ali")`)
	none(ali, "özgartirayotganning özida")
	for _, lang := range []string{"uz-Cyrl", "uz-Latn", "ru", "en"} {
		if err := vali.eval(fmt.Sprintf(`localStorage.setItem("irmoq_lang", %s)`, js(lang)), nil); err != nil {
			t.Fatal(err)
		}
		vali.open("/#/")
		vali.open("/#/document/CashOut/" + id) // sahifa yangidan: keçroq oçgan ham köradi
		vali.until(lang, `i18n.lang === `+js(lang)+` && `+bar+`?.textContent.includes("ali")`)
		if got := vali.str(bar + `.textContent`); strings.Contains(got, "live.") || strings.Contains(got, "{") {
			t.Errorf("%s: %q", lang, got)
		}
		vali.screenshot(lang)
	}

	// Özgarişni qaytardi - ogohlantiriş ketadi; yana özgartirib saqladi - örniga "yozuv özgardi" çiqadi.
	ali.fill("miqdor", qty, "1")
	vali.until("ogohlantiriş ketdi", `!`+bar)
	ali.fill("miqdor", qty, "3")
	vali.until("yana ogohlantiriş", bar)
	ali.click("saqlaş", cmd("save"))
	vali.until("saqlandi", `!`+bar+` && document.querySelector("main .live-stale")`)
	none(ali, "saqlagandan keyin")

	// Vali eski formada saqlasa, Alining işi öçib ketmaydi: rad etiladi.
	vali.expectError("409")
	vali.fill("miqdor", qty, "9")
	vali.click("saqlaş", cmd("save"))
	vali.until("rad etildi", `document.querySelector("main .alert.err")?.textContent.includes(t("err.stale_state"))`)
	var saved struct {
		Sections map[string][]map[string]any `json:"sections"`
	}
	a.as(tokens["boss"], "/documents/CashOut/"+id, &saved)
	if got := fmt.Sprint(saved.Sections["goods"][0]["quantity"]); !strings.HasPrefix(got, "3") {
		t.Errorf("bazadagi miqdor: %s, kutilgan 3", got)
	}

	// Formadan çiqib ketdi: bir zumda boşaydi (muhlat kutilmaydi).
	if err := vali.eval(`(dirtyGuard = null)`, nil); err != nil { // rad etilgan özgariş sahifadan çiqarmaydi
		t.Fatal(err)
	}
	vali.open("/#/")
	vali.open("/#/document/CashOut/" + id)
	vali.until("forma", `dirtyGuard && dirtyGuard.snap !== null`)
	ali.until("forma", `dirtyGuard && dirtyGuard.snap !== null`)
	ali.fill("miqdor", qty, "4")
	vali.until("ogohlantiriş", bar)
	if err := ali.eval(`(dirtyGuard = null, location.hash = "#/document/CashOut")`, nil); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	vali.until("çiqib ketdi", `!`+bar)
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("boşaşi %v davom etdi", d)
	}
}
