package api

import (
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/version"
)

// OpenAPI 3.0 tavsifi (2026-12-01, B6; OneBase rest-api-v2 "OpenAPI"): sxemadan avtomatik —
// ma'lumotnomalar va hujjatlar CRUD, o'tkazish/bekor qilish, registrlar, hisobotlar.
// Decimal — matn (aniqlik, AGENTS.md qoida 1), havola — uuid matni.
//
//	GET /api/v1/openapi.json

func oaField(p *principal, f metadata.FieldDef) map[string]any {
	syn := pickSyn(f.Synonyms, "ru", "")
	m := map[string]any{}
	switch f.Type {
	case metadata.TypeDecimal:
		m["type"], m["pattern"] = "string", `^-?\d+(\.\d+)?$`
		m["description"] = "decimal (matn), aniqlik " + itoa(f.Precision) + "," + itoa(f.Scale)
	case metadata.TypeInt64:
		m["type"], m["format"] = "integer", "int64"
	case metadata.TypeBool:
		m["type"] = "boolean"
	case metadata.TypeTimestamp:
		m["type"], m["format"] = "string", "date-time"
	case metadata.TypeEnum:
		m["type"], m["enum"] = "string", f.Values
	case metadata.TypeRef:
		m["type"], m["format"] = "string", "uuid"
		if oaRefVisible(p, f.RefTarget) {
			m["description"] = "havola: " + f.RefTarget
		}
	default:
		m["type"] = "string"
		if f.Length > 0 {
			m["maxLength"] = f.Length
		}
	}
	if syn != "" {
		if d, ok := m["description"].(string); ok {
			m["description"] = syn + " — " + d
		} else {
			m["description"] = syn
		}
	}
	if f.Optional {
		m["nullable"] = true
	}
	return m
}

func itoa(n int) string { return strconv.Itoa(n) }

// oaRefVisible - havola nişonining nomi: öqiş huquqi yöq obyekt nomi maydon tavsifida ham berilmaydi.
func oaRefVisible(p *principal, target string) bool {
	kind, name, _ := strings.Cut(target, ".")
	group, ok := map[string]string{"Catalog": metadata.PermCatalogs, "Document": metadata.PermDocuments, "ChartOfAccounts": metadata.PermCharts}[kind]
	return !ok || p.can(group, name, metadata.ActionRead)
}

func oaObject(p *principal, fields []metadata.FieldDef) map[string]any {
	props := map[string]any{}
	var req []string
	for _, f := range fields {
		props[f.Name] = oaField(p, f)
		if !f.Optional {
			req = append(req, f.Name)
		}
	}
	o := map[string]any{"type": "object", "properties": props}
	if len(req) > 0 {
		o["required"] = req
	}
	return o
}

func oaRef(name string) map[string]any { return map[string]any{"$ref": "#/components/schemas/" + name} }

func oaJSON(schema any) map[string]any {
	return map[string]any{"content": map[string]any{"application/json": map[string]any{"schema": schema}}}
}

func oaOp(tag, summary string, params []any, body any, ok string, okSchema any) map[string]any {
	op := map[string]any{"tags": []string{tag}, "summary": summary, "responses": map[string]any{}}
	resp := map[string]any{"description": "OK"}
	if okSchema != nil {
		resp = map[string]any{"description": "OK", "content": map[string]any{"application/json": map[string]any{"schema": okSchema}}}
	}
	op["responses"].(map[string]any)[ok] = resp
	op["responses"].(map[string]any)["default"] = map[string]any{"description": "Xato", "content": map[string]any{"application/json": map[string]any{"schema": oaRef("Error")}}}
	if len(params) > 0 {
		op["parameters"] = params
	}
	if body != nil {
		op["requestBody"] = map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": body}}}
	}
	return op
}

func oaQuery(name, desc, typ string) map[string]any {
	return map[string]any{"name": name, "in": "query", "required": false, "description": desc, "schema": map[string]any{"type": typ}}
}

// oaQueryOp - sörov tili (query_lang.go): parametr oddiy qiymat, `IN (&Ids)` uçun massiv yoki `FROM &Rows(...)` uçun qatorlar jadvali.
func oaQueryOp() map[string]any {
	str, obj := map[string]any{"type": "string"}, map[string]any{"type": "object"}
	list := func(items any) map[string]any { return map[string]any{"type": "array", "items": items} }
	params := map[string]any{"type": "object", "additionalProperties": true,
		"description": "&Nom -> qiymat: decimal va sana (RFC3339) - matn, butun son - son; IN (&Ids) uçun massiv; FROM &Rows(ustun tur, ...) uçun obyektlar massivi"}
	body := map[string]any{"type": "object", "required": []string{"query"}, "properties": map[string]any{"query": str, "params": params, "max_rows": map[string]any{"type": "integer"}}}
	op := oaOp("Query", "Sörov tili (faqat öqiş)", nil, body, "200", map[string]any{"type": "object", "properties": map[string]any{
		"columns": list(map[string]any{"type": "object", "properties": map[string]any{"name": str, "type": str}}),
		"rows":    list(list(map[string]any{})), "totals": obj, "hints": list(obj)}})
	example := func(summary, q string, params map[string]any) map[string]any {
		return map[string]any{"summary": summary, "value": map[string]any{"query": q, "params": params}}
	}
	// Misollar hamma konfiguratsiyada işlasin: jadval örniga parametrdagi qatorlar.
	const from = "SELECT r.n FROM &Rows(n int) AS r"
	rows := []any{map[string]any{"n": 1}, map[string]any{"n": 2}}
	op["requestBody"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["examples"] = map[string]any{
		"scalar": example("Oddiy qiymat", from+" WHERE r.n = &N", map[string]any{"Rows": rows, "N": 1}),
		"list":   example("Massiv", from+" WHERE r.n IN (&List)", map[string]any{"Rows": rows, "List": []int{1, 2}}),
		"rows":   example("Qatorlar jadvali", "SELECT SUM(r.qty) AS qty FROM &Rows(item string, qty decimal(15,3)) AS r", map[string]any{"Rows": []any{map[string]any{"item": "A", "qty": "2.500"}}}),
	}
	return op
}

var oaIDParam = map[string]any{"name": "id", "in": "path", "required": true, "schema": map[string]any{"type": "string", "format": "uuid"}}

// oaVisible - yaşirin maydonlarsiz röyxat.
func oaVisible(fields []metadata.FieldDef, hidden map[string]bool) []metadata.FieldDef {
	if len(hidden) == 0 {
		return fields
	}
	return slices.DeleteFunc(slices.Clone(fields), func(f metadata.FieldDef) bool { return hidden[f.Name] })
}

// handleOpenAPI - tavsif foydalanuvçining huquqi böyiça (O134): u çaqira olmaydigan amal, obyekt va yaşirin maydonning nomi
// ham berilmaydi (/metadata dagidek).
func (s *Server) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	reg, p := s.reg(), principalOf(r)
	type guarded struct {
		method, action string
		op             map[string]any
	}
	paths := map[string]any{}
	schemas := map[string]any{
		"Error": map[string]any{"type": "object", "properties": map[string]any{"error": map[string]any{"type": "string"}, "code": map[string]any{"type": "string"}}},
	}
	// add - faqat ruxsat etilgan amallar; bittasi ham bölmasa yöl yozilmaydi.
	add := func(path, group, object string, ops ...guarded) {
		item := map[string]any{}
		for _, o := range ops {
			if p.can(group, object, o.action) {
				item[o.method] = o.op
			}
		}
		if len(item) > 0 {
			paths[path] = item
		}
	}
	list := []any{oaQuery("limit", "sahifa hajmi", "integer"), oaQuery("offset", "siljish", "integer"), oaQuery("q", "matn maydonlari bo'yicha qidiruv", "string"), oaQuery("order", "asc | desc", "string")}

	for _, n := range slices.Sorted(maps.Keys(reg.Catalogs)) {
		c := reg.Catalogs[n]
		if !p.can(metadata.PermCatalogs, n, metadata.ActionRead) && !p.can(metadata.PermCatalogs, n, metadata.ActionWrite) {
			continue
		}
		sn := "Catalog_" + n
		hidden, locked := p.hiddenSet(metadata.PermCatalogs, n), p.lockedSet(metadata.PermCatalogs, n)
		schemas[sn] = oaObject(p, oaVisible(c.Attributes, hidden))
		in := sn // yoziş tanasi: öqiş va yoziş huquqi boşqa-boşqa rollardan kelsa, maydonlari ham farq qiladi
		if !maps.Equal(hidden, locked) {
			in = sn + ".input" // nuqta: obyekt nomida bölmaydi
			schemas[in] = oaObject(p, oaVisible(c.Attributes, locked))
		}
		tag := "Catalog." + n
		item := map[string]any{"allOf": []any{oaRef(sn), map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string", "format": "uuid"}, "version": map[string]any{"type": "integer"}, "deleted": map[string]any{"type": "boolean"}}}}}
		add("/api/v1/catalogs/"+n, metadata.PermCatalogs, n,
			guarded{"get", metadata.ActionRead, oaOp(tag, "Ro'yxat", list, nil, "200", map[string]any{"type": "array", "items": item})},
			guarded{"post", metadata.ActionWrite, oaOp(tag, "Yaratish", nil, oaRef(in), "201", item)})
		add("/api/v1/catalogs/"+n+"/{id}", metadata.PermCatalogs, n,
			guarded{"get", metadata.ActionRead, oaOp(tag, "Olish", []any{oaIDParam}, nil, "200", item)},
			guarded{"put", metadata.ActionWrite, oaOp(tag, "Yangilash (version majburiy)", []any{oaIDParam}, map[string]any{"type": "object", "properties": map[string]any{"version": map[string]any{"type": "integer"}}}, "200", item)})
	}
	for _, n := range slices.Sorted(maps.Keys(reg.Documents)) {
		d := reg.Documents[n]
		if !slices.ContainsFunc([]string{metadata.ActionRead, metadata.ActionWrite, metadata.ActionPost, metadata.ActionUnpost}, func(a string) bool {
			return p.can(metadata.PermDocuments, n, a)
		}) {
			continue
		}
		sn := "Document_" + n
		secs := map[string]any{}
		for _, sec := range d.TabularOrder {
			secs[sec] = map[string]any{"type": "array", "items": oaObject(p, d.TabularSections[sec])}
		}
		body := func(hidden map[string]bool) map[string]any {
			b := map[string]any{"header": oaObject(p, oaVisible(d.HeaderFields, hidden)), "sections": map[string]any{"type": "object", "properties": secs}}
			if d.IncompleteDrafts { // api/draft.go: belgi bölmasa sxemadagi `required` avvalgidek talab qilinadi
				b["incomplete"] = map[string]any{"type": "boolean", "description": "true - majburiy maydonlari böş qoralamani saqlaş (yangi va mavjud hujjatda); ötkazişda hammasi talab qilinadi"}
			}
			return map[string]any{"type": "object", "properties": b}
		}
		hidden, locked := p.hiddenSet(metadata.PermDocuments, n), p.lockedSet(metadata.PermDocuments, n)
		schemas[sn] = body(hidden)
		in := sn
		if !maps.Equal(hidden, locked) {
			in = sn + ".input" // nuqta: obyekt nomida bölmaydi
			schemas[in] = body(locked)
		}
		tag := "Document." + n
		period := map[string]any{"type": "object", "required": []string{"period"}, "properties": map[string]any{"period": map[string]any{"type": "string", "format": "date-time"}}}
		add("/api/v1/documents/"+n, metadata.PermDocuments, n,
			guarded{"get", metadata.ActionRead, oaOp(tag, "Ro'yxat", list, nil, "200", map[string]any{"type": "array", "items": map[string]any{"type": "object"}})},
			guarded{"post", metadata.ActionWrite, oaOp(tag, "Yaratish (raqam avtomatik)", nil, oaRef(in), "201", map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string"}}})})
		add("/api/v1/documents/"+n+"/{id}", metadata.PermDocuments, n,
			guarded{"get", metadata.ActionRead, oaOp(tag, "Olish", []any{oaIDParam}, nil, "200", oaRef(sn))},
			guarded{"put", metadata.ActionWrite, oaOp(tag, "Yangilash (o'tkazilmagan)", []any{oaIDParam}, oaRef(in), "200", nil)})
		add("/api/v1/documents/"+n+"/{id}/post", metadata.PermDocuments, n,
			guarded{"post", metadata.ActionPost, oaOp(tag, "O'tkazish", []any{oaIDParam}, period, "200", map[string]any{"type": "object"})})
		unpost := oaOp(tag, "O'tkazishni bekor qilish", []any{oaIDParam}, nil, "204", nil)
		unpost["responses"].(map[string]any)["200"] = map[string]any{"description": "Bekor qilindi, oldingi sanalarda qoldiq minusga tuşdi (warnings)", "content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"type": "object"}}}}
		add("/api/v1/documents/"+n+"/{id}/unpost", metadata.PermDocuments, n, guarded{"post", metadata.ActionUnpost, unpost})
	}
	for _, n := range slices.Sorted(maps.Keys(reg.Registers)) {
		rg := reg.Registers[n]
		if !p.can(metadata.PermRegisters, n, metadata.ActionRead) {
			continue
		}
		tag := "Register." + n
		var dims []any
		for _, d := range rg.Dimensions {
			dims = append(dims, oaQuery(d.Name, "o'lchov filtri", "string"))
		}
		paths["/api/v1/registers/"+n] = map[string]any{"get": oaOp(tag, "Harakatlar", append(slices.Clone(list[:2]), dims...), nil, "200", map[string]any{"type": "array", "items": map[string]any{"type": "object"}})}
		if rg.Kind == metadata.KindBalance {
			paths["/api/v1/registers/"+n+"/balances"] = map[string]any{"get": oaOp(tag, "Qoldiqlar", append([]any{oaQuery("as_of", "sana (RFC3339)", "string"), oaQuery("hide_zero", "nolni yashirish", "boolean")}, dims...), nil, "200", map[string]any{"type": "array", "items": map[string]any{"type": "object"}})}
		}
	}
	for _, n := range slices.Sorted(maps.Keys(reg.Reports)) {
		rp := reg.Reports[n]
		if !p.can(metadata.PermReports, n, metadata.ActionRun) || !s.reportOpen(p, rp) {
			continue
		}
		var ps []any
		for _, qp := range rp.QueryParams() {
			ps = append(ps, oaQuery(qp.Name, "so'rov parametri", "string"))
		}
		ps = append(ps, oaQuery("format", "xlsx — Excel fayl", "string"))
		paths["/api/v1/reports/"+n] = map[string]any{"get": oaOp("Report."+n, pickSyn(rp.Synonyms, "ru", n), ps, nil, "200", map[string]any{"type": "object"})}
	}
	if p.canQuery() {
		paths["/api/v1/query"] = map[string]any{"post": oaQueryOp()}
	}
	// HTTP servislar: har ishlovchi — o'z yo'li ({nom} — path parametr), tana erkin JSON.
	for _, n := range slices.Sorted(maps.Keys(reg.HTTPServices)) {
		hs := reg.HTTPServices[n]
		if !p.can(metadata.PermHTTPServices, n, metadata.ActionRun) || p.restricted() { // handleHTTPService ham rad etadi
			continue
		}
		for _, hd := range hs.Handlers {
			route := "/hs/" + hs.Name
			if hd.Path != "" {
				route += "/" + hd.Path
			}
			var ps []any
			for _, sg := range hd.Segments {
				if strings.HasPrefix(sg, "{") {
					ps = append(ps, map[string]any{"name": sg[1 : len(sg)-1], "in": "path", "required": true, "schema": map[string]any{"type": "string"}})
				}
			}
			var body any
			if hd.Method == http.MethodPost || hd.Method == http.MethodPut {
				body = map[string]any{"type": "object"}
			}
			item, _ := paths[route].(map[string]any)
			if item == nil {
				item = map[string]any{}
				paths[route] = item
			}
			op := oaOp("HTTPService."+hs.Name, pickSyn(hs.Synonyms, "ru", hs.Name), ps, body, "200", map[string]any{})
			if body != nil {
				op["requestBody"].(map[string]any)["required"] = false
			}
			item[strings.ToLower(hd.Method)] = op
		}
	}
	title := "IRMOQ API"
	if reg.App != nil {
		title = pickSyn(reg.App.Synonyms, "ru", title)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"openapi": "3.0.3",
		"info":    map[string]any{"title": title, "version": version.Version + " (sxema " + reg.Version[:min(12, len(reg.Version))] + ")"},
		"servers": []any{map[string]any{"url": "/"}},
		"components": map[string]any{
			"schemas":         schemas,
			"securitySchemes": map[string]any{"bearer": map[string]any{"type": "http", "scheme": "bearer", "description": "Sessiya tokeni (/api/v1/auth/login) yoki API token (irmq_...)"}},
		},
		"security": []any{map[string]any{"bearer": []any{}}},
		"paths":    paths,
	})
}
