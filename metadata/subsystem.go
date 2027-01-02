package metadata

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Podsistemalar (2026-12-01; 1C подсистемы, OneBase `subsystems/`): interfeys
// bo'limlari — yuqori panelda tablar, chap panelda tanlangan bo'limning guruhlari.
// Faqat interfeys tuzilishi: bazaga ta'siri yo'q, ruxsatlar rollarda qoladi.
//
//	kind: subsystem
//	name: Sales
//	synonyms: {ru: "Продажи", ...}
//	icon: cart
//	order: 20
//	dashboard: Sales            # ixtiyoriy: bo'lim tabi bosilganda ochiladigan dashbord
//	groups:
//	  - name: documents
//	    synonyms: {ru: "Документы", ...}
//	    items: [Document.Sale, Document.CustomerReturn]
//	important: [Register.Stock]  # ixtiyoriy (2026-12-06): o'z guruhida, tepada qoladi
//	hide_create: [Document.Sale] # ixtiyoriy (2026-12-07): bu hujjat "Создать" blokida chiqmaydi (ro'yxati qoladi)
//
// Bo'lim ichini UI 1C tartibida quradi (2026-12-06, "Б" varianti): tepada "Создать" (bo'limdagi
// hujjatlar, yozish huquqi bilan), keyin muallif guruhlari (ro'yxatlar: ma'lumotnoma, hujjat,
// jurnal, topshiriq, hisoblar rejasi, dashbord), "Отчёты" (hisobotlar), "Сервис" (ishlov, mapping)
// va yig'ilgan "См. также" (registrlar). `important` dagi element ko'chirilmaydi - o'z guruhida
// tepada, qalin. Bir bo'limda ikki xil element bir xil nom bilan ko'rinsa - SubsystemNameClashes
// administratorga ogohlantirish beradi ("А" varianti).
// `kind: app` (bitta fayl, ixtiyoriy): dastur sarlavhasi va bosh sahifa dashbordi.

// SubsystemIcons — o'rnatilgan ikonkalar (UI ularni SVG bilan chizadi).
var SubsystemIcons = []string{"home", "cart", "truck", "cash", "warehouse", "settings", "chart", "users", "box", "document", "book", "calculator"}

// SubsystemItemKinds — guruh elementi turi (YAML) -> UI marshrut turi.
var SubsystemItemKinds = map[string]string{
	"Catalog": "catalog", "Document": "document", "Register": "register",
	"InformationRegister": "info", "Report": "report", "Dashboard": "dashboard",
	"Processor": "processor", "Task": "task", "ChartOfAccounts": "chart",
	"AccountingRegister": "ledger", "CalculationRegister": "calcreg",
	"ChartOfAccountsMapping": "mapping", "Journal": "journal",
}

type SubsystemItem struct {
	Kind string // YAML turi: "Document", "Report", ...
	Name string
}

type SubsystemGroup struct {
	Name     string
	Synonyms LocalizedString
	Items    []SubsystemItem
}

type SubsystemDef struct {
	Name      string
	Synonyms  LocalizedString
	Icon      string
	Order     int
	Dashboard string
	Groups    []SubsystemGroup
	// Important - 1C tartibida boshqa blokka ko'chirilmaydigan elementlar (2026-12-06).
	Important []SubsystemItem
	// HideCreate - "Создать" blokida ko'rsatilmaydigan hujjatlar (2026-12-07, 1C "Командный интерфейс"):
	// hujjat bo'limda qoladi (ro'yxati), faqat yangi hujjat yaratish havolasi chiqmaydi.
	HideCreate []string
}

// AppDef — `kind: app`: dastur sarlavhasi va bosh sahifa dashbordi.
type AppDef struct {
	// Packages — app.yaml `packages:` (2026-12-12, packages.go): ulangan paket nomlari.
	Packages      []string
	Synonyms      LocalizedString
	HomeDashboard string
	// Backup — avtomatik zaxira nusxa (2026-12-01, OneBase auto-backup); nil — o'chiq.
	Backup *BackupDef
	// "Dastur haqida" oynasi ma'lumotlari (B44, 2026-12-01; 1C "О программе"); hammasi ixtiyoriy.
	Vendor      string
	Version     string // konfiguratsiya relizi: "1.0.0" yoki "1.0.0.1"
	Copyright   string
	Website     string
	MinPlatform string // B51b: konfiguratsiya talab qiladigan eng past IRMOQ versiyasi ("0.7"); bo'sh - cheklovsiz
	// Category - dastur sohasi (savdo, kochmas_mulk, buxgalteriya ...; 2026-12-12): anonim statistikada (docs/TELEMETRY.md).
	Category string
	Support  string // qo'llab-quvvatlash aloqasi (telefon, Telegram, pochta), "Сообщить об ошибке" va "О программе" (B47)
	Edition  LocalizedString
	// Logo / Icon - sxema papkasidagi rasm yo'li (masalan assets/logo.svg); bo'sh - yo'q.
	Logo string
	Icon string
	// ExeIcon - Windows dastur belgisi (.ico), `irmoq pack` .exe resursiga yozadi (B48c).
	ExeIcon string
	// Migrations - konfiguratsiya ma'lumot migratsiyalari (P9, 1C "обработчики обновления").
	Migrations []AppMigrationDef
	// HTTPAllowedDomains - P1 (2026-12-02): ishlov (processor) skriptlarida ruxsat etilgan tashqi HTTP domenlari.
	HTTPAllowedDomains []string
	// UI - interfeys standartlari (2026-12-06): rang sxemasi va hujjat tugmalari joyi.
	UI AppUIDef
	// OneCSources - 1C bazalari ulanishlari (2026-12-06, metadata/onec.go): faqat nom, manzil - bazada.
	OneCSources []OneCSourceDef
	// OutboxEndpoints - tashqi tizimlarga xabar navbati manzillari (2026-12-07, metadata/outbox.go): faqat nom.
	OutboxEndpoints []OutboxEndpointDef
	// HTTPEndpoints - nomli tashqi HTTP manzillar (2026-12-08, metadata/httpendpoint.go): faqat nom.
	HTTPEndpoints []HTTPEndpointDef
	// Mailboxes - kiruvçi poçta qutilari (2026-12-18, metadata/mailbox.go): faqat nom, server va parol - bazada.
	Mailboxes []MailboxDef
	// TelegramBots - Telegram botlari (2026-12-08, metadata/telegram.go): nom va vazifa, token - bazada.
	TelegramBots []TelegramBotDef
	// PhoneLines - telefon roboti liniyalari (O148, metadata/phone.go): nima sotilişi; SIP login va SI kaliti - bazada.
	PhoneLines []PhoneLineDef
	// Update - dasturni o'zidan yangilash (2026-12-07, B74; appupdate.go); nil - sozlanmagan.
	Update *AppUpdateDef
}

// AppMigrationDef — `app.yaml` dagi `migrations: [{version: "2.0.0", script: migrations/2_0_0.tengo}]`.
type AppMigrationDef struct {
	Version string
	Script  string
	Source  string
}

// BackupDef — `backup: {enabled: true, every: 24h, keep_last: 7, directory: ""}`.
// Directory bo'sh — baza fayli yonidagi `backups` papkasi (PostgreSQL'da — ishchi papka).
type BackupDef struct {
	Every     time.Duration
	KeepLast  int
	Directory string
}

type rawSubsystem struct {
	Kind      string            `yaml:"kind"`
	Name      string            `yaml:"name"`
	Synonyms  map[string]string `yaml:"synonyms"`
	Icon      string            `yaml:"icon"`
	Order     int               `yaml:"order"`
	Dashboard string            `yaml:"dashboard"`
	Groups    []struct {
		Name     string            `yaml:"name"`
		Synonyms map[string]string `yaml:"synonyms"`
		Items    []string          `yaml:"items"`
	} `yaml:"groups"`
	Important  []string `yaml:"important"`
	HideCreate []string `yaml:"hide_create"`
}

type rawApp struct {
	Kind          string            `yaml:"kind"`
	Synonyms      map[string]string `yaml:"synonyms"`
	HomeDashboard string            `yaml:"home_dashboard"`
	Vendor        string            `yaml:"vendor"`
	Version       string            `yaml:"version"`
	MinPlatform   string            `yaml:"min_platform"` // B51b: talab qilinadigan eng past IRMOQ versiyasi
	Category      string            `yaml:"category"`     // dastur sohasi (statistika uçun, docs/TELEMETRY.md)
	Copyright     string            `yaml:"copyright"`
	Website       string            `yaml:"website"`
	Support       string            `yaml:"support"`
	Logo          string            `yaml:"logo"` // sxema ichidagi .svg/.png (B44, "Dastur haqida")
	Icon          string            `yaml:"icon"`
	ExeIcon       string            `yaml:"exe_icon"` // B48c: .ico // kichik belgi (yuqori panel), .svg/.png
	Edition       map[string]string `yaml:"edition"`
	Backup        *struct {
		Enabled   bool   `yaml:"enabled"`
		Every     string `yaml:"every"`
		KeepLast  int    `yaml:"keep_last"`
		Directory string `yaml:"directory"`
	} `yaml:"backup"`
	Migrations []struct {
		Version string `yaml:"version"`
		Script  string `yaml:"script"`
	} `yaml:"migrations"`
	HTTPAllowedDomains []string            `yaml:"http_allowed_domains"`
	UI                 *rawAppUI           `yaml:"ui"`
	OneCSources        []rawOneCSource     `yaml:"onec_sources"`
	OutboxEndpoints    []rawOutboxEndpoint `yaml:"outbox_endpoints"`
	HTTPEndpoints      []rawOutboxEndpoint `yaml:"http_endpoints"`
	Mailboxes          []rawOutboxEndpoint `yaml:"mailboxes"`
	TelegramBots       []rawTelegramBot    `yaml:"telegram_bots"`
	PhoneLines         []rawPhoneLine      `yaml:"phone_lines"`
	Update             *rawAppUpdate       `yaml:"update"`
	Packages           []string            `yaml:"packages"` // ulangan konfiguratsiya paketlari (packages.go)
}

// parseAppBackup — `backup:` bo'limi: every — Go davomiylik (masalan 24h, 6h, 30m), kamida 10m;
// keep_last >= 0 (0 — o'chirilmaydi).
func parseAppBackup(el errorList, ra rawApp) *BackupDef {
	b := ra.Backup
	if b == nil || !b.Enabled {
		return nil
	}
	d := &BackupDef{Every: 24 * time.Hour, KeepLast: b.KeepLast, Directory: b.Directory}
	if b.Every != "" {
		v, err := time.ParseDuration(b.Every)
		if err != nil || v < 10*time.Minute {
			el.addf("backup.every", "App: backup.every %q — Go davomiyligi bo'lishi kerak (masalan 24h, 6h), kamida 10m", b.Every)
			return nil
		}
		d.Every = v
	}
	if b.KeepLast < 0 {
		el.addf("backup.keep_last", "App: backup.keep_last manfiy bo'lmasligi kerak")
		return nil
	}
	return d
}

func parseSubsystem(el errorList, rs rawSubsystem) *SubsystemDef {
	if !checkObjectName(el, "name", "Subsystem", rs.Name) {
		return nil
	}
	s := &SubsystemDef{Name: rs.Name, Synonyms: parseSynonyms(el, "synonyms", "Subsystem."+rs.Name, rs.Synonyms),
		Icon: rs.Icon, Order: rs.Order, Dashboard: rs.Dashboard}
	if rs.Icon != "" && !contains(SubsystemIcons, rs.Icon) {
		el.addf("icon", "Subsystem.%s: noma'lum ikonka %q (mavjudlari: %s)", rs.Name, rs.Icon, strings.Join(SubsystemIcons, ", "))
	}
	if len(rs.Groups) == 0 {
		el.addf("groups", "Subsystem.%s: kamida bitta guruh bo'lishi kerak", rs.Name)
	}
	seen := map[string]bool{}
	for i, g := range rs.Groups {
		p := fmt.Sprintf("groups[%d]", i)
		if !identRe.MatchString(g.Name) {
			el.addf(p+".name", "Subsystem.%s: guruh nomi identifikator bo'lishi kerak: %q", rs.Name, g.Name)
		}
		if seen[g.Name] {
			el.addf(p+".name", "Subsystem.%s: guruh %q takrorlangan", rs.Name, g.Name)
		}
		seen[g.Name] = true
		grp := SubsystemGroup{Name: g.Name, Synonyms: parseSynonyms(el, p+".synonyms", "Subsystem."+rs.Name+"."+g.Name, g.Synonyms)}
		items := map[string]bool{} // bitta guruhda bir marta: takrori menyuda ikki bir xil qator böladi (C-F46)
		for j, it := range g.Items {
			kind, name, ok := strings.Cut(it, ".")
			if _, known := SubsystemItemKinds[kind]; !ok || !known || name == "" {
				el.addf(fmt.Sprintf("%s.items[%d]", p, j), "Subsystem.%s: %q — \"Tur.Nom\" ko'rinishida bo'lishi kerak (turlar: Catalog, Document, Journal, Register, InformationRegister, Report, Dashboard, Processor, Task, ChartOfAccounts, AccountingRegister, CalculationRegister, ChartOfAccountsMapping)", rs.Name, it)
				continue
			}
			if items[it] {
				el.addf(fmt.Sprintf("%s.items[%d]", p, j), "Subsystem.%s: %q takrorlangan", rs.Name, it)
				continue
			}
			items[it] = true
			grp.Items = append(grp.Items, SubsystemItem{Kind: kind, Name: name})
		}
		s.Groups = append(s.Groups, grp)
	}
	for j, it := range rs.Important {
		kind, name, ok := strings.Cut(it, ".")
		if _, known := SubsystemItemKinds[kind]; !ok || !known || name == "" {
			el.addf(fmt.Sprintf("important[%d]", j), "Subsystem.%s: important %q - \"Tur.Nom\" ko'rinishida bo'lishi kerak", rs.Name, it)
			continue
		}
		in := false
		for _, g := range s.Groups {
			for _, gi := range g.Items {
				in = in || (gi.Kind == kind && gi.Name == name)
			}
		}
		if !in {
			el.addf(fmt.Sprintf("important[%d]", j), "Subsystem.%s: important %q bo'limning birorta guruhida yo'q", rs.Name, it)
			continue
		}
		if contains(rs.Important[:j], it) {
			el.addf(fmt.Sprintf("important[%d]", j), "Subsystem.%s: important %q takrorlangan", rs.Name, it)
			continue
		}
		s.Important = append(s.Important, SubsystemItem{Kind: kind, Name: name})
	}
	for j, it := range rs.HideCreate {
		p := fmt.Sprintf("hide_create[%d]", j)
		kind, name, ok := strings.Cut(it, ".")
		if !ok || kind != "Document" || name == "" {
			el.addf(p, "Subsystem.%s: hide_create %q - \"Document.Nom\" ko'rinishida bo'lishi kerak (\"Создать\" faqat hujjatlar uchun)", rs.Name, it)
			continue
		}
		in := false
		for _, g := range s.Groups {
			for _, gi := range g.Items {
				in = in || (gi.Kind == kind && gi.Name == name)
			}
		}
		if !in {
			el.addf(p, "Subsystem.%s: hide_create %q bo'limning birorta guruhida yo'q", rs.Name, it)
			continue
		}
		if contains(s.HideCreate, name) {
			el.addf(p, "Subsystem.%s: hide_create %q takrorlangan", rs.Name, it)
			continue
		}
		s.HideCreate = append(s.HideCreate, name)
	}
	return s
}

// IsImportant - element `important` ro'yxatidami.
func (s *SubsystemDef) IsImportant(kind, name string) bool {
	for _, it := range s.Important {
		if it.Kind == kind && it.Name == name {
			return true
		}
	}
	return false
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// objectExists — podsistema elementi sxemada bormi.
func objectExists(reg *SchemaRegistry, kind, name string) bool {
	switch kind {
	case "Catalog":
		_, ok := reg.Catalogs[name]
		return ok
	case "Document":
		_, ok := reg.Documents[name]
		return ok
	case "Register":
		_, ok := reg.Registers[name]
		return ok
	case "InformationRegister":
		_, ok := reg.InformationRegisters[name]
		return ok
	case "Report":
		_, ok := reg.Reports[name]
		return ok
	case "Dashboard":
		_, ok := reg.Dashboards[name]
		return ok
	case "Processor":
		_, ok := reg.Processors[name]
		return ok
	case "Task":
		_, ok := reg.Tasks[name]
		return ok
	case "ChartOfAccounts":
		_, ok := reg.ChartsOfAccounts[name]
		return ok
	case "AccountingRegister":
		_, ok := reg.AccountingRegisters[name]
		return ok
	case "CalculationRegister":
		_, ok := reg.CalculationRegisters[name]
		return ok
	case "ChartOfAccountsMapping":
		_, ok := reg.ChartsOfAccountsMappings[name]
		return ok
	case "Journal":
		_, ok := reg.Journals[name]
		return ok
	}
	return false
}

// linkSubsystems — elementlar va dashbordlar mavjudligini tekshiradi.
func linkSubsystems(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, s := range reg.SubsystemsOrdered() {
		fel := el.withFile(fileOf["Subsystem."+s.Name])
		if s.Dashboard != "" && !objectExists(reg, "Dashboard", s.Dashboard) {
			fel.addf("dashboard", "Subsystem.%s: Dashboard.%s topilmadi", s.Name, s.Dashboard)
		}
		for gi, g := range s.Groups {
			for ii, it := range g.Items {
				if !objectExists(reg, it.Kind, it.Name) {
					fel.addf(fmt.Sprintf("groups[%d].items[%d]", gi, ii), "Subsystem.%s: %s.%s topilmadi", s.Name, it.Kind, it.Name)
				}
			}
		}
	}
	if reg.App != nil && reg.App.HomeDashboard != "" && !objectExists(reg, "Dashboard", reg.App.HomeDashboard) {
		el.withFile(fileOf["App.app"]).addf("home_dashboard", "App: Dashboard.%s topilmadi", reg.App.HomeDashboard)
	}
}

// SubsystemsOrdered — order, keyin nom bo'yicha.
func (r *SchemaRegistry) SubsystemsOrdered() []*SubsystemDef {
	out := make([]*SubsystemDef, 0, len(r.Subsystems))
	for _, s := range r.Subsystems {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// objectTitle - menyudagi ko'rinadigan nom manbai: sinonimlar va (hisobot, dashbordda) title.
func objectTitle(reg *SchemaRegistry, kind, name string) (LocalizedString, string) {
	switch kind {
	case "Catalog":
		if d := reg.Catalogs[name]; d != nil {
			return d.Synonyms, ""
		}
	case "Document":
		if d := reg.Documents[name]; d != nil {
			return d.Synonyms, ""
		}
	case "Register":
		if d := reg.Registers[name]; d != nil {
			return d.Synonyms, ""
		}
	case "InformationRegister":
		if d := reg.InformationRegisters[name]; d != nil {
			return d.Synonyms, ""
		}
	case "Report":
		if d := reg.Reports[name]; d != nil {
			return d.Synonyms, d.Title
		}
	case "Dashboard":
		if d := reg.Dashboards[name]; d != nil {
			return d.Synonyms, d.Title
		}
	case "Processor":
		if d := reg.Processors[name]; d != nil {
			return d.Synonyms, ""
		}
	case "Task":
		if d := reg.Tasks[name]; d != nil {
			return d.Synonyms, ""
		}
	case "ChartOfAccounts":
		if d := reg.ChartsOfAccounts[name]; d != nil {
			return d.Synonyms, ""
		}
	case "AccountingRegister":
		if d := reg.AccountingRegisters[name]; d != nil {
			return d.Synonyms, ""
		}
	case "CalculationRegister":
		if d := reg.CalculationRegisters[name]; d != nil {
			return d.Synonyms, ""
		}
	case "Journal":
		if d := reg.Journals[name]; d != nil {
			return d.Synonyms, ""
		}
	}
	return nil, ""
}

// SubsystemNameClashes - "А" varianti (2026-12-06): bitta bo'limda ikki XIL element biror tilda bir xil
// nom bilan ko'rinadi (masalan hujjat va registr "Оформление подписки"). Foydalanuvchi ularni ajrata
// olmaydi. Xato emas (mavjud konfiguratsiyalar ochilaversin) - administratorga ogohlantirish.
// Nom UI bilan bir xil zanjirda: til -> en -> title -> identifikator; katta-kichik harf farqlanmaydi.
func (r *SchemaRegistry) SubsystemNameClashes() []string {
	var out []string
	for _, s := range r.SubsystemsOrdered() {
		type obj struct {
			key   string
			syn   LocalizedString
			title string
			name  string
		}
		var objs []obj
		seen := map[string]bool{}
		langs := map[string]bool{"ru": true, "uz-Cyrl": true, "uz-Latn": true, "en": true}
		for _, g := range s.Groups {
			for _, it := range g.Items {
				key := it.Kind + "." + it.Name
				if seen[key] {
					continue
				}
				seen[key] = true
				syn, title := objectTitle(r, it.Kind, it.Name)
				for l := range syn {
					langs[l] = true
				}
				objs = append(objs, obj{key, syn, title, it.Name})
			}
		}
		label := func(o obj, lang string) string {
			for _, v := range []string{o.syn[lang], o.syn["en"], o.title, o.name} {
				if strings.TrimSpace(v) != "" {
					return v
				}
			}
			return ""
		}
		langList := make([]string, 0, len(langs))
		for l := range langs {
			langList = append(langList, l)
		}
		sort.Strings(langList)
		for i := 0; i < len(objs); i++ {
			for j := i + 1; j < len(objs); j++ {
				var hit []string
				shown := ""
				for _, l := range langList {
					a := label(objs[i], l)
					if strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(label(objs[j], l))) {
						hit = append(hit, l)
						if shown == "" {
							shown = a
						}
					}
				}
				if len(hit) > 0 {
					out = append(out, fmt.Sprintf("Subsystem.%s: %s va %s menyuda bir xil nom bilan ko'rinadi: %q (%s)",
						s.Name, objs[i].key, objs[j].key, shown, strings.Join(hit, ", ")))
				}
			}
		}
	}
	return out
}
