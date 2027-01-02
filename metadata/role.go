package metadata

import (
	"fmt"
	"sort"
	"strings"
)

// RoleDef — rol (2026-10-01, RBAC birinchi versiyasi, OneBase `roles/<rol>.yaml` namunasi): qaysi
// obyektga qanday amalga ruxsat. OBYEKT darajasi; qator darajasi (RLS) hali yo'q. Bazada
// saqlanmaydi; foydalanuvchiga rol biriktirish — auth sozlamasida (api/users.go). `roles/` papkasi
// bo'lmasa hech narsa o'zgarmaydi (pay-as-you-go).
//
// Ichki `admin` roli (har doim mavjud, hamma narsaga ruxsat, foydalanuvchilar va Konfigurator) —
// shu nomli rolni YAML'da e'lon qilib bo'lmaydi.
type RoleDef struct {
	Name        string
	Description string
	Synonyms    LocalizedString

	perms map[string]map[string]map[string]bool // guruh -> obyekt nomi ("*" — hammasi) -> amal

	rows map[string]map[string][]RowRule // guruh (catalogs|documents) -> obyekt -> qator qoidalari (RLS)

	hidden map[string]map[string][]string // guruh (catalogs|documents|info_registers) -> obyekt -> yashirin maydonlar
}

// Maydonni yashirish (maskalash, 2026-10-02) qo'llanadigan guruhlar.
var HiddenFieldGroups = []string{PermCatalogs, PermDocuments, PermInfoRegisters}

// RowRule — qator darajasidagi cheklov (RLS, 2026-10-02): obyekt qatorining Field maydoni Value
// (qat'iy qiymat) yoki foydalanuvchining UserAttr atributi qiymatiga TENG bo'lgandagina rol shu
// qatorga ruxsat beradi. Bir obyektning qoidalari VA bilan birlashadi; bir foydalanuvchining bir
// necha roli — YOKI bilan (qarang api/rls.go). Faqat string/ref/enum maydonlar (tenglik).
type RowRule struct {
	Field    string
	Value    string
	UserAttr string
	// Ref - Field havola maydoni (Link'da aniqlanadi): atributdagi UUID kiçik harfga keltiriladi, bazada şunday turadi.
	Ref bool

	// Buxgalteriya registri qoidasi (Field bo'sh): provodka ko'rinadi, agar debet YOKI kredit hisobi
	// Accounts (yoki foydalanuvchi atributi AccountsAttr — vergul bilan ajratilgan) ichida bo'lsa.
	Accounts     []string
	AccountsAttr string

	// Subconto/SubcontoAttr — buxgalteriya registri qoidasi, subkonto bo'yicha (bitta tur -> qiymat | foydalanuvchi atributi nomi).
	Subconto     map[string]string
	SubcontoAttr map[string]string
}

// Ruxsat guruhlari va har birining ruxsat etilgan amallari.
const (
	PermCatalogs            = "catalogs"
	PermDocuments           = "documents"
	PermRegisters           = "registers"
	PermInfoRegisters       = "info_registers"
	PermAccountingRegisters = "accounting_registers"
	PermCharts              = "charts"
	PermReports             = "reports"
	PermDashboards          = "dashboards"
	PermDatasets            = "datasets" // 0.30 BI-0: dataset so'rovi
	PermTasks               = "tasks"
	PermProcessors          = "processors"
	PermCalcRegisters       = "calc_registers"
	PermMappings            = "mappings"
	PermHTTPServices        = "http_services"

	ActionRead  = "read"
	ActionWrite = "write"
	ActionPost  = "post"
	ActionRun   = "run"
	// ActionCreate (2026-12-17) — `interactive_create: false` hujjatni qölda yaratiş (1C "Интерактивное добавление").
	// Boşqa hujjatlarda yaratiş uçun `write` yetarli.
	ActionCreate = "create"
	// Ötkaziş huquqining bölaklari (0.59). `post` hammasini beradi (0.58 dagi rollar özgarişsiz işlaydi), `post_only` -
	// faqat ötkazişning özi, bugungi sana bilan; qolgan uçtasi unga bittalab qöşiladi (impliedBy).
	ActionPostOnly   = "post_only"
	ActionUnpost     = "unpost"      // bekor qiliş va ötkazilgan hujjatni öçirişga belgilaş
	ActionEditPosted = "edit_posted" // ötkazilgan hujjatni özgartiriş (`write` ham kerak)
	ActionBackdate   = "backdate"    // sanasi bugundan oldingi hujjatni ötkaziş va özgartiriş

	// SystemQuery — so'rov konsoli (`POST /api/v1/query`): u obyekt ruxsatlarini aylanib o'tadi,
	// shuning uchun alohida, aniq ruxsat.
	SystemQuery = "query"
	// SystemAI (B33) — SI yordamchi chati (`POST /api/v1/ai/chat`). Ma'lumot asbobi har manbaning o'qish
	// ruxsatini tekshiradi; qator cheklovi yoki yashirin maydoni bor foydalanuvchiga ma'lumot asbobi berilmaydi.
	SystemAI = "ai"
	// SystemBIAuthor (0.30 BI-3) — diagramma va dashbordni dasturda yasaş (bazada saqlanadi, egasi tahrirlaydi).
	SystemBIAuthor = "bi_author"
	// SystemPhoneCalls (O148) - telefon roboti qönğiroqlari jurnali: mijozlar raqami va suhbat matni.
	SystemPhoneCalls = "phone_calls"

	// AdminRole — ichki rol nomi.
	AdminRole = "admin"
)

var roleActions = map[string][]string{
	PermCatalogs:            {ActionRead, ActionWrite},
	PermDocuments:           {ActionRead, ActionWrite, ActionPost, ActionPostOnly, ActionUnpost, ActionEditPosted, ActionBackdate, ActionCreate},
	PermRegisters:           {ActionRead},
	PermInfoRegisters:       {ActionRead, ActionWrite},
	PermAccountingRegisters: {ActionRead},
	PermCharts:              {ActionRead, ActionWrite},
	PermReports:             {ActionRun},
	PermDashboards:          {ActionRun},
	PermDatasets:            {ActionRead},
	PermTasks:               {ActionRead, ActionWrite},
	PermProcessors:          {ActionRun},
	PermCalcRegisters:       {ActionRead},
	PermMappings:            {ActionRun},
	PermHTTPServices:        {ActionRun},
}

// ImpliedByPost - `post` özi beradigan hujjat amallari; yonida alohida yozilmaydi (parseRole).
var ImpliedByPost = []string{ActionPostOnly, ActionUnpost, ActionEditPosted, ActionBackdate}

// grants - amallar töplami action'ni beradimi: `post` bölaklarini ham beradi, `post_only` esa ötkazişni.
func grants(group string, set map[string]bool, action string) bool {
	if set[action] || group != PermDocuments {
		return set[action]
	}
	if action == ActionPost {
		return set[ActionPostOnly]
	}
	return set[ActionPost] && containsStr(ImpliedByPost, action)
}

type rawRole struct {
	Kind        string            `yaml:"kind"`
	Name        string            `yaml:"name"`
	Description string            `yaml:"description"`
	Synonyms    map[string]string `yaml:"synonyms"`
	Permissions rawRolePerms      `yaml:"permissions"`
	RowAccess   rawRowAccess      `yaml:"row_access"`
	// hidden_fields: guruh -> obyekt -> yashirin maydonlar (o'qishda ko'rinmaydi, yozib bo'lmaydi; bir neça rolda har amal
	// alohida: öqişda - `read` bergan rollar, yozişda - `write` bergan rollar böyiça).
	HiddenFields map[string]map[string][]string `yaml:"hidden_fields"`
}

type rawRowAccess struct {
	Catalogs  map[string][]rawRowRule `yaml:"catalogs"`
	Documents map[string][]rawRowRule `yaml:"documents"`
	// Registrlar (2026-10-02): qoidalar o'lchov maydonlari bo'yicha.
	Registers     map[string][]rawRowRule `yaml:"registers"`
	InfoRegisters map[string][]rawRowRule `yaml:"info_registers"`
	// Buxgalteriya registri: qoida — ruxsat etilgan hisoblar (qarang RowRule.Accounts).
	AccountingRegisters map[string][]rawRowRule `yaml:"accounting_registers"`
	// Datasets (0.30 BI-1): dataset ustunlari böyiça (tenglik).
	Datasets map[string][]rawRowRule `yaml:"datasets"`
}

type rawRowRule struct {
	Field    string  `yaml:"field"`
	Value    *string `yaml:"value"`
	UserAttr string  `yaml:"user_attr"`
	// Faqat accounting_registers: ruxsat etilgan hisoblar (kod, nom yoki ID; guruh — avlodlari bilan) yoki
	// foydalanuvchi atributi (vergul bilan ajratilgan ro'yxat).
	Accounts     []string `yaml:"accounts"`
	AccountsAttr string   `yaml:"accounts_attr"`
	// Subkonto bo'yicha (2026-10-02): provodka ko'rinadi, agar debet subkontosida (subconto_dt) YOKI kredit subkontosida
	// (subconto_ct) shu tur qiymati teng bo'lsa. Aynan BITTA tur: qiymat qat'iy (subconto) yoki foydalanuvchi atributidan (subconto_attr).
	Subconto     map[string]string `yaml:"subconto"`
	SubcontoAttr map[string]string `yaml:"subconto_attr"`
}

type rawRolePerms struct {
	Catalogs            map[string][]string `yaml:"catalogs"`
	Documents           map[string][]string `yaml:"documents"`
	Registers           map[string][]string `yaml:"registers"`
	InfoRegisters       map[string][]string `yaml:"info_registers"`
	AccountingRegisters map[string][]string `yaml:"accounting_registers"`
	Charts              map[string][]string `yaml:"charts"`
	Reports             map[string][]string `yaml:"reports"`
	Dashboards          map[string][]string `yaml:"dashboards"`
	Datasets            map[string][]string `yaml:"datasets"`
	Tasks               map[string][]string `yaml:"tasks"`
	Processors          map[string][]string `yaml:"processors"`
	CalcRegisters       map[string][]string `yaml:"calc_registers"`
	Mappings            map[string][]string `yaml:"mappings"`
	HTTPServices        map[string][]string `yaml:"http_services"`
	System              []string            `yaml:"system"`
}

func parseRole(el errorList, rr rawRole) *RoleDef {
	if !checkObjectName(el, "name", "Role", rr.Name) {
		return nil
	}
	if strings.EqualFold(rr.Name, AdminRole) {
		el.addf("name", "Role.%s: %q — ichki rol nomi, e'lon qilib bo'lmaydi (u hamma narsaga ruxsat beradi)", rr.Name, AdminRole)
		return nil
	}
	r := &RoleDef{
		Name:        rr.Name,
		Description: rr.Description,
		Synonyms:    parseSynonyms(el, "synonyms", "Role."+rr.Name, rr.Synonyms),
		perms:       map[string]map[string]map[string]bool{},
	}
	groups := map[string]map[string][]string{
		PermCatalogs: rr.Permissions.Catalogs, PermDocuments: rr.Permissions.Documents,
		PermRegisters: rr.Permissions.Registers, PermInfoRegisters: rr.Permissions.InfoRegisters,
		PermAccountingRegisters: rr.Permissions.AccountingRegisters, PermCharts: rr.Permissions.Charts,
		PermReports: rr.Permissions.Reports, PermDashboards: rr.Permissions.Dashboards, PermDatasets: rr.Permissions.Datasets,
		PermTasks: rr.Permissions.Tasks, PermProcessors: rr.Permissions.Processors,
		PermCalcRegisters: rr.Permissions.CalcRegisters, PermMappings: rr.Permissions.Mappings,
		PermHTTPServices: rr.Permissions.HTTPServices,
	}
	for _, group := range sortedStrKeys(groups) {
		objs := groups[group]
		for _, obj := range sortedStrKeys(objs) {
			p := fmt.Sprintf("permissions.%s.%s", group, obj)
			set := map[string]bool{}
			for _, a := range objs[obj] {
				if !containsStr(roleActions[group], a) {
					el.addf(p, "Role.%s: %s — %q amali noma'lum (ruxsat etilgan: %s)", rr.Name, p, a, strings.Join(roleActions[group], ", "))
					continue
				}
				set[a] = true
			}
			if group == PermDocuments && set[ActionPost] {
				for _, a := range ImpliedByPost {
					if set[a] {
						el.addf(p, "Role.%s: %s - `post` yonida %q ortiqça: `post` bekor qiliş, ötkazilganni özgartiriş va orqa sana huquqini ham beradi. Çeklaş uçun `post` örniga `post_only` yozing va keraklisini qöşing", rr.Name, p, a)
					}
				}
			}
			if r.perms[group] == nil {
				r.perms[group] = map[string]map[string]bool{}
			}
			r.perms[group][obj] = set
		}
		if group == PermDocuments && r.perms[group]["*"][ActionPost] {
			for _, obj := range sortedStrKeys(r.perms[group]) {
				if r.perms[group][obj][ActionPostOnly] {
					el.addf(fmt.Sprintf("permissions.%s.%s", group, obj), "Role.%s: %s uçun `post_only` işlamaydi: \"*\" qatorida hamma hujjatga `post` berilgan, huquqlar esa qöşiladi", rr.Name, obj)
				}
			}
		}
	}
	for group, objs := range map[string]map[string][]rawRowRule{PermCatalogs: rr.RowAccess.Catalogs, PermDocuments: rr.RowAccess.Documents, PermRegisters: rr.RowAccess.Registers, PermInfoRegisters: rr.RowAccess.InfoRegisters, PermAccountingRegisters: rr.RowAccess.AccountingRegisters, PermDatasets: rr.RowAccess.Datasets} {
		for obj, rules := range objs {
			p := fmt.Sprintf("row_access.%s.%s", group, obj)
			if len(rules) == 0 {
				el.addf(p, "Role.%s: %s — qoidalar ro'yxati bo'sh (cheklov yo'q bo'lsa e'lon qilmang)", rr.Name, p)
				continue
			}
			for _, rule := range rules {
				if group == PermAccountingRegisters {
					kinds := 0
					for _, b := range []bool{len(rule.Accounts) > 0, rule.AccountsAttr != "", len(rule.Subconto) > 0, len(rule.SubcontoAttr) > 0} {
						if b {
							kinds++
						}
					}
					if rule.Field != "" || rule.Value != nil || rule.UserAttr != "" || kinds != 1 || len(rule.Subconto) > 1 || len(rule.SubcontoAttr) > 1 {
						el.addf(p, "Role.%s: %s — buxgalteriya registri qoidasida aynan bittasi kerak: accounts, accounts_attr, subconto yoki subconto_attr (subkontoda — aynan bitta tur)", rr.Name, p)
						continue
					}
					if r.rows == nil {
						r.rows = map[string]map[string][]RowRule{}
					}
					if r.rows[group] == nil {
						r.rows[group] = map[string][]RowRule{}
					}
					r.rows[group][obj] = append(r.rows[group][obj], RowRule{Accounts: rule.Accounts, AccountsAttr: rule.AccountsAttr, Subconto: rule.Subconto, SubcontoAttr: rule.SubcontoAttr})
					continue
				}
				if len(rule.Accounts) > 0 || rule.AccountsAttr != "" || len(rule.Subconto) > 0 || len(rule.SubcontoAttr) > 0 {
					el.addf(p, "Role.%s: %s — accounts/subconto qoidalari faqat accounting_registers uchun", rr.Name, p)
					continue
				}
				if rule.Field == "" || (rule.Value == nil) == (rule.UserAttr == "") {
					el.addf(p, "Role.%s: %s — har qoidada field va aynan bittasi: value yoki user_attr kerak", rr.Name, p)
					continue
				}
				rl := RowRule{Field: rule.Field, UserAttr: rule.UserAttr}
				if rule.Value != nil {
					rl.Value = *rule.Value
				}
				if r.rows == nil {
					r.rows = map[string]map[string][]RowRule{}
				}
				if r.rows[group] == nil {
					r.rows[group] = map[string][]RowRule{}
				}
				r.rows[group][obj] = append(r.rows[group][obj], rl)
			}
		}
	}
	for group, objs := range rr.HiddenFields {
		if !containsStr(HiddenFieldGroups, group) {
			el.addf("hidden_fields."+group, "Role.%s: hidden_fields.%s — noma'lum guruh (ruxsat etilgan: %s)", rr.Name, group, strings.Join(HiddenFieldGroups, ", "))
			continue
		}
		for obj, fields := range objs {
			if len(fields) == 0 {
				el.addf("hidden_fields."+group+"."+obj, "Role.%s: hidden_fields.%s.%s — ro'yxat bo'sh", rr.Name, group, obj)
				continue
			}
			if r.hidden == nil {
				r.hidden = map[string]map[string][]string{}
			}
			if r.hidden[group] == nil {
				r.hidden[group] = map[string][]string{}
			}
			r.hidden[group][obj] = append([]string(nil), fields...)
		}
	}
	sys := map[string]bool{}
	for _, s := range rr.Permissions.System {
		if s != SystemQuery && s != SystemAI && s != SystemBIAuthor && s != SystemPhoneCalls {
			el.addf("permissions.system", "Role.%s: system ruxsati %q noma'lum (ruxsat etilgan: %s, %s, %s, %s)", rr.Name, s, SystemQuery, SystemAI, SystemBIAuthor, SystemPhoneCalls)
			continue
		}
		sys[s] = true
	}
	if len(sys) > 0 {
		r.perms["system"] = map[string]map[string]bool{"*": sys}
	}
	return r
}

func sortedStrKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Can — rol group guruhidagi obyektga action amaliga ruxsat beradimi. Obyekt nomi katta-kichik
// harfga sezgir emas; "*" — guruhdagi barcha obyektlar.
func (r *RoleDef) Can(group, object, action string) bool {
	for name, set := range r.perms[group] {
		if (name == "*" || strings.EqualFold(name, object)) && grants(group, set, action) {
			return true
		}
	}
	return false
}

// RowRules — rolning shu obyekt uchun qator qoidalari (yo'q — cheklanmagan). Obyekt nomi katta-kichik
// harfga sezgir emas.
func (r *RoleDef) RowRules(group, object string) []RowRule {
	for name, rules := range r.rows[group] {
		if strings.EqualFold(name, object) {
			return rules
		}
	}
	return nil
}

// HiddenFields — rol shu obyektda yashiradigan maydonlar (yo'q — hech narsa).
func (r *RoleDef) HiddenFields(group, object string) []string {
	for name, f := range r.hidden[group] {
		if strings.EqualFold(name, object) {
			return f
		}
	}
	return nil
}

// HasRowRules — rolda biror obyekt uchun qator cheklovi bormi.
func (r *RoleDef) HasRowRules() bool { return len(r.rows) > 0 || len(r.hidden) > 0 }

// HasRowAccess - rolda qator çeklovi bormi (yaşirin maydonlar hisobga olinmaydi).
func (r *RoleDef) HasRowAccess() bool { return len(r.rows) > 0 }

// CanSystem — tizim ruxsati (masalan SystemQuery).
func (r *RoleDef) CanSystem(perm string) bool { return r.Can("system", "*", perm) }

// linkRole — ruxsatdagi obyekt nomlari sxemada borligini tekshiradi ("*" dan tashqari).
func linkRole(el errorList, reg *SchemaRegistry, r *RoleDef) {
	exists := permObjectExists(reg)
	for _, g := range sortedStrKeys(r.perms) {
		check := exists[g]
		if check == nil { // "system"
			continue
		}
		for _, n := range sortedStrKeys(r.perms[g]) {
			if n != "*" && !check(n) {
				el.addf(fmt.Sprintf("permissions.%s.%s", g, n), "Role.%s: %s'da %q obyekti yo'q", r.Name, g, n)
			}
		}
	}
}

// PermProblem - guruh, obyekt yoki amal umuman mavjud emasligi ("" - hammasi joyida). `assert.role_can` uçun: nomida
// xato bölgan tekşiruv "ruxsat yöq" deb jim ötib ketmasin (C-F36).
func (r *SchemaRegistry) PermProblem(group, object, action string) string {
	check := permObjectExists(r)[group]
	switch {
	case group == "system":
		return ""
	case check == nil:
		return fmt.Sprintf("%q guruhi yöq (bor: %s)", group, strings.Join(sortedStrKeys(roleActions), ", "))
	case !containsStr(roleActions[group], action):
		return fmt.Sprintf("%s guruhida %q amali yöq (bor: %s)", group, action, strings.Join(roleActions[group], ", "))
	case object != "*" && !check(object):
		return fmt.Sprintf("%s guruhida %q obyekti sxemada yöq", group, object)
	}
	return ""
}

// EditPostedWithoutWrite - `edit_posted` berilgan, `write` esa berilmagan hujjatlar: ötkazilganni özgartiriş uçun
// ikkalasi kerak (C-F45). Xato emas: `write` ni foydalanuvçining boşqa roli berişi mumkin.
func (r *RoleDef) EditPostedWithoutWrite() []string {
	var out []string
	for _, obj := range sortedStrKeys(r.perms[PermDocuments]) {
		if r.perms[PermDocuments][obj][ActionEditPosted] && !r.Can(PermDocuments, obj, ActionWrite) {
			out = append(out, obj)
		}
	}
	return out
}

// permObjectExists - ruxsat guruhi böyiça obyekt sxemada bormi.
func permObjectExists(reg *SchemaRegistry) map[string]func(string) bool {
	return map[string]func(string) bool{
		PermCatalogs:            func(n string) bool { _, ok := reg.Catalogs[n]; return ok },
		PermDocuments:           func(n string) bool { _, ok := reg.Documents[n]; return ok },
		PermRegisters:           func(n string) bool { _, ok := reg.Registers[n]; return ok },
		PermInfoRegisters:       func(n string) bool { _, ok := reg.InformationRegisters[n]; return ok },
		PermAccountingRegisters: func(n string) bool { _, ok := reg.AccountingRegisters[n]; return ok },
		PermCharts:              func(n string) bool { _, ok := reg.ChartsOfAccounts[n]; return ok },
		PermReports:             func(n string) bool { _, ok := reg.Reports[n]; return ok },
		PermDashboards:          func(n string) bool { _, ok := reg.Dashboards[n]; return ok },
		PermDatasets:            func(n string) bool { _, ok := reg.Datasets[n]; return ok },
		PermTasks:               func(n string) bool { _, ok := reg.Tasks[n]; return ok },
		PermProcessors:          func(n string) bool { _, ok := reg.Processors[n]; return ok },
		PermCalcRegisters:       func(n string) bool { _, ok := reg.CalculationRegisters[n]; return ok },
		PermMappings:            func(n string) bool { _, ok := reg.ChartsOfAccountsMappings[n]; return ok },
		PermHTTPServices:        func(n string) bool { _, ok := reg.HTTPServices[n]; return ok },
	}
}

// linkRowRules — qator qoidalari sxemaga mos ekanini tekshiradi: obyekt bor, maydon bor, turi tenglik
// uchun yaroqli (string/ref/enum), va rolda shu obyektga ruxsat berilgan.
func linkRowRules(el errorList, reg *SchemaRegistry, r *RoleDef) {
	for _, group := range sortedStrKeys(r.rows) {
		for _, obj := range sortedStrKeys(r.rows[group]) {
			p := fmt.Sprintf("row_access.%s.%s", group, obj)
			var fields []FieldDef
			switch group {
			case PermCatalogs:
				c, ok := reg.Catalogs[obj]
				if !ok {
					el.addf(p, "Role.%s: %s'da %q obyekti yo'q", r.Name, group, obj)
					continue
				}
				fields = c.Attributes
			case PermAccountingRegisters:
				if _, ok := reg.AccountingRegisters[obj]; !ok {
					el.addf(p, "Role.%s: %s'da %q obyekti yo'q", r.Name, group, obj)
					continue
				}
				if !r.Can(group, obj, ActionRead) {
					el.addf(p, "Role.%s: %s — bu obyektga permissions'da ruxsat berilmagan, qator cheklovi ma'nosiz", r.Name, p)
				}
				for _, rl := range r.rows[group][obj] {
					for _, m := range []map[string]string{rl.Subconto, rl.SubcontoAttr} {
						for typ := range m {
							if _, ok := reg.SubcontoTypes[typ]; !ok {
								el.addf(p, "Role.%s: %s — subkonto turi %q yo'q", r.Name, p, typ)
							}
						}
					}
				}
				continue // hisoblar ro'yxati (maydon emas) — maydon tekshiruvi yo'q
			case PermDatasets:
				// Ustunlar (jonli dataset'da so'rovdan) keyinroq ma'lum - tekşiruv checkDatasetRowRules'da.
				if _, ok := reg.Datasets[obj]; !ok {
					el.addf(p, "Role.%s: %s'da %q obyekti yo'q", r.Name, group, obj)
				} else if !r.Can(group, obj, ActionRead) {
					el.addf(p, "Role.%s: %s — bu obyektga permissions'da ruxsat berilmagan, qator cheklovi ma'nosiz", r.Name, p)
				}
				continue
			case PermRegisters:
				d, ok := reg.Registers[obj]
				if !ok {
					el.addf(p, "Role.%s: %s'da %q obyekti yo'q", r.Name, group, obj)
					continue
				}
				fields = d.Dimensions // faqat o'lchovlar: qoldiq/aylanma so'rovlari shular bo'yicha filtrlanadi
			case PermInfoRegisters:
				d, ok := reg.InformationRegisters[obj]
				if !ok {
					el.addf(p, "Role.%s: %s'da %q obyekti yo'q", r.Name, group, obj)
					continue
				}
				fields = d.Dimensions
			default:
				d, ok := reg.Documents[obj]
				if !ok {
					el.addf(p, "Role.%s: %s'da %q obyekti yo'q", r.Name, group, obj)
					continue
				}
				fields = d.HeaderFields
			}
			if !r.Can(group, obj, ActionRead) && !r.Can(group, obj, ActionWrite) {
				el.addf(p, "Role.%s: %s — bu obyektga permissions'da ruxsat berilmagan, qator cheklovi ma'nosiz", r.Name, p)
			}
			for ri, rule := range r.rows[group][obj] {
				var f *FieldDef
				for i := range fields {
					if fields[i].Name == rule.Field {
						f = &fields[i]
					}
				}
				switch {
				case f == nil:
					el.addf(p, "Role.%s: %s — %q maydoni yo'q", r.Name, p, rule.Field)
				case f.Type != TypeString && f.Type != TypeRef && f.Type != TypeEnum:
					el.addf(p, "Role.%s: %s — %q maydoni tenglik cheklovi uchun yaroqsiz (faqat string, ref, enum)", r.Name, p, rule.Field)
				default:
					r.rows[group][obj][ri].Ref = f.Type == TypeRef
				}
			}
		}
	}
}

// linkHiddenFields — yashirin maydonlar sxemada borligini tekshiradi (hujjatda — sarlavha maydonlari).
func linkHiddenFields(el errorList, reg *SchemaRegistry, r *RoleDef) {
	for _, group := range sortedStrKeys(r.hidden) {
		for _, obj := range sortedStrKeys(r.hidden[group]) {
			p := fmt.Sprintf("hidden_fields.%s.%s", group, obj)
			var fields []FieldDef
			switch group {
			case PermCatalogs:
				c, ok := reg.Catalogs[obj]
				if !ok {
					el.addf(p, "Role.%s: %s'da %q obyekti yo'q", r.Name, group, obj)
					continue
				}
				fields = c.Attributes
			case PermDocuments:
				d, ok := reg.Documents[obj]
				if !ok {
					el.addf(p, "Role.%s: %s'da %q obyekti yo'q", r.Name, group, obj)
					continue
				}
				fields = d.HeaderFields
			default:
				d, ok := reg.InformationRegisters[obj]
				if !ok {
					el.addf(p, "Role.%s: %s'da %q obyekti yo'q", r.Name, group, obj)
					continue
				}
				fields = d.Fields // o'lchovlar yashirilmaydi (kalit)
			}
			for _, n := range r.hidden[group][obj] {
				found := false
				for _, f := range fields {
					found = found || f.Name == n
				}
				if !found {
					el.addf(p, "Role.%s: %s — %q maydoni yo'q", r.Name, p, n)
				}
			}
		}
	}
}

// PermissionGroup — ruxsat guruhi va uning amallari (Konfigurator rol formasi uchun, tartib barqaror).
type PermissionGroup struct {
	Group   string
	Actions []string
	Implied map[string][]string // umumiy amal -> u özi beradigan amallar (documents: `post`)
}

// PermissionGroups — barcha ruxsat guruhlari, e'lon qilingan tartibda.
func PermissionGroups() []PermissionGroup {
	order := []string{PermCatalogs, PermDocuments, PermRegisters, PermInfoRegisters, PermAccountingRegisters, PermCharts,
		PermReports, PermDashboards, PermDatasets, PermTasks, PermProcessors, PermCalcRegisters, PermMappings, PermHTTPServices}
	out := make([]PermissionGroup, len(order))
	for i, g := range order {
		out[i] = PermissionGroup{Group: g, Actions: append([]string(nil), roleActions[g]...)}
		if g == PermDocuments {
			out[i].Implied = map[string][]string{ActionPost: append([]string(nil), ImpliedByPost...)}
		}
	}
	return out
}

// Grants — rolning obyekt ruxsatlari (guruh -> obyekt|"*" -> amallar, e'lon tartibida) va tizim ruxsatlari.
func (r *RoleDef) Grants() (map[string]map[string][]string, []string) {
	out := map[string]map[string][]string{}
	var system []string
	for group, objs := range r.perms {
		if group == "system" {
			for a, ok := range objs["*"] {
				if ok {
					system = append(system, a)
				}
			}
			sort.Strings(system)
			continue
		}
		for obj, set := range objs {
			var acts []string
			for _, a := range roleActions[group] {
				if set[a] {
					acts = append(acts, a)
				}
			}
			if len(acts) == 0 {
				continue
			}
			if out[group] == nil {
				out[group] = map[string][]string{}
			}
			out[group][obj] = acts
		}
	}
	return out, system
}

// checkDatasetRowRules — dataset qator qoidalari ustunlari (dataset ustunlari ma'lum bo'lgandan keyin).
func checkDatasetRowRules(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.Roles) {
		r := reg.Roles[name]
		for _, obj := range sortedStrKeys(r.rows[PermDatasets]) {
			d, ok := reg.Datasets[obj]
			if !ok {
				continue
			}
			p := fmt.Sprintf("row_access.%s.%s", PermDatasets, obj)
			for _, rule := range r.rows[PermDatasets][obj] {
				f, ok := d.Field(rule.Field)
				switch {
				case rule.Field == "":
					el.withFile(fileOf["Role."+name]).addf(p, "Role.%s: %s — field (ustun) majburiy", name, p)
				case !ok:
					el.withFile(fileOf["Role."+name]).addf(p, "Role.%s: %s — %q ustuni yo'q", name, p, rule.Field)
				case f.Type != TypeString && f.Type != TypeRef && f.Type != TypeEnum && f.Type != TypeUUID:
					el.withFile(fileOf["Role."+name]).addf(p, "Role.%s: %s — %q ustuni tenglik cheklovi uçun yaroqsiz (string, ref, enum, uuid)", name, p, rule.Field)
				}
			}
		}
	}
}
