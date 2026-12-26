package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// Boşqa kunga qöyilgan hujjatning soati (B4, 0.59; 1C БП: 12:00:00). Kun almaşsa soat qoidadan olinadi, qölda qöyilgan
// soat saqlanadi, bugunga qaytsa joriy vaqt, saqlangan kunga qaytsa asl vaqti. Kirimda qoida `time_of_day: start`.
func TestUI_DocTimeOfDay(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		text := "kind: document\nname: Morning\ntime_of_day: start\nheader:\n  - {name: note, type: string, length: 50, optional: true}\n"
		if err := os.WriteFile(filepath.Join(dir, "documents", "morning.yaml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	p := newPage(t, a.url)
	el := `document.querySelector("main input[type=datetime-local]")`
	// Foydalanuvçi maydonga kiradi, qiymatni almaştiradi va maydondan çiqadi.
	set := func(v string) {
		t.Helper()
		if err := p.eval(`(() => { const e = `+el+`; e.focus(); e.value = "`+v+`"; e.dispatchEvent(new Event("input", { bubbles: true })); e.dispatchEvent(new Event("change", { bubbles: true })); e.blur(); })()`, nil); err != nil {
			t.Fatal(err)
		}
	}
	is := func(what, v string) {
		t.Helper()
		p.until(what, `(`+el+`.value + ":00").slice(0, 19) === "`+v+`"`)
	}
	str := p.str
	p.open("/#/document/Sale/new")
	p.until("forma", `!!`+el)
	clock := str(el + `.value.slice(10)`)
	set("2026-01-10" + clock)
	is("orqa sana", "2026-01-10T12:00:00")
	set("2026-01-11T12:00:00")
	is("boşqa kun", "2026-01-11T12:00:00")
	set("2026-01-11T15:20:00")
	is("qölda soat", "2026-01-11T15:20:00")
	set("2026-01-12T15:20:00")
	is("qölda qöyilgan soat kun almaşganda ham qoladi", "2026-01-12T15:20:00")

	p.open("/#/document/Morning/new")
	p.until("forma", `!!`+el+` && location.hash.includes("Morning")`)
	clock = str(el + `.value.slice(10)`)
	set("2026-01-10" + clock)
	is("kun boşi", "2026-01-10T00:00:00")
	now := str(`nowLocalInput().slice(0, 10)`)
	set(now + "T00:00:00")
	p.until("bugun - joriy vaqt", el+`.value.slice(0, 10) === "`+now+`" && `+el+`.value.slice(11, 16) === nowLocalInput().slice(11, 16)`)
	p.screenshot("today")

	id := a.create("/documents/Morning", map[string]any{"header": map[string]any{"date": "2026-01-05T09:12:33Z"}, "sections": map[string]any{}})
	p.open("/#/document/Morning/" + id)
	is("saqlangan", "2026-01-05T09:12:33")
	set("2026-01-06T09:12:33")
	is("boşqa kun", "2026-01-06T00:00:00")
	set("2026-01-05T00:00:00")
	is("asl kunga qaytdi", "2026-01-05T09:12:33")
}
