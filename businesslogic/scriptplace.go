package businesslogic

import (
	"slices"
	"strings"

	"github.com/d5/tengo/v2"
)

// Skriptni bajariladigan joyi böyiça tekşiriş (C-F6, 2026-12-27). Tengo nomaʼlum nomni kompilyatsiyada rad etadi:
// ötkaziş skriptidagi bitta `catalogs` hujjatni HAR SAFAR yiqitadi, şu qatorga yetib bormasa ham. Şuning uçun
// tekşiruv aynan şu joyda beriladigan nomlar bilan ötadi. Röyxat - LangRef.Contexts va When; bajaruvçilar (Run,
// RunFill, RunProcessor, ...) bilan bir xilligini TestScriptPlaceMatchesRunners saqlaydi.

// ScriptPlace - skript qayerda bajariladi.
type ScriptPlace struct {
	Context  string   // CtxPosting, ...
	When     []string // bajarilgan şartlar: WhenBot, WhenResult, ...
	Maybe    []string // aniqlab bölmagan şartlar: ularning nomi xato emas, ogohlantiriş
	Sections []string // skriptda öz nomi bilan körinadigan tabel qismlari
}

// Globals - şu joyda skriptga beriladigan nomlar (tabel qismlari bilan).
func (p ScriptPlace) Globals() []string {
	var out []string
	for _, it := range LangRef {
		if it.Kind == "global" && slices.Contains(it.Contexts, p.Context) && (it.When == "" || slices.Contains(p.When, it.When)) && !slices.Contains(out, it.Name) {
			out = append(out, it.Name)
		}
	}
	for _, s := range p.Sections {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

var whenText = map[string]string{
	WhenExtension: "faqat hujjat kengaytmasi (kind: document_extension) skriptida",
	WhenBot:       "faqat Telegram bot işlovçisida (app.yaml, telegram_bots: handler: Processor.<nom>)",
	WhenPhone:     "faqat telefon liniyasi işlovida (app.yaml, phone_lines: handler yoki tools)",
	WhenResult:    "faqat `result:` bölimi bor işlovda",
	WhenPrepare:   "faqat post_external.prepare skriptida",
	WhenFinish:    "faqat post_external.finish skriptida",
}

// whenMark - maslahatda kontekst yonidagi YAML kaliti: usiz "posting da bor" degan gap ikkinçi xatoga olib boradi.
var whenMark = map[string]string{WhenExtension: "document_extension", WhenBot: "telegram_bots", WhenPhone: "phone_lines", WhenResult: "result:",
	WhenPrepare: "prepare", WhenFinish: "finish"}

// CheckScriptAt - CheckScript, lekin nomlar place böyiça. Boşqa joyda bor nom - xato (bajarilişda aniq yiqiladi) va qayerda
// borligi aytiladi; heç qayerda yöq nom - avvalgidek ogohlantiriş. allSections - sxemadagi hamma tabel qismlari.
func CheckScriptAt(modules map[string]string, src string, place ScriptPlace, allSections []string) []ScriptProblem {
	prepare := schemaScript(modules)
	if place.Context == CtxMigration {
		prepare = func(src string) *tengo.Script { return newMigrationScript(src).Script }
	}
	return checkSource(prepare, src, place.Globals(), mainScriptFile, true, func(p *ScriptProblem) {
		if p.Name == "" {
			return
		}
		var ctxs []string
		when := ""
		for _, it := range LangRef {
			if it.Kind != "global" || it.Name != p.Name {
				continue
			}
			if slices.Contains(it.Contexts, place.Context) {
				when = it.When
			}
			for _, c := range it.Contexts {
				if it.When != "" {
					c += " (" + whenMark[it.When] + ")"
				}
				if !slices.Contains(ctxs, c) {
					ctxs = append(ctxs, c)
				}
			}
		}
		switch {
		case when != "":
			p.Message, p.Name, p.Warning = p.Name+" bu skriptda yöq: "+whenText[when], "", slices.Contains(place.Maybe, when)
		case len(ctxs) > 0:
			p.Contexts = ctxs
			p.Message = p.Name + " bu skriptda (" + place.Context + ") yöq, faqat bularda bor: " + strings.Join(ctxs, ", ")
		case slices.Contains(allSections, p.Name):
			p.Message, p.Name = sectionProblem(p.Name, place), ""
		default:
			p.Warning = true
		}
	})
}

func sectionProblem(name string, place ScriptPlace) string {
	switch place.Context {
	case CtxOnChange, CtxOpen:
		return "tabel qismi " + name + " bu skriptda nom bilan berilmaydi: section_rows(\"" + name + "\") işlating"
	case CtxFill:
		return "tabel qismi " + name + " manba hujjatda yöq (bu skriptda manba qismlari körinadi: " + sectionList(place) + ")"
	}
	return "tabel qismi " + name + " bu skriptda yöq (bor: " + sectionList(place) + ")"
}

func sectionList(place ScriptPlace) string {
	if len(place.Sections) == 0 {
		return "heç qaysi"
	}
	return strings.Join(place.Sections, ", ")
}
