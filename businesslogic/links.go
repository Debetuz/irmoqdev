package businesslogic

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/d5/tengo/v2"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Havola bilan отбор (2026-12-18; OneBase "Открыть список или отчёт с отбором из кода"):
//
//	link.list("Document.Sale", {customer: id})   -> "#/document/Sale?customer=<id>"
//	link.report("SalesByCustomer", {customer: id}) -> "#/report/SalesByCustomer?customer=<id>"
//	link.form("Document.Sale", id)               -> "#/document/Sale/<id>"
//	open_list(...) / open_report(...) / open_form(...) - işlov tugagaç foydalanuvçida oçiladi (faqat işlovda)
//	notify(kimga, "matn", link.list(...))       - bildirişnomani bossa oçiladi
//
// Obyekt va отбор kalitlari sxema böyiça tekşiriladi (metadata.LinkFilterKeys - formadagi `related:` bilan bir xil).
// Havola hech qanday huquq bermaydi: ruxsat va qator çeklovi ro'yxat oçilganda serverda tekşiriladi.

const linkMaxOpen = 5 // bitta işlovda eng köp oçiladigan sahifa

// OpenLink - işlov tugagaç foydalanuvçida oçiladigan sahifa.
type OpenLink struct {
	Href string
}

func linkTarget(reg *metadata.SchemaRegistry, obj string, report bool) (kind, name string, err error) {
	if report {
		obj = "Report." + strings.TrimPrefix(obj, "Report.")
	}
	k, n, _ := strings.Cut(strings.TrimSpace(obj), ".")
	kind = metadata.LinkKinds[k]
	if kind == "" || n == "" || (report != (kind == "report")) {
		return "", "", fmt.Errorf("%q - Catalog.X, Document.X, Task.X, Register.X yoki InfoRegister.X kerak", obj)
	}
	if _, ok := reg.LinkFilterKeys(kind, n); !ok {
		return "", "", fmt.Errorf("%s sxemada yo'q", obj)
	}
	return kind, n, nil
}

// buildListLink - "#/<kind>/<nom>?k=v" (kalitlar tartiblangan, qiymatlar URL-kodlangan).
func buildListLink(reg *metadata.SchemaRegistry, obj string, filter tengo.Object, report bool) (string, error) {
	kind, name, err := linkTarget(reg, obj, report)
	if err != nil {
		return "", err
	}
	keys, _ := reg.LinkFilterKeys(kind, name)
	q := url.Values{}
	if filter != nil && filter != tengo.UndefinedValue {
		var m map[string]tengo.Object
		switch v := filter.(type) {
		case *tengo.Map:
			m = v.Value
		case *tengo.ImmutableMap:
			m = v.Value
		default:
			return "", fmt.Errorf("отбор xarita bo'lishi kerak: {maydon: qiymat}")
		}
		for k, v := range m {
			if !metadata.LinkFilterKeyOK(keys, k) {
				return "", fmt.Errorf("%s'da %q filtri yo'q", obj, k)
			}
			if v == tengo.UndefinedValue {
				continue
			}
			s, ok := tengo.ToString(v)
			if d, isDec := v.(*Decimal); isDec {
				s, ok = d.Value.String(), true
			}
			if !ok {
				return "", fmt.Errorf("%q qiymati matn, son yoki decimal bo'lishi kerak", k)
			}
			q.Set(k, s)
		}
	}
	href := "#/" + kind + "/" + url.PathEscape(name)
	if len(q) > 0 {
		ks := make([]string, 0, len(q))
		for k := range q {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		parts := make([]string, 0, len(ks))
		for _, k := range ks {
			parts = append(parts, url.QueryEscape(k)+"="+url.QueryEscape(q.Get(k)))
		}
		href += "?" + strings.Join(parts, "&")
	}
	return href, nil
}

func buildFormLink(reg *metadata.SchemaRegistry, obj string, id tengo.Object) (string, error) {
	kind, name, err := linkTarget(reg, obj, false)
	if err != nil {
		return "", err
	}
	if kind != "catalog" && kind != "document" && kind != "task" {
		return "", fmt.Errorf("%s: forma faqat Catalog, Document va Task uçun", obj)
	}
	s, ok := id.(*tengo.String)
	if !ok || strings.TrimSpace(s.Value) == "" || strings.ContainsAny(s.Value, "/?#") {
		return "", fmt.Errorf("id - böş bo'lmagan matn bo'lishi kerak")
	}
	return "#/" + kind + "/" + url.PathEscape(name) + "/" + url.PathEscape(s.Value), nil
}

type linkFn func(args ...tengo.Object) (string, error)

func linkArgs(fname string, build func(reg *metadata.SchemaRegistry, args []tengo.Object) (string, error), reg *metadata.SchemaRegistry) linkFn {
	return func(args ...tengo.Object) (string, error) {
		if len(args) < 1 || len(args) > 2 {
			return "", fmt.Errorf("%s 1-2 argument talab qiladi", fname)
		}
		if _, ok := args[0].(*tengo.String); !ok {
			return "", fmt.Errorf("%s: 1-argument - obyekt nomi matni", fname)
		}
		h, err := build(reg, args)
		if err != nil {
			return "", fmt.Errorf("%s: %w", fname, err)
		}
		return h, nil
	}
}

func listBuilder(report bool) func(*metadata.SchemaRegistry, []tengo.Object) (string, error) {
	return func(reg *metadata.SchemaRegistry, a []tengo.Object) (string, error) {
		var f tengo.Object
		if len(a) == 2 {
			f = a[1]
		}
		return buildListLink(reg, a[0].(*tengo.String).Value, f, report)
	}
}

func formBuilder(reg *metadata.SchemaRegistry, a []tengo.Object) (string, error) {
	if len(a) != 2 {
		return "", fmt.Errorf("obyekt va id kerak")
	}
	return buildFormLink(reg, a[0].(*tengo.String).Value, a[1])
}

// newLinkGlobal - `link.list / link.report / link.form` - havola matnini qaytaradi.
func newLinkGlobal(reg *metadata.SchemaRegistry) *tengo.ImmutableMap {
	wrap := func(name string, fn linkFn) *tengo.UserFunction {
		return &tengo.UserFunction{Name: name, Value: func(args ...tengo.Object) (tengo.Object, error) {
			h, err := fn(args...)
			if err != nil {
				return nil, err
			}
			return &tengo.String{Value: h}, nil
		}}
	}
	return &tengo.ImmutableMap{Value: map[string]tengo.Object{
		"list":   wrap("list", linkArgs("link.list(obyekt[, {maydon: qiymat}])", listBuilder(false), reg)),
		"report": wrap("report", linkArgs("link.report(hisobot[, {parametr: qiymat}])", listBuilder(true), reg)),
		"form":   wrap("form", linkArgs("link.form(obyekt, id)", formBuilder, reg)),
	}}
}

// newOpenFunctions - `open_list / open_report / open_form` (faqat işlovda): sahifa işlov MUVAFFAQIYATLI tugagaç oçiladi.
func newOpenFunctions(reg *metadata.SchemaRegistry, list *[]OpenLink) map[string]*tengo.UserFunction {
	mk := func(name, sig string, b func(*metadata.SchemaRegistry, []tengo.Object) (string, error)) *tengo.UserFunction {
		fn := linkArgs(sig, b, reg)
		return &tengo.UserFunction{Name: name, Value: func(args ...tengo.Object) (tengo.Object, error) {
			h, err := fn(args...)
			if err != nil {
				return nil, err
			}
			if len(*list) >= linkMaxOpen {
				return nil, fmt.Errorf("%s: bitta işlovda ko'pi bilan %d ta sahifa oçiladi", name, linkMaxOpen)
			}
			*list = append(*list, OpenLink{Href: h})
			return tengo.UndefinedValue, nil
		}}
	}
	return map[string]*tengo.UserFunction{
		"open_list":   mk("open_list", "open_list(obyekt[, {maydon: qiymat}])", listBuilder(false)),
		"open_report": mk("open_report", "open_report(hisobot[, {parametr: qiymat}])", listBuilder(true)),
		"open_form":   mk("open_form", "open_form(obyekt, id)", formBuilder),
	}
}

// ValidLink - notify havolasi: faqat ilova içidagi "#/..." manzil (taşqi URL emas).
func ValidLink(s string) bool {
	return strings.HasPrefix(s, "#/") && len(s) <= 2000 && !strings.ContainsAny(s, " \r\n\"'<>")
}
