package api

// Otladka nişonlari (O67): obyektning qaysi skripti, qaysi maʼlumot bilan bajariladi. Har skript haqiqiy çaqiruvdagi kontekstni
// oladi, lekin amalning özi bajarilmaydi: yozuv yoq, tranzaksiya va qulf oçilmaydi - skript töxtab turganda ham boşqa
// foydalanuvçilar şu hujjat bilan işlayveradi.

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Skript nomlari: YAML kalitlari, on_change va forma buyruği esa maydon yoki buyruq nomi bilan ("on_change:rows.item").
const (
	debugPosting  = "posting"
	debugOnChange = "on_change:"
	debugCommand  = "command:"
)

// debugScript - obyektdagi bitta skript. Input: kiritiladigan maʼlumot (debugInput) bilan işlaydi va yangi, hali saqlanmagan
// yozuv uçun ham bajariladi; aks holda bazadagi yozuv şart.
type debugScript struct {
	Name  string `json:"name"`
	Input bool   `json:"input"`
	src   string
}

func documentDebugScripts(doc *metadata.DocumentDef) []debugScript {
	list := []debugScript{
		{"before_write", true, doc.BeforeWrite},
		{"post_question", false, doc.PostQuestion},
		{"before_delete", false, doc.BeforeDelete},
		{"before_unpost", false, doc.BeforeUnpost},
		{"on_open", true, doc.OnOpen},
	}
	for _, key := range slices.Sorted(maps.Keys(doc.OnChange)) {
		list = append(list, debugScript{debugOnChange + key, true, doc.OnChange[key]})
	}
	for _, c := range doc.FormCommands {
		list = append(list, debugScript{debugCommand + c.Name, true, c.Script})
	}
	list = withSource(list)
	if doc.HasPostScript() { // skript faqat kengaytmada bölişi ham mumkin
		list = slices.Insert(list, 0, debugScript{debugPosting, false, doc.TengoScript})
	}
	return list
}

func catalogDebugScripts(cat *metadata.CatalogDef) []debugScript {
	return withSource([]debugScript{{"before_write", true, cat.BeforeWrite}, {"before_delete", false, cat.BeforeDelete}})
}

func withSource(list []debugScript) []debugScript {
	return slices.DeleteFunc(list, func(x debugScript) bool { return strings.TrimSpace(x.src) == "" })
}

// debugObject - sörovdagi obyekt va tanlangan skript.
type debugObject struct {
	doc     *metadata.DocumentDef
	cat     *metadata.CatalogDef
	proc    *metadata.ProcessorDef
	scripts []debugScript // işlovda böş: skripti bitta
	script  debugScript
}

// debugObject - script böş bölsa birinçi skript olinadi; hujjat yoki maʼlumotnomada skript umuman bölmasa script.Name böş.
func (s *Server) debugObject(kind, name, script string) (o debugObject, err error) {
	switch kind {
	case "document":
		if o.doc, err = s.lookupDocument(name); err == nil {
			o.scripts = documentDebugScripts(o.doc)
		}
	case "catalog":
		if o.cat, err = s.lookupCatalog(name); err == nil {
			o.scripts = catalogDebugScripts(o.cat)
		}
	case "processor":
		p, ok := s.reg().Processor(name)
		if !ok {
			return o, fmt.Errorf("%w: processor %q sxemada yo'q", storage.ErrNotFound, name)
		}
		o.proc, o.script.src = p, p.TengoScript
		return o, nil
	default:
		return o, fmt.Errorf("\"kind\" - \"document\", \"catalog\" yoki \"processor\" bo'lishi kerak")
	}
	if err != nil {
		return o, err
	}
	for _, x := range o.scripts {
		if script == "" || x.Name == script {
			o.script = x
			return o, nil
		}
	}
	if script != "" {
		err = fmt.Errorf("%w: %s %q da %q skripti yöq", storage.ErrNotFound, kind, name, script)
	}
	return o, err
}

// files - tanlangan skript, u ulagan modullar va (ötkazişda) hujjat kengaytmalari.
func (o debugObject) files(reg *metadata.SchemaRegistry) []businesslogic.DebugFile {
	out := []businesslogic.DebugFile{}
	if strings.TrimSpace(o.script.src) != "" {
		out = businesslogic.DebugFiles(reg, "", o.script.src)
	}
	if o.doc != nil && o.script.Name == debugPosting {
		for _, x := range o.doc.Extensions {
			if strings.TrimSpace(x.TengoScript) == "" { // faqat bosma şakl qöşadi
				continue
			}
			for _, f := range businesslogic.DebugFiles(reg, businesslogic.DebugExtensionPrefix+x.Name, x.TengoScript) {
				if !slices.ContainsFunc(out, func(g businesslogic.DebugFile) bool { return g.Name == f.Name }) {
					out = append(out, f)
				}
			}
		}
	}
	return out
}

// debugInput - yoziladigan yoki formadagi yozuv, API'dagi JSON şaklida. Row - on_change'da qator raqami, 1 dan.
type debugInput struct {
	Header   map[string]any              `json:"header"`
	Sections map[string][]map[string]any `json:"sections,omitempty"`
	Row      int                         `json:"row,omitempty"`
}

// section - on_change skripti qaysi qismda işlaydi ("" - sarlavhada).
func (x debugScript) section() string {
	if key, ok := strings.CutPrefix(x.Name, debugOnChange); ok {
		if sec, _, in := cutDot(key); in {
			return sec
		}
	}
	return ""
}

// debugTemplate - kiritiş uçun boşlanğiç maʼlumot: saqlangan yozuv yoki (id böş) böş maydonlar.
func (s *Server) debugTemplate(r *http.Request, o debugObject, id string) (*debugInput, error) {
	in := &debugInput{}
	if o.cat != nil {
		fields := map[string]any{}
		if id != "" {
			rec, err := s.existingRecord(r.Context(), postgres.CatalogTable(o.cat.Name), id)
			if err != nil {
				return nil, err
			}
			fields = rec
		}
		in.Header = debugFields(o.cat.Attributes, fields)
		return in, nil
	}
	header, sections := map[string]any{}, map[string][]map[string]any{}
	if id != "" {
		rec, secs, err := s.fetchOneState(r.Context(), o.doc, id)
		if err != nil {
			return nil, err
		}
		header, sections = rec.Fields, secs
	}
	in.Header = debugFields(append(slices.Clone(o.doc.HeaderFields), docDateField), header)
	in.Sections = map[string][]map[string]any{}
	for _, name := range o.doc.TabularOrder {
		in.Sections[name] = []map[string]any{}
		for _, row := range sections[name] {
			in.Sections[name] = append(in.Sections[name], debugFields(o.doc.TabularSections[name], row))
		}
	}
	if sec := o.script.section(); sec != "" {
		in.Row = 1
		if len(in.Sections[sec]) == 0 {
			in.Sections[sec] = append(in.Sections[sec], debugFields(o.doc.TabularSections[sec], nil))
		}
	}
	return in, nil
}

// debugFields - faqat eʼlon qilingan maydonlar; formula uçun ham qiymat beriladi (forma skripti uni köradi, yozişda eʼtiborsiz).
func debugFields(fields []metadata.FieldDef, vals map[string]any) map[string]any {
	out := make(map[string]any, len(fields))
	for _, f := range fields {
		v := vals[f.Name]
		switch x := v.(type) {
		case nil:
			if f.Type == metadata.TypeBool && !f.Optional {
				v = false
			}
		case time.Time:
			v = x.UTC().Format(time.RFC3339)
		}
		out[f.Name] = v
	}
	return expandChars(out, charFieldNames(fields))
}

// formValues - forma yuboradigan xom qiymatlar (app.js, rawValueOf): son ham matn, böş maydon - "".
func formValues(fields []metadata.FieldDef, vals map[string]any) map[string]any {
	out := jsonPlain(vals)
	for _, f := range fields {
		if v, ok := out[f.Name]; !ok || v == nil {
			out[f.Name] = map[bool]any{true: false, false: ""}[f.Type == metadata.TypeBool]
		}
	}
	return out
}

type debugStartRequest struct {
	Kind        string            `json:"kind"`
	Name        string            `json:"name"`
	Script      string            `json:"script"`
	ID          string            `json:"id"`
	Period      string            `json:"period"`
	Params      map[string]any    `json:"params"`
	Input       *debugInput       `json:"input"`
	Breakpoints []debugBreakpoint `json:"breakpoints"`
	StopOnEntry bool              `json:"stop_on_entry"`
	Measure     bool              `json:"measure"`
}

// debugRun - skriptni otladçik bilan bajaradi; r konteksti - sessiyaniki.
type debugRun func(r *http.Request, d businesslogic.Debugger) (any, error)

// debugPrepare - maʼlumotni öqiydi va tekşiradi (xato - sörov javobida), bajarişni qaytaradi.
func (s *Server) debugPrepare(r *http.Request, o debugObject, req debugStartRequest) (debugRun, error) {
	switch {
	case o.proc != nil:
		return s.debugProcessor(r, o.proc, req.Params)
	case o.script.Name == "":
		return nil, fmt.Errorf("%s: debugger uçun skript yöq", req.Name)
	case o.script.Input:
		if req.Input == nil {
			in, err := s.debugTemplate(r, o, req.ID)
			if err != nil {
				return nil, err
			}
			b, err := json.Marshal(in) // mijozdan kelgandagi turlar bilan (json.Number, RFC3339)
			if err == nil {
				dec := json.NewDecoder(strings.NewReader(string(b)))
				dec.UseNumber()
				err = dec.Decode(&req.Input)
			}
			if err != nil {
				return nil, err
			}
		}
		if req.Input.Header == nil {
			req.Input.Header = map[string]any{}
		}
		if o.script.Name == "before_write" {
			return s.debugWrite(r, o, req)
		}
		return s.debugForm(r, o, req)
	case o.cat != nil:
		rec, err := s.existingRecord(r.Context(), postgres.CatalogTable(o.cat.Name), req.ID)
		if err != nil {
			return nil, err
		}
		return s.debugBefore(catalogDelete(o.cat, req.ID, rec)), nil
	}
	header, sections, err := s.fetchOneState(r.Context(), o.doc, req.ID)
	if err != nil {
		return nil, err
	}
	period, err := s.debugPeriod(o.doc, req.Period, docDateOf(header.Fields))
	if err != nil {
		return nil, err
	}
	switch o.script.Name {
	case debugPosting:
		in := posting.Input{Document: o.doc, DocumentID: header.ID, Period: period, Operative: isOperative(period, s.now()), Header: header.Fields, Sections: sections}
		reg := s.reg()
		return func(r *http.Request, d businesslogic.Debugger) (any, error) {
			res, err := posting.DebugRun(r.Context(), reg, s.Store, in, d)
			if err != nil {
				return nil, err
			}
			return map[string]any{"movements": res.Movements, "entries": res.Entries, "records": res.Records, "calculations": res.Calcs, "messages": res.Messages}, nil
		}, nil
	case "post_question":
		header.Fields[metadata.DocumentDateColumn] = period
		return func(r *http.Request, d businesslogic.Debugger) (any, error) {
			c := questionCall(o.doc, header.ID, header.Fields, sections)
			c.debug = d
			res, err := s.runHook(r, businesslogic.RunPostQuestion, c)
			if err != nil {
				return nil, err
			}
			return map[string]any{"question": res.Question}, nil
		}, nil
	}
	return s.debugBefore(storedDocCall(o.doc, o.script.src, header.ID, header.Fields, sections)), nil
}

// debugPeriod - sörovdagi davr, bölmasa hujjat sanasi (ötkaziş kabi), u ham bölmasa hozir.
func (s *Server) debugPeriod(doc *metadata.DocumentDef, asked string, date time.Time) (time.Time, error) {
	if asked != "" {
		p, err := time.Parse(time.RFC3339, asked)
		if err != nil {
			return p, fmt.Errorf("\"period\" RFC3339 sifatida tahlil qilinmadi: %w", err)
		}
		return p.UTC(), nil
	}
	if date.IsZero() {
		return s.now().UTC(), nil
	}
	return date, nil
}

func (s *Server) debugBefore(c hookCall) debugRun {
	return func(r *http.Request, d businesslogic.Debugger) (any, error) {
		c.debug = d
		msgs, err := s.before(r, c)
		if err != nil {
			return nil, err
		}
		return map[string]any{"messages": msgs}, nil
	}
}

func (s *Server) debugWrite(r *http.Request, o debugObject, req debugStartRequest) (debugRun, error) {
	var c hookCall
	isNew := req.ID == ""
	if o.cat != nil {
		if isNew {
			if err := catalogCreateDefaults(o.cat, req.Input.Header, nil); err != nil {
				return nil, err
			}
		}
		fields, err := coerceFields(fieldMap(o.cat.Attributes), req.Input.Header)
		if err == nil {
			c, err = s.catalogWrite(r.Context(), o.cat, req.ID, isNew, fields)
		}
		if err != nil {
			return nil, err
		}
	} else {
		header, err := coerceDocumentHeader(o.doc, req.Input.Header)
		if err != nil {
			return nil, err
		}
		sections, err := coerceDocumentSections(o.doc, req.Input.Sections)
		if err == nil {
			c, err = s.documentWrite(r.Context(), o.doc, req.ID, isNew, header, sections)
		}
		if err != nil {
			return nil, err
		}
	}
	return func(r *http.Request, d businesslogic.Debugger) (any, error) {
		c.debug = d
		set, msgs, err := s.runBeforeWrite(r, c)
		if err != nil {
			return nil, err
		}
		return map[string]any{"set": set, "messages": msgs}, nil
	}, nil
}

func (s *Server) debugForm(r *http.Request, o debugObject, req debugStartRequest) (debugRun, error) {
	doc := o.doc
	if req.ID != "" {
		rec, err := s.fetchHeader(r.Context(), doc, req.ID)
		if err != nil {
			return nil, err
		}
		req.ID = rec.ID
	}
	header := formValues(append(slices.Clone(doc.HeaderFields), docDateField), req.Input.Header)
	sections := map[string][]map[string]any{}
	for name, rows := range req.Input.Sections {
		sections[name] = make([]map[string]any, len(rows))
		for i, row := range rows {
			sections[name][i] = formValues(doc.TabularSections[name], row)
		}
	}
	fc := businesslogic.OnChangeContext{Section: o.script.section()}
	if name, ok := strings.CutPrefix(o.script.Name, debugCommand); ok {
		c, _ := doc.FormCommand(name)
		fc.Timer = c.Every > 0
	}
	switch {
	case o.script.Name == "on_open":
		fc.Open, fc.ID = true, req.ID
	case fc.Section != "":
		rows := sections[fc.Section]
		if req.Input.Row < 1 || req.Input.Row > len(rows) {
			return nil, fmt.Errorf("\"row\" - %q qismidagi qator raqami, 1 dan %d gaça", fc.Section, len(rows))
		}
		fc.Row = rows[req.Input.Row-1]
	}
	return func(r *http.Request, d businesslogic.Debugger) (any, error) {
		fc.User, fc.Ctx, fc.Debug = principalName(r), r.Context(), d
		return s.formScript(r, doc, o.script.src, header, sections, fc)
	}, nil
}

func (s *Server) debugProcessor(r *http.Request, p *metadata.ProcessorDef, raw map[string]any) (debugRun, error) {
	params, err := processorParams(p, raw)
	if err != nil {
		return nil, err
	}
	reg := s.reg()
	consts, err := posting.LoadConstants(r.Context(), reg, s.Store)
	if err != nil {
		return nil, err
	}
	return func(r *http.Request, d businesslogic.Debugger) (any, error) {
		ctx := r.Context()
		res, err := businesslogic.RunProcessor(reg, businesslogic.ProcessorContext{Ctx: ctx, Processor: p, Params: params, Query: s.scriptQuery(ctx),
			QueryPrivileged: s.scriptQueryPrivileged(ctx), Constants: consts, Debug: d, OneC: s.scriptOneC(ctx), Endpoints: s.scriptEndpoints(ctx),
			Mail: s.scriptMail(ctx), AI: s.scriptAI(ctx)})
		if err != nil {
			return nil, err
		}
		return map[string]any{"log": res.Log, "creates": res.Creates, "updates": res.Updates, "documents": res.Documents, "messages": res.Messages}, nil
	}, nil
}
