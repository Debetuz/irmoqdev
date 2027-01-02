package metadata

import (
	"slices"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
)

// Telefon roboti (O148). `kind: app` da:
//
//	phone_lines:
//	  - name: sales
//	    handler: Processor.PhoneCall      # call.event: "start" - körsatma (call.start), "end" - yakun
//	    role: PhoneRobot                  # asboblar faqat şu rol körgan narsani köradi va faqat u ruxsat bergan qoralamani tuzadi
//	    languages: [uz-Cyrl, ru]          # birinçisi - salomlaşiş tili
//	    speech_language: uz-UZ            # SI ovozi uçun nutq kodi (ixtiyoriy)
//	    prices: {audio_in: "3", text_in: "0.75", audio_out: "12", text_out: "4.5"}   # 1 mln token, $; sozlamada özgaradi
//	    tools:
//	      - processor: PhoneFind
//	        description: "..."            # SI asbobni şu tavsif böyiça tanlaydi
//	      - processor: PhoneQuote
//	        description: "..."
//	        rows: [{name: item, type: ref, ref: Catalog.Items}, {name: quantity, type: decimal, precision: 15, scale: 3}]
//	        offer: true                   # natijasi - mijozga aytiladigan taklif (call.offer)
//	      - processor: PhoneOrder
//	        description: "..."
//	        needs_offer: true             # faqat mijoz aytilgan taklifga javob bergandan keyin; qoralama şu yerda yoziladi
//
// Sxema nima sotilişi va qanday yozilişini aytadi; SIP login, SI kaliti va çeklovlar - administrator sozlamasida (bazada,
// şifrlangan). Asbobga berilgan `type: ref` qiymatini SI qisqa raqam bilan beradi (call.ref), bazadagi id ni körmaydi.

// PhoneLineDef - bitta telefon liniyasi.
type PhoneLineDef struct {
	Name     string
	Synonyms LocalizedString
	// Handler - qönğiroq boşi va oxirida bajariladigan işlov nomi.
	Handler string
	// Role - robotning huquqi: söroviga ham, tuzadigan hujjatiga ham şu rol qöllanadi.
	Role           string
	Languages      []string
	SpeechLanguage string
	Prices         PhonePrices
	Tools          []PhoneToolDef
}

// PhoneToolDef - SI çaqiradigan asbob: işlov nomi asbob nomi, işlovning `params:` i uning oddiy argumentlari.
type PhoneToolDef struct {
	Processor   string
	Description string
	// Rows - qatorli argument (`call.rows`); böş - yöq.
	Rows []FieldDef
	// Offer - natijasi mijozga aytiladigan taklif; NeedsOffer - taklif aytilib, mijoz javob bergandan keyingina bajariladi.
	Offer, NeedsOffer bool
}

// PhonePrices - 1 mln token narxi (decimal matn; böş - nomaʼlum).
type PhonePrices struct {
	AudioIn  string `json:"audio_in" yaml:"audio_in"`
	TextIn   string `json:"text_in" yaml:"text_in"`
	AudioOut string `json:"audio_out" yaml:"audio_out"`
	TextOut  string `json:"text_out" yaml:"text_out"`
}

// Check - har qiymat manfiy bölmagan decimal.
func (p PhonePrices) Check() (field string, ok bool) {
	for _, x := range []struct{ name, v string }{{"audio_in", p.AudioIn}, {"text_in", p.TextIn}, {"audio_out", p.AudioOut}, {"text_out", p.TextOut}} {
		if x.v == "" {
			continue
		}
		if d, err := decimal.NewFromString(x.v); DecimalTextOK(x.v) != nil || err != nil || d.IsNegative() {
			return x.name, false
		}
	}
	return "", true
}

// PhoneEndCall - platformaning öz asbobi: suhbatni tugatiş.
const PhoneEndCall = "end_call"

const (
	phoneMaxTools   = 20
	phoneMaxColumns = 20
)

type rawPhoneLine struct {
	Name           string            `yaml:"name"`
	Synonyms       map[string]string `yaml:"synonyms"`
	Handler        string            `yaml:"handler"`
	Role           string            `yaml:"role"`
	Languages      []string          `yaml:"languages"`
	SpeechLanguage string            `yaml:"speech_language"`
	Prices         PhonePrices       `yaml:"prices"`
	Tools          []rawPhoneTool    `yaml:"tools"`
}

type rawPhoneTool struct {
	Processor   string     `yaml:"processor"`
	Description string     `yaml:"description"`
	Rows        []rawField `yaml:"rows"`
	Offer       bool       `yaml:"offer"`
	NeedsOffer  bool       `yaml:"needs_offer"`
}

func parsePhoneLines(el errorList, raw []rawPhoneLine) []PhoneLineDef {
	var out []PhoneLineDef
	seen := map[string]bool{}
	for i, r := range raw {
		name := strings.TrimSpace(r.Name)
		path := "phone_lines[" + strconv.Itoa(i) + "]"
		if !oneCSourceNameRe.MatchString(name) {
			el.addf(path+".name", "App: phone_lines[%d].name %q - lotin harf bilan boşlanadigan identifikator bölişi kerak (masalan sales)", i, r.Name)
			continue
		}
		if seen[strings.ToLower(name)] {
			el.addf(path+".name", "App: phone_lines: %q nomi takrorlanmoqda", name)
			continue
		}
		seen[strings.ToLower(name)] = true
		p := PhoneLineDef{Name: name, Synonyms: parseSynonyms(el, path+".synonyms", "App", r.Synonyms), Role: strings.TrimSpace(r.Role),
			SpeechLanguage: strings.TrimSpace(r.SpeechLanguage), Prices: r.Prices}
		var ok bool
		if p.Handler, ok = strings.CutPrefix(strings.TrimSpace(r.Handler), "Processor."); !ok || p.Handler == "" {
			el.addf(path+".handler", "App: phone_lines.%s: handler %q - Processor.<Nom> bölişi kerak", name, r.Handler)
		}
		if p.Role == "" {
			el.addf(path+".role", "App: phone_lines.%s: role majburiy - robot notaniş odam bilan gaplaşadi, unga faqat şu rol körgan maʼlumot beriladi", name)
		}
		if p.SpeechLanguage != "" && !synonymLangRe.MatchString(p.SpeechLanguage) {
			el.addf(path+".speech_language", "App: phone_lines.%s: speech_language %q notöğri (masalan uz-UZ, ru-RU)", name, r.SpeechLanguage)
		}
		if f, ok := p.Prices.Check(); !ok {
			el.addf(path+".prices", "App: phone_lines.%s: prices.%s - manfiy bölmagan decimal matn kerak (masalan \"0.75\")", name, f)
		}
		if len(r.Languages) == 0 {
			el.addf(path+".languages", "App: phone_lines.%s: languages böş (masalan [uz-Cyrl, ru])", name)
		}
		for _, l := range r.Languages {
			l = strings.TrimSpace(l)
			switch {
			case !synonymLangRe.MatchString(l):
				el.addf(path+".languages", "App: phone_lines.%s: languages - til belgisi notöğri: %q (masalan uz-Cyrl, uz-Latn, ru, en)", name, l)
			case slices.Contains(p.Languages, l):
				el.addf(path+".languages", "App: phone_lines.%s: languages - %q takrorlanmoqda", name, l)
			default:
				p.Languages = append(p.Languages, l)
			}
		}
		p.Tools = parsePhoneTools(el, path, name, r.Tools)
		out = append(out, p)
	}
	return out
}

func parsePhoneTools(el errorList, path, line string, raw []rawPhoneTool) []PhoneToolDef {
	var out []PhoneToolDef
	offer, needs := false, ""
	if len(raw) > phoneMaxTools {
		el.addf(path+".tools", "App: phone_lines.%s: asboblar %d tadan oşmasin - köp asbobda SI adaşadi", line, phoneMaxTools)
		return nil
	}
	for i, r := range raw {
		tp := path + ".tools[" + strconv.Itoa(i) + "]"
		t := PhoneToolDef{Processor: strings.TrimPrefix(strings.TrimSpace(r.Processor), "Processor."), Description: strings.TrimSpace(r.Description), Offer: r.Offer, NeedsOffer: r.NeedsOffer}
		where := "App: phone_lines." + line + ": " + t.Processor
		if t.Processor == "" || strings.EqualFold(t.Processor, PhoneEndCall) {
			el.addf(tp+".processor", "App: phone_lines.%s: tools[%d].processor %q - işlov nomi kerak", line, i, r.Processor)
			continue
		}
		if slices.ContainsFunc(out, func(x PhoneToolDef) bool { return strings.EqualFold(x.Processor, t.Processor) }) {
			el.addf(tp+".processor", "%s asbobi takrorlanmoqda", where)
			continue
		}
		if n := len([]rune(t.Description)); n == 0 || n > 1000 {
			el.addf(tp+".description", "%s: description majburiy, 1000 belgigaça - SI asbobni şu tavsif böyiça tanlaydi", where)
		}
		if t.Offer && t.NeedsOffer {
			el.addf(tp+".needs_offer", "%s: offer va needs_offer birga bölmaydi: avval taklif aytiladi, yoziş esa alohida asbobda", where)
		}
		if t.Rows = parseFields(el, tp+".rows", r.Rows); len(t.Rows) > phoneMaxColumns {
			el.addf(tp+".rows", "%s: rows ustunlari %d tadan oşmasin", where, phoneMaxColumns)
		}
		offer = offer || t.Offer
		if t.NeedsOffer {
			needs = tp
		}
		out = append(out, t)
	}
	if needs != "" && !offer {
		el.addf(needs+".needs_offer", "App: phone_lines.%s: needs_offer bor, lekin offer: true asbobi yöq - mijozga aytiladigan taklif qayerdan keladi?", line)
	}
	return out
}

// phoneFieldOK - telefonda aytiladigan argument turlari. Sana, fayl va hujjat havolasi yöq: SI ularni işonçli töldira olmaydi.
func phoneFieldOK(f FieldDef) bool {
	switch f.Type {
	case TypeString:
		return f.Format == ""
	case TypeInt64, TypeDecimal, TypeBool, TypeEnum:
		return true
	case TypeRef:
		return strings.HasPrefix(f.RefTarget, "Catalog.")
	}
	return false
}

// linkPhoneLines - işlov, rol va havolalar borligi.
func linkPhoneLines(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	if reg.App == nil {
		return
	}
	fel := el.withFile(fileOf["App.app"])
	for _, l := range reg.App.PhoneLines {
		where := "App: phone_lines." + l.Name
		if r, ok := reg.Roles[l.Role]; !ok && l.Role != "" {
			fel.addf("phone_lines", "%s: role %q - bunday rol yöq", where, l.Role)
		} else if ok && len(r.hidden) > 0 {
			fel.addf("phone_lines", "%s: %s rolida hidden_fields bor - skript sörovi uni qöllamaydi, himoya bordek körinadi. Maydonni skriptda öqimang yoki obyektga read bermang", where, l.Role)
		}
		check := func(name string) *ProcessorDef {
			p, ok := reg.Processor(name)
			switch {
			case !ok:
				fel.addf("phone_lines", "%s: %q - bunday işlov yöq", where, name)
				return nil
			case len(p.Result) > 0 || p.Background || p.AITool != nil:
				fel.addf("phone_lines", "%s: %s işlovida result, background va ai_tool bölmaydi - u faqat telefon suhbatida bajariladi", where, name)
			case reg.BotOfHandler(name) != nil:
				fel.addf("phone_lines", "%s: %s - Telegram boti işlovçisi, telefon uçun alohida işlov kerak", where, name)
			}
			return p
		}
		if p := check(l.Handler); p != nil && len(p.Params) > 0 {
			fel.addf("phone_lines", "%s: handler işlovi parametrsiz bölişi kerak (qönğiroq `call` orqali keladi)", where)
		}
		for _, t := range l.Tools {
			if strings.EqualFold(t.Processor, l.Handler) {
				fel.addf("phone_lines", "%s: %s ham handler, ham asbob bölmaydi", where, t.Processor)
				continue
			}
			p := check(t.Processor)
			if p == nil {
				continue
			}
			for _, f := range slices.Concat(p.Params, t.Rows) {
				if !phoneFieldOK(f) {
					fel.addf("phone_lines", "%s: %s.%s - telefonda faqat string, int, decimal, bool, enum va Catalog havolasi bölişi mumkin", where, t.Processor, f.Name)
				}
			}
			for _, f := range t.Rows {
				if c, ok := strings.CutPrefix(f.RefTarget, "Catalog."); ok && f.Type == TypeRef {
					if _, ok := reg.Catalog(c); !ok {
						fel.addf("phone_lines", "%s: %s.rows.%s: %q - bunday maʼlumotnoma yöq", where, t.Processor, f.Name, f.RefTarget)
					}
				}
			}
		}
	}
}

// PhoneLines - eʼlon qilingan liniyalar.
func (r *SchemaRegistry) PhoneLines() []PhoneLineDef {
	if r == nil || r.App == nil {
		return nil
	}
	return r.App.PhoneLines
}

// PhoneLine - nomi böyiça (katta-kiçik harf farqsiz); yöq bölsa nil.
func (r *SchemaRegistry) PhoneLine(name string) *PhoneLineDef {
	for i, l := range r.PhoneLines() {
		if strings.EqualFold(l.Name, name) {
			return &r.App.PhoneLines[i]
		}
	}
	return nil
}

// PhoneLineOf - işlov qaysi liniyaniki (handler yoki asbob); nil - telefonga aloqasi yöq. Bunday işlov menyuda körinmaydi va
// qölda işga tuşmaydi: `call` faqat suhbatda bor.
func (r *SchemaRegistry) PhoneLineOf(processor string) *PhoneLineDef {
	for i, l := range r.PhoneLines() {
		if strings.EqualFold(l.Handler, processor) || slices.ContainsFunc(l.Tools, func(t PhoneToolDef) bool { return strings.EqualFold(t.Processor, processor) }) {
			return &r.App.PhoneLines[i]
		}
	}
	return nil
}
