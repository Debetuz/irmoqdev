package conftest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/d5/tengo/v2"
	"github.com/shopspring/decimal"
)

// Skriptga beriladigan global'lar (hammasi inglizcha, sxema skriptlari bilan bir uslubda):
//
//	catalogs.<Nom>.create({...}) / get(id) / update(id, {...}) / list({filtr})
//	documents.<Nom>.create(header, sections) / get(id) / update(id, header, sections) / list({filtr})
//	documents.<Nom>.post(id[, sana]) / unpost(id) / set_state(id, bosqich) / mark_deleted(id)
//	registers.<Nom>.balance({o'lchov: qiymat}[, sana]) -> {resurs: summa}; registers.<Nom>.balances({...}) -> qatorlar
//	info_registers.<Nom>.write({...}) / slice_last({...}[, sana])
//	reports.<Nom>.run({parametr: qiymat}) -> qatorlar; processors.<Nom>.run({...})
//	query(matn, {parametr: qiymat}) -> qatorlar (so'rov tili)
//	api.get(yo'l) / api.post(yo'l, tana) / api.put / api.delete - qolgan hamma narsa
//	users.add(nom, [rollar], {atributlar}); login(nom); logout() - rol va qator cheklovlarini sinash
//	lang("uz-Latn") - köp tilli xabar (reject({til: matn})) şu tilda keladi; böş bölsa dastur tili
//	clock.set("2026-03-31T10:00:00Z") / clock.reset() - server vaqti (operativ o'tkazish va boshqalar)
//	assert.equal(a, b[, nom]) / not_equal / true / false / ok(x) / fails(x, matn) / fail(nom)
//	assert.role_can(rol, guruh, obyekt, amal) / role_cannot(...) - rol ta'rifi bo'yicha
//
// Yordamchi xatoda (masalan o'tkazish rad etildi) Tengo `error` qaytaradi - test to'xtamaydi:
// `assert.fails(documents.Sale.post(id), "yetarli emas")` bilan tekshiriladi. Summalar matn ("12.50"),
// `assert.equal` sonlarni decimal sifatida solishtiradi ("5" == "5.000").

func (e *env) globals() map[string]tengo.Object {
	fn := func(name string, f tengo.CallableFunc) *tengo.UserFunction {
		return &tengo.UserFunction{Name: name, Value: f}
	}
	return map[string]tengo.Object{
		"assert": e.assertModule(0),
		// assert.x(...) bajarişdan oldin assert_at(<qator>).x(...) ga aylantiriladi (businesslogic.MarkCallLines).
		"assert_at": fn("assert_at", func(args ...tengo.Object) (tengo.Object, error) {
			line := 0
			if len(args) > 0 {
				line, _ = tengo.ToInt(args[0])
			}
			return e.assertModule(line), nil
		}),
		"catalogs":       &namespace{kind: "catalogs", e: e},
		"documents":      &namespace{kind: "documents", e: e},
		"registers":      &namespace{kind: "registers", e: e},
		"info_registers": &namespace{kind: "info_registers", e: e},
		"reports":        &namespace{kind: "reports", e: e},
		"processors":     &namespace{kind: "processors", e: e},
		"query":          fn("query", e.queryFn),
		"api": &tengo.ImmutableMap{Value: map[string]tengo.Object{
			"get":    fn("get", e.rawFn(http.MethodGet)),
			"post":   fn("post", e.rawFn(http.MethodPost)),
			"put":    fn("put", e.rawFn(http.MethodPut)),
			"delete": fn("delete", e.rawFn(http.MethodDelete)),
		}},
		"users": &tengo.ImmutableMap{Value: map[string]tengo.Object{"add": fn("add", e.usersAdd)}},
		"login": fn("login", e.loginFn),
		"logout": fn("logout", func(args ...tengo.Object) (tengo.Object, error) {
			e.token = e.admin
			return tengo.UndefinedValue, nil
		}),
		"lang": fn("lang", func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, tengo.ErrWrongNumArguments
			}
			e.lang, _ = tengo.ToString(args[0])
			return tengo.UndefinedValue, nil
		}),
		"clock": &tengo.ImmutableMap{Value: map[string]tengo.Object{
			"set": fn("set", e.clockSet),
			"reset": fn("reset", func(args ...tengo.Object) (tengo.Object, error) {
				e.mu.Lock()
				e.now = nil
				e.mu.Unlock()
				return tengo.UndefinedValue, nil
			}),
		}},
	}
}

// namespace - `documents.Sale` kabi: nom bo'yicha yordamchilar to'plami.
type namespace struct {
	tengo.ObjectImpl
	kind string
	e    *env
}

func (n *namespace) TypeName() string { return n.kind }
func (n *namespace) String() string   { return "<" + n.kind + ">" }

func (n *namespace) IndexGet(index tengo.Object) (tengo.Object, error) {
	name, ok := tengo.ToString(index)
	if !ok {
		return nil, tengo.ErrInvalidIndexType
	}
	if !n.e.exists(n.kind, name) {
		return nil, fmt.Errorf("%s.%s: sxemada yo'q", n.kind, name)
	}
	return n.e.objectFuncs(n.kind, name), nil
}

func (e *env) exists(kind, name string) bool {
	r := e.reg
	switch kind {
	case "catalogs":
		_, ok := r.Catalog(name)
		return ok
	case "documents":
		_, ok := r.Document(name)
		return ok
	case "registers":
		_, ok := r.Register(name)
		return ok
	case "info_registers":
		_, ok := r.InformationRegister(name)
		return ok
	case "reports":
		return r.Reports[name] != nil
	case "processors":
		return r.Processors[name] != nil
	}
	return false
}

func (e *env) objectFuncs(kind, name string) tengo.Object {
	fn := func(fname string, f tengo.CallableFunc) *tengo.UserFunction {
		return &tengo.UserFunction{Name: kind + "." + name + "." + fname, Value: f}
	}
	base := "/api/v1/" + map[string]string{"catalogs": "catalogs", "documents": "documents", "registers": "registers",
		"info_registers": "info-registers", "reports": "reports", "processors": "processors"}[kind] + "/" + pathEsc(name)
	m := map[string]tengo.Object{}
	switch kind {
	case "catalogs":
		m["create"] = fn("create", func(args ...tengo.Object) (tengo.Object, error) {
			body, err := argMap(args, 0)
			if err != nil {
				return nil, err
			}
			return e.idResult(http.MethodPost, base, body)
		})
		m["get"] = fn("get", e.getByID(base))
		m["list"] = fn("list", e.listFn(base))
		m["update"] = fn("update", e.updateCatalog(base))
	case "documents":
		m["create"] = fn("create", func(args ...tengo.Object) (tengo.Object, error) {
			body, err := docBody(args, 0)
			if err != nil {
				return nil, err
			}
			return e.idResult(http.MethodPost, base, body)
		})
		m["update"] = fn("update", func(args ...tengo.Object) (tengo.Object, error) {
			id, err := argString(args, 0)
			if err != nil {
				return nil, err
			}
			body, err := docBody(args, 1)
			if err != nil {
				return nil, err
			}
			return e.result(http.MethodPut, base+"/"+pathEsc(id), body)
		})
		m["get"] = fn("get", e.getByID(base))
		m["list"] = fn("list", e.listFn(base))
		m["post"] = fn("post", func(args ...tengo.Object) (tengo.Object, error) {
			id, err := argString(args, 0)
			if err != nil {
				return nil, err
			}
			body := map[string]any{}
			if len(args) > 1 {
				p, _ := tengo.ToString(args[1])
				body["period"] = p
			}
			return e.result(http.MethodPost, base+"/"+pathEsc(id)+"/post", body)
		})
		m["unpost"] = fn("unpost", e.idAction(base, "unpost", nil))
		m["mark_deleted"] = fn("mark_deleted", e.idAction(base, "deletion-mark", map[string]any{"deleted": true}))
		m["set_state"] = fn("set_state", func(args ...tengo.Object) (tengo.Object, error) {
			id, err := argString(args, 0)
			if err != nil {
				return nil, err
			}
			st, err := argString(args, 1)
			if err != nil {
				return nil, err
			}
			return e.result(http.MethodPost, base+"/"+pathEsc(id)+"/state", map[string]any{"state": st})
		})
	case "registers":
		m["balances"] = fn("balances", func(args ...tengo.Object) (tengo.Object, error) {
			q, err := balanceQuery(args)
			if err != nil {
				return nil, err
			}
			return e.result(http.MethodGet, base+"/balances"+query(q), nil)
		})
		m["balance"] = fn("balance", func(args ...tengo.Object) (tengo.Object, error) {
			q, err := balanceQuery(args)
			if err != nil {
				return nil, err
			}
			v, _, err := e.call(http.MethodGet, base+"/balances"+query(q), nil)
			if err != nil {
				return errObj(err), nil
			}
			rd, _ := e.reg.Register(name)
			return fromGo(sumBalances(rd.Resources, v))
		})
	case "info_registers":
		m["write"] = fn("write", func(args ...tengo.Object) (tengo.Object, error) {
			body, err := argMap(args, 0)
			if err != nil {
				return nil, err
			}
			return e.result(http.MethodPost, base, body)
		})
		m["slice_last"] = fn("slice_last", func(args ...tengo.Object) (tengo.Object, error) {
			body, err := argMap(args, 0)
			if err != nil {
				return nil, err
			}
			req := map[string]any{"filter": body}
			if len(args) > 1 {
				s, _ := tengo.ToString(args[1])
				req["as_of"] = s
			}
			return e.result(http.MethodPost, base+"/slice-last", req)
		})
		m["list"] = fn("list", e.listFn(base))
	case "reports":
		m["run"] = fn("run", func(args ...tengo.Object) (tengo.Object, error) {
			var params map[string]any
			if len(args) > 0 {
				p, err := argMap(args, 0)
				if err != nil {
					return nil, err
				}
				params = p
			}
			v, _, err := e.call(http.MethodGet, base+query(params), nil)
			if err != nil {
				return errObj(err), nil
			}
			return fromGo(reportRows(v))
		})
	case "processors":
		m["run"] = fn("run", func(args ...tengo.Object) (tengo.Object, error) {
			params := map[string]any{}
			if len(args) > 0 {
				p, err := argMap(args, 0)
				if err != nil {
					return nil, err
				}
				params = p
			}
			return e.result(http.MethodPost, base+"/run", map[string]any{"params": params})
		})
	}
	return &tengo.ImmutableMap{Value: m}
}

// ---- yordamchi so'rovlar ----

func (e *env) result(method, path string, body any) (tengo.Object, error) {
	v, _, err := e.call(method, path, body)
	if err != nil {
		return errObj(err), nil
	}
	return fromGo(v)
}

func (e *env) idResult(method, path string, body any) (tengo.Object, error) {
	v, _, err := e.call(method, path, body)
	if err != nil {
		return errObj(err), nil
	}
	if m, ok := v.(map[string]any); ok {
		if id, ok := m["id"].(string); ok {
			return &tengo.String{Value: id}, nil
		}
	}
	return fromGo(v)
}

func (e *env) getByID(base string) tengo.CallableFunc {
	return func(args ...tengo.Object) (tengo.Object, error) {
		id, err := argString(args, 0)
		if err != nil {
			return nil, err
		}
		return e.result(http.MethodGet, base+"/"+pathEsc(id), nil)
	}
}

func (e *env) idAction(base, action string, body any) tengo.CallableFunc {
	return func(args ...tengo.Object) (tengo.Object, error) {
		id, err := argString(args, 0)
		if err != nil {
			return nil, err
		}
		b := body
		if b == nil {
			b = map[string]any{}
		}
		return e.result(http.MethodPost, base+"/"+pathEsc(id)+"/"+action, b)
	}
}

func (e *env) listFn(base string) tengo.CallableFunc {
	return func(args ...tengo.Object) (tengo.Object, error) {
		var f map[string]any
		if len(args) > 0 {
			m, err := argMap(args, 0)
			if err != nil {
				return nil, err
			}
			f = m
		}
		return e.result(http.MethodGet, base+query(f), nil)
	}
}

// updateCatalog - joriy versiyani o'qib, berilgan maydonlarni o'zgartiradi (optimistic concurrency API talabi).
func (e *env) updateCatalog(base string) tengo.CallableFunc {
	return func(args ...tengo.Object) (tengo.Object, error) {
		id, err := argString(args, 0)
		if err != nil {
			return nil, err
		}
		patch, err := argMap(args, 1)
		if err != nil {
			return nil, err
		}
		cur, _, err := e.call(http.MethodGet, base+"/"+pathEsc(id), nil)
		if err != nil {
			return errObj(err), nil
		}
		m, _ := cur.(map[string]any)
		patch["version"] = m["version"]
		return e.result(http.MethodPut, base+"/"+pathEsc(id), patch)
	}
}

func (e *env) queryFn(args ...tengo.Object) (tengo.Object, error) {
	src, err := argString(args, 0)
	if err != nil {
		return nil, err
	}
	params := map[string]any{}
	if len(args) > 1 {
		if params, err = argMap(args, 1); err != nil {
			return nil, err
		}
	}
	v, _, err := e.call(http.MethodPost, "/api/v1/query", map[string]any{"query": src, "params": params})
	if err != nil {
		return errObj(err), nil
	}
	return fromGo(queryRows(v))
}

func (e *env) rawFn(method string) tengo.CallableFunc {
	return func(args ...tengo.Object) (tengo.Object, error) {
		p, err := argString(args, 0)
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
		var body any
		if len(args) > 1 {
			body = toGo(args[1])
		}
		return e.result(method, p, body)
	}
}

func (e *env) usersAdd(args ...tengo.Object) (tengo.Object, error) {
	name, err := argString(args, 0)
	if err != nil {
		return nil, err
	}
	var roles []any
	if len(args) > 1 {
		if a, ok := toGo(args[1]).([]any); ok {
			roles = a
		} else {
			return nil, fmt.Errorf("users.add: rollar ro'yxat bo'lishi kerak")
		}
	}
	body := map[string]any{"name": name, "password": testPassword, "roles": roles}
	if len(args) > 2 {
		attrs, err := argMap(args, 2)
		if err != nil {
			return nil, err
		}
		body["attrs"] = attrs
	}
	if err := e.ensureAdmin(); err != nil {
		return errObj(err), nil
	}
	saved := e.token
	e.token = e.admin
	_, _, err = e.call(http.MethodPost, "/api/v1/users", body)
	e.token = saved
	if err != nil {
		return errObj(err), nil
	}
	e.users[name] = true
	return tengo.TrueValue, nil
}

func (e *env) loginFn(args ...tengo.Object) (tengo.Object, error) {
	name, err := argString(args, 0)
	if err != nil {
		return nil, err
	}
	if !e.users[name] {
		return nil, fmt.Errorf("login(%q): foydalanuvchi avval users.add bilan qo'shilishi kerak", name)
	}
	tok, err := e.login(name)
	if err != nil {
		return errObj(err), nil
	}
	e.token = tok
	return tengo.TrueValue, nil
}

func (e *env) clockSet(args ...tengo.Object) (tengo.Object, error) {
	s, err := argString(args, 0)
	if err != nil {
		return nil, err
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil, fmt.Errorf("clock.set: RFC3339 vaqt kutiladi (masalan 2026-03-31T10:00:00Z): %w", err)
	}
	e.mu.Lock()
	e.now = &t
	e.mu.Unlock()
	return tengo.UndefinedValue, nil
}

// ---- assert ----

// assertModule - line: çaqiruv qatori (0 - nomaʼlum); yiqilgan tekşiruv fayldagi joyi bilan çiqadi.
func (e *env) assertModule(line int) tengo.Object {
	fn := func(name string, f tengo.CallableFunc) *tengo.UserFunction {
		return &tengo.UserFunction{Name: "assert." + name, Value: f}
	}
	label := func(args []tengo.Object, i int) string {
		if len(args) > i {
			s, _ := tengo.ToString(args[i])
			return s
		}
		return ""
	}
	return &tengo.ImmutableMap{Value: map[string]tengo.Object{
		"equal": fn("equal", func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) < 2 {
				return nil, tengo.ErrWrongNumArguments
			}
			a, b := toGo(args[0]), toGo(args[1])
			ok := equalValues(a, b)
			msg := ""
			if !ok {
				msg = fmt.Sprintf("kutilgan %s, olingan %s", show(b), show(a))
			}
			e.record(line, label(args, 2), ok, msg)
			return tengo.UndefinedValue, nil
		}),
		"not_equal": fn("not_equal", func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) < 2 {
				return nil, tengo.ErrWrongNumArguments
			}
			a, b := toGo(args[0]), toGo(args[1])
			ok := !equalValues(a, b)
			msg := ""
			if !ok {
				msg = "qiymatlar teng: " + show(a)
			}
			e.record(line, label(args, 2), ok, msg)
			return tengo.UndefinedValue, nil
		}),
		"true": fn("true", func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) < 1 {
				return nil, tengo.ErrWrongNumArguments
			}
			ok := !args[0].IsFalsy() && !isErr(args[0])
			e.record(line, label(args, 1), ok, ifFail(ok, "rost kutilgan, olingan "+show(toGo(args[0]))))
			return tengo.UndefinedValue, nil
		}),
		"false": fn("false", func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) < 1 {
				return nil, tengo.ErrWrongNumArguments
			}
			ok := args[0].IsFalsy() && !isErr(args[0])
			e.record(line, label(args, 1), ok, ifFail(ok, "yolg'on kutilgan, olingan "+show(toGo(args[0]))))
			return tengo.UndefinedValue, nil
		}),
		// is_true / is_false - yuqoridagilarning yoziladigan nomi: Tengo'da `true` va `false` kalit söz, şuning uçun
		// `assert.true(x)` tahlil xatosi beradi (faqat assert["true"](x) işlardi; 2026-12-27 sinovi).
		"is_true": fn("is_true", func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) < 1 {
				return nil, tengo.ErrWrongNumArguments
			}
			ok := !args[0].IsFalsy() && !isErr(args[0])
			e.record(line, label(args, 1), ok, ifFail(ok, "rost kutilgan, olingan "+show(toGo(args[0]))))
			return tengo.UndefinedValue, nil
		}),
		"is_false": fn("is_false", func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) < 1 {
				return nil, tengo.ErrWrongNumArguments
			}
			ok := args[0].IsFalsy() && !isErr(args[0])
			e.record(line, label(args, 1), ok, ifFail(ok, "yolg'on kutilgan, olingan "+show(toGo(args[0]))))
			return tengo.UndefinedValue, nil
		}),
		"ok": fn("ok", func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) < 1 {
				return nil, tengo.ErrWrongNumArguments
			}
			// Xato qiymati - yiqiladi. Mantiqiy `false` ham (2026-12-27 sinovi): `assert.ok(len(x) == 3, ...)` yoki
			// `assert.ok(!is_error(r), ...)` deb yozilgan tekşiruv avval şart bajarilmasa ham ötib ketar edi.
			if b, isBool := args[0].(*tengo.Bool); isBool && b.IsFalsy() {
				e.record(line, label(args, 1), false, "şart bajarilmadi (false)")
				return tengo.UndefinedValue, nil
			}
			ok := !isErr(args[0])
			e.record(line, label(args, 1), ok, ifFail(ok, "xato: "+errText(args[0])))
			return tengo.UndefinedValue, nil
		}),
		"fails": fn("fails", func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) < 1 {
				return nil, tengo.ErrWrongNumArguments
			}
			want := label(args, 1)
			ok := isErr(args[0]) && (want == "" || strings.Contains(strings.ToLower(errText(args[0])), strings.ToLower(want)))
			msg := ""
			if !ok {
				if isErr(args[0]) {
					msg = fmt.Sprintf("xato matnida %q yo'q: %s", want, errText(args[0]))
				} else {
					msg = "xato kutilgan, amal muvaffaqiyatli bajarildi"
				}
			}
			e.record(line, label(args, 2), ok, msg)
			return tengo.UndefinedValue, nil
		}),
		"fail": fn("fail", func(args ...tengo.Object) (tengo.Object, error) {
			e.record(line, label(args, 0), false, "assert.fail")
			return tengo.UndefinedValue, nil
		}),
		"role_can":    fn("role_can", e.roleCheck(line, true)),
		"role_cannot": fn("role_cannot", e.roleCheck(line, false)),
	}}
}

func (e *env) roleCheck(line int, want bool) tengo.CallableFunc {
	return func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) < 4 {
			return nil, fmt.Errorf("assert.role_can(rol, guruh, obyekt, amal[, nom]) kutiladi")
		}
		s := make([]string, 4)
		for i := range s {
			s[i], _ = tengo.ToString(args[i])
		}
		name := ""
		if len(args) > 4 {
			name, _ = tengo.ToString(args[4])
		}
		if name == "" {
			verb := "mumkin"
			if !want {
				verb = "mumkin emas"
			}
			name = fmt.Sprintf("%s: %s %s.%s %s", s[0], s[3], s[1], s[2], verb)
		}
		role := e.reg.Roles[s[0]]
		if role == nil {
			for n, r := range e.reg.Roles {
				if strings.EqualFold(n, s[0]) {
					role = r
				}
			}
		}
		if role == nil {
			e.record(line, name, false, fmt.Sprintf("rol %q sxemada yo'q", s[0]))
			return tengo.UndefinedValue, nil
		}
		if p := e.reg.PermProblem(s[1], s[2], s[3]); p != "" {
			e.record(line, name, false, p)
			return tengo.UndefinedValue, nil
		}
		got := role.Can(s[1], s[2], s[3])
		e.record(line, name, got == want, ifFail(got == want, fmt.Sprintf("rol ta'rifida ruxsat: %v", got)))
		return tengo.UndefinedValue, nil
	}
}

func ifFail(ok bool, msg string) string {
	if ok {
		return ""
	}
	return msg
}

// ---- o'giruvchilar ----

func errObj(err error) tengo.Object {
	return &tengo.Error{Value: &tengo.String{Value: err.Error()}}
}

func isErr(o tengo.Object) bool {
	_, ok := o.(*tengo.Error)
	return ok
}

func errText(o tengo.Object) string {
	if e, ok := o.(*tengo.Error); ok {
		if s, ok := tengo.ToString(e.Value); ok {
			return s
		}
		return e.Value.String()
	}
	return ""
}

func argString(args []tengo.Object, i int) (string, error) {
	if len(args) <= i {
		return "", tengo.ErrWrongNumArguments
	}
	s, ok := tengo.ToString(args[i])
	if !ok || s == "" {
		return "", fmt.Errorf("%d-argument matn bo'lishi kerak", i+1)
	}
	return s, nil
}

func argMap(args []tengo.Object, i int) (map[string]any, error) {
	if len(args) <= i {
		return map[string]any{}, nil
	}
	v := toGo(args[i])
	if v == nil {
		return map[string]any{}, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%d-argument xarita ({...}) bo'lishi kerak", i+1)
	}
	return m, nil
}

func docBody(args []tengo.Object, i int) (map[string]any, error) {
	header, err := argMap(args, i)
	if err != nil {
		return nil, err
	}
	body := map[string]any{"header": header}
	if len(args) > i+1 {
		sec, err := argMap(args, i+1)
		if err != nil {
			return nil, err
		}
		body["sections"] = sec
	}
	return body, nil
}

func balanceQuery(args []tengo.Object) (map[string]any, error) {
	q, err := argMap(args, 0)
	if err != nil {
		return nil, err
	}
	if len(args) > 1 {
		s, _ := tengo.ToString(args[1])
		if s != "" {
			q["as_of"] = s
		}
	}
	return q, nil
}

// toGo - Tengo qiymati -> JSON'ga mos Go qiymati (Decimal -> matn).
func toGo(o tengo.Object) any {
	switch v := o.(type) {
	case nil:
		return nil
	case *businesslogic.Decimal:
		return v.String()
	case *tengo.String:
		return v.Value
	case *tengo.Int:
		return v.Value
	case *tengo.Float:
		return v.Value
	case *tengo.Bool:
		return !v.IsFalsy()
	case *tengo.Char:
		return string(v.Value)
	case *tengo.Map:
		m := make(map[string]any, len(v.Value))
		for k, x := range v.Value {
			m[k] = toGo(x)
		}
		return m
	case *tengo.ImmutableMap:
		m := make(map[string]any, len(v.Value))
		for k, x := range v.Value {
			m[k] = toGo(x)
		}
		return m
	case *tengo.Array:
		a := make([]any, len(v.Value))
		for i, x := range v.Value {
			a[i] = toGo(x)
		}
		return a
	case *tengo.ImmutableArray:
		a := make([]any, len(v.Value))
		for i, x := range v.Value {
			a[i] = toGo(x)
		}
		return a
	case *tengo.Error:
		return "error: " + errText(v)
	}
	if o == tengo.UndefinedValue {
		return nil
	}
	return o.String()
}

// fromGo - JSON qiymati -> Tengo (sonlar matn bo'lib keladi).
func fromGo(v any) (tengo.Object, error) {
	switch x := v.(type) {
	case nil:
		return tengo.UndefinedValue, nil
	case string:
		return &tengo.String{Value: x}, nil
	case bool:
		if x {
			return tengo.TrueValue, nil
		}
		return tengo.FalseValue, nil
	case map[string]any:
		m := make(map[string]tengo.Object, len(x))
		for k, val := range x {
			o, err := fromGo(val)
			if err != nil {
				return nil, err
			}
			m[k] = o
		}
		return &tengo.Map{Value: m}, nil
	case []any:
		a := make([]tengo.Object, len(x))
		for i, val := range x {
			o, err := fromGo(val)
			if err != nil {
				return nil, err
			}
			a[i] = o
		}
		return &tengo.Array{Value: a}, nil
	}
	return tengo.FromInterface(v)
}

// equalValues - sonlar decimal sifatida ("5" == "5.000" == 5), qolganlari JSON ko'rinishi bo'yicha.
func equalValues(a, b any) bool {
	if da, ok := asDecimal(a); ok {
		if db, ok := asDecimal(b); ok {
			return da.Equal(db)
		}
	}
	if a == nil || b == nil {
		return isEmpty(a) && isEmpty(b)
	}
	ja, _ := json.Marshal(canon(a))
	jb, _ := json.Marshal(canon(b))
	return string(ja) == string(jb)
}

func isEmpty(v any) bool { return v == nil || v == "" }

// canon - xaritalar ichidagi sonlarni bir xil ko'rinishga keltiradi.
func canon(v any) any {
	switch x := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(x))
		for k, val := range x {
			m[k] = canon(val)
		}
		return m
	case []any:
		a := make([]any, len(x))
		for i, val := range x {
			a[i] = canon(val)
		}
		return a
	}
	if d, ok := asDecimal(v); ok {
		return d.String()
	}
	return v
}

func asDecimal(v any) (decimal.Decimal, bool) {
	switch x := v.(type) {
	case int64:
		return decimal.NewFromInt(x), true
	case float64:
		return decimal.NewFromFloat(x), true
	case string:
		if x == "" || strings.ContainsAny(x, " :T") {
			return decimal.Decimal{}, false
		}
		d, err := decimal.NewFromString(x)
		return d, err == nil
	}
	return decimal.Decimal{}, false
}

func show(v any) string {
	if v == nil {
		return "undefined"
	}
	if s, ok := v.(string); ok {
		return fmt.Sprintf("%q", s)
	}
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(data)
}

// sumBalances - qoldiqlar ro'yxatidagi har resursni (filtrga mos barcha qatorlar) qo'shadi; qator yo'q - nol.
func sumBalances(res []metadata.FieldDef, v any) map[string]any {
	out := map[string]any{}
	sums := map[string]decimal.Decimal{}
	for _, f := range res {
		sums[f.Name] = decimal.Zero
	}
	for _, row := range rowsOf(v) {
		for _, f := range res {
			if d, ok := asDecimal(lookupResource(row, f.Name)); ok {
				sums[f.Name] = sums[f.Name].Add(d)
			}
		}
	}
	for k, d := range sums {
		out[k] = d.String()
	}
	return out
}

// lookupResource - qator ichida resurs qiymati: to'g'ridan-to'g'ri yoki ichki xaritada (balance, resources, values).
func lookupResource(row map[string]any, name string) any {
	if v, ok := row[name]; ok {
		if _, isMap := v.(map[string]any); !isMap {
			return v
		}
	}
	keys := make([]string, 0, len(row))
	for k := range row {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if m, ok := row[k].(map[string]any); ok {
			if v, ok := m[name]; ok {
				return v
			}
		}
	}
	return nil
}

func rowsOf(v any) []map[string]any {
	var arr []any
	switch x := v.(type) {
	case []any:
		arr = x
	case map[string]any:
		for _, k := range []string{"rows", "items", "balances"} {
			if a, ok := x[k].([]any); ok {
				arr = a
				break
			}
		}
	}
	out := make([]map[string]any, 0, len(arr))
	for _, r := range arr {
		if m, ok := r.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// queryRows - so'rov javobi (columns + rows massivlari) -> [{ustun: qiymat}].
func queryRows(v any) []any {
	m, _ := v.(map[string]any)
	cols, _ := m["columns"].([]any)
	rows, _ := m["rows"].([]any)
	names := make([]string, len(cols))
	for i, c := range cols {
		if cm, ok := c.(map[string]any); ok {
			names[i], _ = cm["name"].(string)
		}
	}
	out := make([]any, 0, len(rows))
	for _, r := range rows {
		ra, ok := r.([]any)
		if !ok {
			out = append(out, r)
			continue
		}
		row := map[string]any{}
		for i, val := range ra {
			if i < len(names) && names[i] != "" {
				row[names[i]] = val
			}
		}
		out = append(out, row)
	}
	return out
}

// reportRows - hisobot javobi: qatorlar xaritalar bo'lsa o'zi, massivlar bo'lsa ustun nomlari bilan.
func reportRows(v any) []any {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	rows, _ := m["rows"].([]any)
	if len(rows) > 0 {
		if _, isArr := rows[0].([]any); isArr {
			return queryRows(v)
		}
	}
	return rows
}
