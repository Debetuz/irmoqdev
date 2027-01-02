package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Qator darajasidagi ruxsat (RLS, 2026-10-02). Rol YAML'ida `row_access:` (qarang metadata.RowRule):
// obyekt qatorining maydoni qat'iy qiymatga yoki foydalanuvchi atributiga teng bo'lsagina ko'rinadi/
// o'zgaradi. Qamrov: Catalog va Document — ro'yxat (SQL sharti), bitta yozuv (o'qish, o'zgartirish,
// o'tkazish, belgilash — ruxsatsiz qator "topilmadi" deb ko'rinadi), yaratish va maydonni
// doiradan chiqarib yuboradigan o'zgartirish (403).
// Skript içidagi `query` ham foydalanuvçi doirasida öqiydi (rls_script.go, 2026-12-27); ötkaziş skripti - çeklovsiz.
// So'rov tilidagi hisobot va so'rov konsoli çeklangan foydalanuvçiga oçilmaydi (restricted()).
//
// Bir obyekt qoidalari — VA; foydalanuvchining bir necha roli — YOKI (ruxsat beruvchi rollardan
// BIRORTASI cheklovsiz bo'lsa — cheklov yo'q). Yechib bo'lmaydigan atribut (foydalanuvchida yo'q)
// shu rolning ruxsatini bekor qiladi (fail-closed).

// rlsGroups — qator cheklovi qo'llanadigan ruxsat guruhlari.
var rlsGroups = map[string]bool{metadata.PermCatalogs: true, metadata.PermDocuments: true, metadata.PermRegisters: true, metadata.PermInfoRegisters: true, metadata.PermDatasets: true}

type rowCond struct{ Field, Value string }

// equal - SQL'dagi `maydon = qiymat` bilan bir xil natija (O116): böş qiymat (NULL) heç narsaga teng emas.
func (c rowCond) equal(v any) bool {
	return v != nil && fmt.Sprint(v) == c.Value
}

// holds - fields şartga mosmi. Maydon nomida harfning katta-kiçikligi farq qilmaydi: baza ustun nomini kiçik harf bilan qaytaradi.
// Bitta maydon ikki xil yozuvda kelsa, ikkalasi ham mos bölişi kerak.
func (c rowCond) holds(fields map[string]any) bool {
	found := false
	for name, v := range fields {
		if !strings.EqualFold(name, c.Field) {
			continue
		}
		if !c.equal(v) {
			return false
		}
		found = true
	}
	return found
}

// rowField - maydon qiymati; aniq nomi ustun (yangi qiymat sxemadagi nom bilan, eskisi bazadan kiçik harf bilan keladi).
func rowField(fields map[string]any, name string) (any, bool) {
	if v, ok := fields[name]; ok {
		return v, true
	}
	for k, v := range fields {
		if strings.EqualFold(k, name) {
			return v, true
		}
	}
	return nil, false
}

// rowScope — foydalanuvchining obyektdagi ko'rinish doirasi.
type rowScope struct {
	unrestricted bool
	sets         [][]rowCond // YOKI bilan birlashadigan VA-to'plamlar; bo'sh va !unrestricted — hech narsa
}

var unrestrictedScope = rowScope{unrestricted: true}

// scope — p ning group/object ustidagi action bo'yicha doirasi.
func (p *principal) scope(group, object, action string) rowScope {
	if p == nil || p.Admin || !rlsGroups[group] {
		return unrestrictedScope
	}
	var sc rowScope
	for _, d := range p.defs {
		if !d.Can(group, object, action) {
			continue
		}
		rules := d.RowRules(group, object)
		if len(rules) == 0 {
			return unrestrictedScope
		}
		set := make([]rowCond, 0, len(rules))
		ok := true
		for _, rl := range rules {
			v := rl.Value
			if rl.UserAttr != "" {
				v = p.Attrs[rl.UserAttr]
				if v == "" {
					ok = false
					break
				}
			}
			if rl.Ref {
				v = metadata.CanonicalUUID(v)
			}
			set = append(set, rowCond{rl.Field, v})
		}
		if ok {
			sc.sets = append(sc.sets, set)
		}
	}
	return sc
}

// conditions — ro'yxat so'roviga qo'shiladigan shartlar. deny — hech qanday qator ko'rinmaydi.
// Bir nechta turli to'plam faqat bitta umumiy maydon bo'yicha bo'lsa birlashtiriladi (OpIn);
// aks holda xato (fail-closed — murakkab YOKI hozircha qo'llab-quvvatlanmaydi).
func (sc rowScope) conditions() (conds []storage.Condition, deny bool, err error) {
	if sc.unrestricted {
		return nil, false, nil
	}
	switch len(sc.sets) {
	case 0:
		return nil, true, nil
	case 1:
		for _, c := range sc.sets[0] {
			conds = append(conds, storage.Condition{Column: c.Field, Op: storage.OpEq, Value: c.Value})
		}
		return conds, false, nil
	}
	field := ""
	var vals []string
	for _, set := range sc.sets {
		if len(set) != 1 || (field != "" && set[0].Field != field) {
			return nil, false, errRowConflict
		}
		field = set[0].Field
		vals = append(vals, set[0].Value)
	}
	return []storage.Condition{{Column: field, Op: storage.OpIn, Value: vals}}, false, nil
}

// matches — qator maydonlari doirada ekanini tekshiradi.
func (sc rowScope) matches(fields map[string]any) bool {
	if sc.unrestricted {
		return true
	}
	for _, set := range sc.sets {
		ok := true
		for _, c := range set {
			if !c.holds(fields) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// decidable - doirani aniqlaş uçun fields yetarlimi: qoidalar işlatadigan hamma maydon bor.
func (sc rowScope) decidable(fields map[string]any) bool {
	for _, set := range sc.sets {
		for _, c := range set {
			if _, ok := rowField(fields, c.Field); !ok {
				return false
			}
		}
	}
	return true
}

var errRowConflict = fmt.Errorf("foydalanuvchining rollari bir obyektni turli maydonlar bo'yicha cheklaydi — bu birlashma qo'llab-quvvatlanmaydi (bitta maydon yoki bitta rol ishlating)")

func writeRowForbidden(w http.ResponseWriter, err error) {
	msg := "bu qatorga ruxsat yo'q"
	if err != nil {
		msg = err.Error()
	}
	// Bu javob faqat çeklangan foydalanuvçiga beriladi, matnda yaşirin maydon yoki obyekt nomi bölişi mumkin.
	writeJSON(w, http.StatusForbidden, errorBody{Error: msg, Code: "forbidden", Info: &errorInfo{Restricted: err != nil}})
}

// rowGroupTable — marshrut guruhi bo'yicha jadval nomi (RLS faqat catalog/document).
func rowGroupTable(group, object string) string {
	switch group {
	case metadata.PermCatalogs:
		return postgres.CatalogTable(object)
	case metadata.PermRegisters:
		return postgres.RegisterTable(object)
	case metadata.PermInfoRegisters:
		return postgres.InfoRegisterTable(object)
	}
	return postgres.DocumentTable(object)
}

// canonicalName — sxemadagi aniq obyekt nomi (marshrut nomi katta-kichik harfga sezgir bo'lmasligi mumkin).
func (s *Server) canonicalName(group, name string) string {
	switch group {
	case metadata.PermCatalogs:
		if c, ok := s.reg().Catalog(name); ok {
			return c.Name
		}
	case metadata.PermRegisters:
		if c, ok := s.reg().Register(name); ok {
			return c.Name
		}
	case metadata.PermInfoRegisters:
		if c, ok := s.reg().InformationRegister(name); ok {
			return c.Name
		}
	default:
		if d, ok := s.reg().Document(name); ok {
			return d.Name
		}
	}
	return name
}

// checkRowAccess - id'li marshrutlar uchun (withAuth): yozuv doirada bo'lmasa false (javob - 404). Yozuv öqilmasa - xato: handler
// uni özi öqimasligi mumkin (tahrir belgisi), "ruxsat bor" deb ötkazib bölmaydi.
func (s *Server) checkRowAccess(ctx context.Context, p *principal, need routeNeed, id string) (bool, error) {
	if id == "" || (need.group != metadata.PermCatalogs && need.group != metadata.PermDocuments) {
		return true, nil
	}
	obj := s.canonicalName(need.group, need.object)
	sc := p.scope(need.group, obj, need.action)
	if sc.unrestricted {
		return true, nil
	}
	recs, err := s.Store.Find(ctx, storage.Query{
		Table: rowGroupTable(need.group, obj),
		Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}},
	})
	if err != nil {
		return false, fmt.Errorf("qator ruxsati: %w", err)
	}
	if len(recs) == 0 {
		return true, nil // mavjud emas - handler o'zi aniq xato beradi
	}
	return sc.matches(recs[0].Fields), nil
}

// errRowClosed - yozuv foydalanuvçi doirasida emas: javob withAuth'dagi "topilmadi" bilan bir xil maʼnoda.
var errRowClosed = fmt.Errorf("yozuv topilmadi: %w", storage.ErrNotFound)

// rowCheck - marşrut amalining qator doirasi. withAuth yozuvni amaldan OLDIN öqiydi; amal esa uni qayta öqiydi va orada
// yozuv boşqa doiraga ötgan bölişi mumkin (0.61). Şuning uçun yozadigan har bir amal özi öqigan va versiyasiga bog'langan
// maydonlarni şu yerdan ötkazadi: document.WithRowCheck yoki tög'ridan-tög'ri.
func (s *Server) rowCheck(r *http.Request, group, object string) func(fields map[string]any) error {
	sc := principalOf(r).scope(group, object, needFor(r).action)
	return func(fields map[string]any) error {
		if sc.matches(fields) {
			return nil
		}
		return errRowClosed
	}
}

// rowWriteOK — yaratilayotgan/o'zgartirilgan maydonlar yozuvni foydalanuvchi doirasidan chiqarib
// yubormasligini tekshiradi (before — mavjud maydonlar yoki nil).
func (s *Server) rowWriteOK(r *http.Request, group, object string, before map[string]any, patch map[string]any) bool {
	p := principalOf(r)
	sc := p.scope(group, s.canonicalName(group, object), metadata.ActionWrite)
	if sc.unrestricted {
		return true
	}
	merged := make(map[string]any, len(before)+len(patch))
	for k, v := range before {
		merged[strings.ToLower(k)] = v
	}
	for k, v := range patch {
		merged[strings.ToLower(k)] = v
	}
	return sc.matches(merged)
}

// existingFields — yozuvning joriy maydonlari (RLS o'zgartirish tekshiruvi uchun).
func (s *Server) existingFields(ctx context.Context, group, object, id string) map[string]any {
	recs, err := s.Store.Find(ctx, storage.Query{
		Table: rowGroupTable(group, s.canonicalName(group, object)),
		Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}},
	})
	if err != nil || len(recs) == 0 {
		return nil
	}
	return recs[0].Fields
}

// applyRowScope — ro'yxat so'roviga RLS shartini qo'shadi; false bo'lsa javob allaqachon yozilgan.
func (s *Server) applyRowScope(w http.ResponseWriter, r *http.Request, q *storage.Query, group, object string) bool {
	sc := principalOf(r).scope(group, s.canonicalName(group, object), metadata.ActionRead)
	conds, deny, err := sc.conditions()
	if err != nil {
		writeRowForbidden(w, err)
		return false
	}
	if deny {
		writeJSON(w, http.StatusOK, []map[string]any{})
		return false
	}
	q.Where = append(q.Where, conds...)
	return true
}

// restricted — foydalanuvchining biror roli qator cheklovi (row_access) e'lon qilganmi. Bunday foydalanuvchiga
// so'rov tilidagi hisobotlar va so'rov konsoli berilmaydi: ular RLS'ni aylanib o'tadi (fail-closed).
func (p *principal) restricted() bool {
	if p == nil || p.Admin {
		return false
	}
	for _, d := range p.defs {
		if d.HasRowRules() {
			return true
		}
	}
	return false
}

// filterMap — bitta VA-to'plamli doirani "maydon = qiymat" filtriga aylantiradi (registr so'rovlari
// faqat tenglik-filtr qabul qiladi, YOKI yo'q). deny — hech narsa ko'rinmaydi. Bir nechta to'plam —
// errRowConflict (fail-closed).
func (sc rowScope) filterMap() (m map[string]any, deny bool, err error) {
	if sc.unrestricted {
		return nil, false, nil
	}
	switch len(sc.sets) {
	case 0:
		return nil, true, nil
	case 1:
		m = make(map[string]any, len(sc.sets[0]))
		for _, c := range sc.sets[0] {
			if cur, has := m[c.Field]; has && !c.equal(cur) {
				return nil, true, nil // bir maydonga ikki xil qiymat talab qilingan: unga mos qator yöq
			}
			m[c.Field] = c.Value
		}
		return m, false, nil
	}
	return nil, false, errRowConflict
}

// scopedFilter — mijoz filtrini RLS doirasi bilan birlashtiradi. ok=false: javob yozilgan (deny — bo'sh
// natija uchun emptyBody, xato — 403). Mijoz cheklangan maydonni boshqa qiymatga filtrlasa — bo'sh natija.
func (s *Server) scopedFilter(w http.ResponseWriter, r *http.Request, group, object string, client map[string]any, emptyBody any) (map[string]any, bool) {
	sc := principalOf(r).scope(group, s.canonicalName(group, object), metadata.ActionRead)
	m, deny, err := sc.filterMap()
	if err != nil {
		writeRowForbidden(w, err)
		return nil, false
	}
	if deny {
		writeJSON(w, http.StatusOK, emptyBody)
		return nil, false
	}
	if len(m) == 0 {
		return client, true
	}
	out := make(map[string]any, len(client)+len(m))
	for k, v := range client {
		out[k] = v
	}
	for _, c := range sc.sets[0] { // filterMap bir neça töplamni rad etgan
		if cur, has := out[c.Field]; has && !c.equal(cur) {
			writeJSON(w, http.StatusOK, emptyBody)
			return nil, false
		}
		out[c.Field] = c.Value
	}
	return out, true
}

// keysAllowed — kalitlar (o'lchov xaritalari) hammasi doirada ekanini tekshiradi.
func (s *Server) keysAllowed(r *http.Request, group, object string, keys []map[string]any) bool {
	sc := principalOf(r).scope(group, s.canonicalName(group, object), metadata.ActionRead)
	for _, k := range keys {
		if !sc.matches(k) {
			return false
		}
	}
	return true
}
