package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/llm/livetest"
)

// phoneApp - telefon liniyasi bor dastur; SI - soxta server.
func phoneApp(t *testing.T) (*app, *livetest.Server) {
	a := startAppWith(t, func(dir string) {
		for name, text := range map[string]string{
			"app.yaml": "kind: app\nphone_lines:\n  - name: sales\n    synonyms: {ru: \"Продажи\", uz-Latn: \"Sotuv\"}\n    handler: Processor.PhoneCall\n    role: PhoneRobot\n" +
				"    languages: [uz-Cyrl, ru]\n    prices: {audio_in: \"3\", text_in: \"0.75\", audio_out: \"12\", text_out: \"4.5\"}\n",
			"roles/phone_robot.yaml":     "kind: role\nname: PhoneRobot\npermissions:\n  catalogs: {Items: [read]}\n",
			"processors/phone_call.yaml": "kind: processor\nname: PhoneCall\nscript_inline: |\n  if call.event == \"start\" { call.start({instructions: \"You sell fruit.\"}) }\n",
		} {
			p := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	ai := livetest.New(t)
	a.srv.PhoneAI = ai.WS()
	a.srv.SecretFile = filepath.Join(t.TempDir(), "secret.key")
	return a, ai
}

func phoneInput(name string) string { return `document.querySelector("[name='phone-` + name + `']")` }

// O148: liniya sozlamasi - kamçilik aytiladi, saqlanadi, sirlar sahifaga qaytmaydi, SI tekşiruvi.
func TestUI_PhoneSettings(t *testing.T) {
	a, _ := phoneApp(t)
	p := newPage(t, a.url)
	p.expectError("/phone/lines/sales") // parolsiz saqlaş
	p.open("/#/settings")
	p.click("sozlamalar bölimidan", `document.querySelector("main a[href='#/phone']")`)
	save := byText("main button", `t("common.save")`)
	p.until("öçiq liniya", `document.querySelector("[data-phone-state]")?.dataset.phoneState === "off" && document.querySelector(".tg-howto").open`)
	p.fill("server", phoneInput("host"), "sip.example.uz")
	p.fill("login", phoneInput("user"), "712000000")
	p.do(phoneInput("enabled") + `.click()`)
	p.click("parolsiz saqlaş", save)
	p.until("parol söraladi", `document.querySelector("main .alert.err")?.textContent.includes(t("errmsg.phone_need_login"))`)
	p.fill("parol", phoneInput("password"), "sir-parol")
	p.fill("kalit", phoneInput("key"), "sir-kalit")
	p.do(`document.querySelector(".phone-more").open = true`)
	p.fill("summa", phoneInput("day_cost"), "2,5")
	p.fill("daqiqa", phoneInput("day_minutes"), "45")
	p.do(phoneInput("notify") + `.value = "role:PhoneRobot"`)
	p.click("saqlaş va tekşiriş", byText("main button", `t("phone.check")`))
	p.until("SI javob berdi", `document.querySelector("main .alert.ok")?.textContent === t("phone.check_ok")`)
	p.open("/")
	p.open("/#/phone")
	p.until("saqlangan", phoneInput("host")+`?.value === "sip.example.uz" && `+phoneInput("enabled")+`.checked && `+phoneInput("day_cost")+`.value === "2.5" && `+phoneInput("day_minutes")+`.value === "45" && `+
		phoneInput("notify")+`.value === "role:PhoneRobot" && `+phoneInput("password")+`.value === "" && `+phoneInput("password")+`.placeholder === t("ai.key_saved")`)
	if html := p.str(`document.documentElement.outerHTML`); strings.Contains(html, "sir-") {
		t.Error("sir sahifada")
	}
	// Har holat va tugaş sababining matni bor.
	if miss := p.str(`[...["no_login","other_key","key_file","other_place","leased","base_error","broken","no_address","no_answer","bad_login","refused","bad_method","failed"].map((x) => "phone.st_" + x),
	  ...["robot","silence","time","money","ai_lost","ai","script","refused","limit_number","limit_hidden","limit_day","limit_money","running","caller","canceled","no_ack","no_audio","shutdown","panic"].map((x) => "phone.end_" + x),
	  ...["auth","rate_limit","bad_request","unavailable","network"].map((x) => "phone.ai_" + x)].filter((k) => t(k) === k).join(" ")`); miss != "" {
		t.Errorf("matni yöq: %s", miss)
	}
	p.do(`document.querySelector("main").append(...phoneState({ enabled: true, state: "refused", status: 403, refused: "999", usage: { calls: 2, seconds: 125, cost: "0.5" } }).notes)`)
	p.until("rad javobi", `document.querySelector("main").textContent.includes(t("phone.st_refused", { status: 403, sip: "SIP" }))`)
	// Sirlar oçilmagan: sababi liniya öçiq turganda ham, yoqilganda ham bir marta yoziladi.
	for _, l := range []string{`enabled: false`, `enabled: true, state: "key_file"`} {
		if n := p.str(`String(phoneState({ ` + l + `, secrets_lost: true, secrets_why: "key_file", usage: { calls: 0, seconds: 0, cost: "" } }).notes.filter((x) => x.textContent === pt("st_key_file")).length)`); n != "1" {
			t.Errorf("{%s}: sababi %s marta", l, n)
		}
	}
}

// Mikrofon bilan sinov: brauzer ovozi SI ga, SI ovozi brauzerga boradi, suhbat jurnalda öqiladi.
func TestUI_PhoneMicrophone(t *testing.T) {
	a, ai := phoneApp(t)
	a.call("PUT", "/phone/lines/sales", map[string]any{"enabled": false, "key": "k"}, nil)
	p := newPage(t, a.url)
	p.open("/#/phone")
	p.until("sahifa", `!!document.querySelector("[name='phone-talk']")`)
	p.do(`document.querySelector("[name='phone-talk']").closest("details").open = true`)
	p.fill("raqam", phoneInput("talk-number"), "+998 90 123 45 67")
	p.click("gaplaşiş", phoneInput("talk"))
	s := ai.Accept(t)
	status := `document.querySelector("main [role=status]").textContent`
	p.until("robot eşityapti", status+` === t("phone.talk_on")`)
	s.Say("Assalomu alaykum", make([]int16, 4800))
	s.Done()
	s.Hear("olma bormi")
	for end := time.Now().Add(20 * time.Second); len(s.Heard()) < 8000; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("mikrofon ovozi yetmadi: %d", len(s.Heard()))
		}
	}
	p.click("göşakni qöyiş", phoneInput("talk"))
	p.until("tugadi", status+` === t("phone.talk_done")`)
	s.Closed(t)

	// Manzil özgarmasdan qayta çizilsa ham (til, körinişni saqlaş) eski sahifaning mikrofoni yoqiq qolmaydi.
	p.click("yana gaplaşiş", phoneInput("talk"))
	s = ai.Accept(t)
	p.until("yana eşityapti", status+` === t("phone.talk_on")`)
	p.do(`render()`)
	s.Closed(t)
	p.until("qayta çizildi", `!!document.querySelector("main a[href='#/phone-calls']")`)

	p.click("jurnal", `document.querySelector("main a[href='#/phone-calls']")`)
	row := `[...document.querySelectorAll("main tr[data-call]")].at(-1)` // birinçi suhbat; yangisi tepada
	p.until("jurnalda sinov", row+`?.textContent.includes("+998901234567") && `+row+`.textContent.includes(t("phone.test")) && `+row+`.textContent.includes(t("phone.end_caller"))`)
	p.click("qator", row+`.firstChild`)
	p.until("suhbat matni", `(() => { const x = document.querySelector(".phone-text")?.textContent || ""; return x.includes("Assalomu alaykum") && x.includes("olma bormi") && x.indexOf("Assalomu") < x.indexOf("olma"); })()`)
	p.click("yopiş", row+`.firstChild`)
	p.until("yopildi", `!document.querySelector(".phone-detail")`)
	p.fill("raqam filtri", `document.querySelector("[name='calls-phone']")`, "777")
	p.do(`document.querySelector("[name='calls-phone']").dispatchEvent(new Event("change"))`)
	p.until("topilmadi", `document.querySelector("main").textContent.includes(t("phone.calls_empty"))`)
}
