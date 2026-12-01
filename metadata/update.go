package metadata

import (
	"sort"

	"github.com/Debetuz/irmoqdev/version"
)

// Yangilash ishlovchilari (B50b, 2026-12-01; 1C "ОбработчикиОбновления"): konfiguratsiyaning yangi relizi
// o'rnatilganda (bazadagi app versiyasi < yangi) mavjud ma'lumotni yangi tuzilmaga keltiruvchi ishlov BIR
// MARTA bajariladi. Tartib - versiya, keyin nom; har biri o'z tranzaksiyasida; bajarilgani bazada belgilanadi,
// xato bo'lsa keyingi ishga tushishda qayta urinadi (ishlov takroriy bajarilishga chidamli yozilishi kerak).
//
//	kind: update_handler
//	name: FillUnitCodes
//	version: "1.1.0"        # shu relizga o'tishda (app.yaml version) bajariladi
//	processor: FillUnitCodes # kind: processor (catalogs.<Nom>.add / .set, query.run, log)
//	params: {...}            # ishlov parametrlari (reglament ishi kabi shablonlar bilan)
type UpdateHandlerDef struct {
	Name      string
	Synonyms  LocalizedString
	Version   string
	Processor string
	Params    map[string]any
}

type rawUpdateHandler struct {
	Kind      string            `yaml:"kind"`
	Name      string            `yaml:"name"`
	Synonyms  map[string]string `yaml:"synonyms"`
	Version   string            `yaml:"version"`
	Processor string            `yaml:"processor"`
	Params    map[string]any    `yaml:"params"`
}

func parseUpdateHandler(el errorList, r rawUpdateHandler) *UpdateHandlerDef {
	if !checkObjectName(el, "name", "UpdateHandler", r.Name) {
		return nil
	}
	h := &UpdateHandlerDef{Name: r.Name, Synonyms: parseSynonyms(el, "synonyms", "UpdateHandler."+r.Name, r.Synonyms),
		Version: checkAppVersion(el, "UpdateHandler."+r.Name, r.Version), Processor: r.Processor, Params: r.Params}
	if r.Version == "" {
		el.addf("version", "UpdateHandler.%s: version majburiy (qaysi relizga o'tishda bajariladi)", r.Name)
	}
	if r.Processor == "" {
		el.addf("processor", "UpdateHandler.%s: processor majburiy", r.Name)
	}
	if h.Params == nil {
		h.Params = map[string]any{}
	}
	return h
}

func linkUpdateHandlers(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.UpdateHandlers) {
		h := reg.UpdateHandlers[name]
		fel := el.withFile(fileOf["UpdateHandler."+name])
		checkProcessorParams(fel, reg, "UpdateHandler."+name, h.Processor, h.Params)
		if reg.App != nil && reg.App.Version != "" && h.Version != "" && version.Compare(h.Version, reg.App.Version) > 0 {
			fel.addf("version", "UpdateHandler.%s: version %s konfiguratsiya relizidan (%s) yuqori - hech qachon bajarilmaydi", name, h.Version, reg.App.Version)
		}
	}
}

// checkProcessorParams - ishlov mavjud, parametrlar uning parametrlari va hammasi berilgan (reglament ishi
// va yangilash ishlovchisi uchun umumiy).
func checkProcessorParams(fel errorList, reg *SchemaRegistry, owner, processor string, params map[string]any) {
	p, ok := reg.Processors[processor]
	if !ok {
		if processor != "" {
			fel.addf("processor", "%s: Processor.%s topilmadi", owner, processor)
		}
		return
	}
	for _, k := range sortedKeys(params) {
		if _, ok := p.Param(k); !ok {
			fel.addf("params."+k, "%s: Processor.%s'da %q parametri yo'q", owner, p.Name, k)
		}
	}
	for _, f := range p.Params {
		if _, ok := params[f.Name]; !ok {
			fel.addf("params", "%s: Processor.%s parametri %q berilmagan (hamma parametr majburiy)", owner, p.Name, f.Name)
		}
	}
}

// UpdateHandlersBetween - (from, to] oralig'idagi ishlovchilar: versiya, keyin nom tartibida.
func (reg *SchemaRegistry) UpdateHandlersBetween(from, to string) []*UpdateHandlerDef {
	var out []*UpdateHandlerDef
	for _, h := range reg.UpdateHandlers {
		if version.Compare(h.Version, from) > 0 && version.Compare(h.Version, to) <= 0 {
			out = append(out, h)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if c := version.Compare(out[i].Version, out[j].Version); c != 0 {
			return c < 0
		}
		return out[i].Name < out[j].Name
	})
	return out
}
