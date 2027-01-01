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

func oaField(f metadata.FieldDef) map[string]any {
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
		m["description"] = "havola: " + f.RefTarget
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

func oaObject(fields []metadata.FieldDef) map[string]any {
	props := map[string]any{}
	var req []string
	for _, f := range fields {
		props[f.Name] = oaField(f)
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

func (s *Server) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	reg := s.reg()
	paths := map[string]any{}
	schemas := map[string]any{
		"Error": map[string]any{"type": "object", "properties": map[string]any{"error": map[string]any{"type": "string"}, "code": map[string]any{"type": "string"}}},
	}
	list := []any{oaQuery("limit", "sahifa hajmi", "integer"), oaQuery("offset", "siljish", "integer"), oaQuery("q", "matn maydonlari bo'yicha qidiruv", "string"), oaQuery("order", "asc | desc", "string")}

	for _, n := range slices.Sorted(maps.Keys(reg.Catalogs)) {
		c := reg.Catalogs[n]
		sn := "Catalog_" + n
		obj := oaObject(c.Attributes)
		schemas[sn] = obj
		tag := "Catalog." + n
		item := map[string]any{"allOf": []any{oaRef(sn), map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string", "format": "uuid"}, "version": map[string]any{"type": "integer"}, "deleted": map[string]any{"type": "boolean"}}}}}
		paths["/api/v1/catalogs/"+n] = map[string]any{
			"get":  oaOp(tag, "Ro'yxat", list, nil, "200", map[string]any{"type": "array", "items": item}),
			"post": oaOp(tag, "Yaratish", nil, oaRef(sn), "201", item),
		}
		paths["/api/v1/catalogs/"+n+"/{id}"] = map[string]any{
			"get": oaOp(tag, "Olish", []any{oaIDParam}, nil, "200", item),
			"put": oaOp(tag, "Yangilash (version majburiy)", []any{oaIDParam}, map[string]any{"type": "object", "properties": map[string]any{"version": map[string]any{"type": "integer"}}}, "200", item),
		}
	}
	for _, n := range slices.Sorted(maps.Keys(reg.Documents)) {
		d := reg.Documents[n]
		sn := "Document_" + n
		secs := map[string]any{}
		for _, sec := range d.TabularOrder {
			secs[sec] = map[string]any{"type": "array", "items": oaObject(d.TabularSections[sec])}
		}
		body := map[string]any{"header": oaObject(d.HeaderFields), "sections": map[string]any{"type": "object", "properties": secs}}
		if d.IncompleteDrafts { // api/draft.go: belgi bölmasa sxemadagi `required` avvalgidek talab qilinadi
			body["incomplete"] = map[string]any{"type": "boolean", "description": "true - majburiy maydonlari böş qoralamani saqlaş (yaratiş va yangilaş); ötkazişda hammasi talab qilinadi"}
		}
		schemas[sn] = map[string]any{"type": "object", "properties": body}
		tag := "Document." + n
		period := map[string]any{"type": "object", "required": []string{"period"}, "properties": map[string]any{"period": map[string]any{"type": "string", "format": "date-time"}}}
		paths["/api/v1/documents/"+n] = map[string]any{
			"get":  oaOp(tag, "Ro'yxat", list, nil, "200", map[string]any{"type": "array", "items": map[string]any{"type": "object"}}),
			"post": oaOp(tag, "Yaratish (raqam avtomatik)", nil, oaRef(sn), "201", map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string"}}}),
		}
		paths["/api/v1/documents/"+n+"/{id}"] = map[string]any{
			"get": oaOp(tag, "Olish", []any{oaIDParam}, nil, "200", oaRef(sn)),
			"put": oaOp(tag, "Yangilash (o'tkazilmagan)", []any{oaIDParam}, oaRef(sn), "200", nil),
		}
		paths["/api/v1/documents/"+n+"/{id}/post"] = map[string]any{"post": oaOp(tag, "O'tkazish", []any{oaIDParam}, period, "200", map[string]any{"type": "object"})}
		unpost := oaOp(tag, "O'tkazishni bekor qilish", []any{oaIDParam}, nil, "204", nil)
		unpost["responses"].(map[string]any)["200"] = map[string]any{"description": "Bekor qilindi, oldingi sanalarda qoldiq minusga tuşdi (warnings)", "content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"type": "object"}}}}
		paths["/api/v1/documents/"+n+"/{id}/unpost"] = map[string]any{"post": unpost}
	}
	for _, n := range slices.Sorted(maps.Keys(reg.Registers)) {
		rg := reg.Registers[n]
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
		var ps []any
		for _, p := range rp.QueryParams() {
			ps = append(ps, oaQuery(p.Name, "so'rov parametri", "string"))
		}
		ps = append(ps, oaQuery("format", "xlsx — Excel fayl", "string"))
		paths["/api/v1/reports/"+n] = map[string]any{"get": oaOp("Report."+n, pickSyn(rp.Synonyms, "ru", n), ps, nil, "200", map[string]any{"type": "object"})}
	}
	paths["/api/v1/query"] = map[string]any{"post": oaQueryOp()}
	// HTTP servislar: har ishlovchi — o'z yo'li ({nom} — path parametr), tana erkin JSON.
	for _, n := range slices.Sorted(maps.Keys(reg.HTTPServices)) {
		hs := reg.HTTPServices[n]
		for _, hd := range hs.Handlers {
			p := "/hs/" + hs.Name
			if hd.Path != "" {
				p += "/" + hd.Path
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
			item, _ := paths[p].(map[string]any)
			if item == nil {
				item = map[string]any{}
				paths[p] = item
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
