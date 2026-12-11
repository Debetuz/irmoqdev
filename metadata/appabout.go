package metadata

import (
	"fmt"
	"github.com/Debetuz/irmoqdev/version"
	"regexp"
	"strings"
)

// "Dastur haqida" ma'lumotlari (B44, 2026-12-01; 1C "О программе"): `kind: app` da
// vendor/version/copyright/website/edition, pullik nashr qatlami uchun esa kichik
// `kind: app_edition` (nashr nomi va relizni asos app.yaml'ni nusxalamasdan almashtiradi).
//
//	kind: app_edition
//	edition: {ru: "Управленческий учет", uz-Latn: "Boşqaruv hisobi", en: "Management accounting"}
//	version: "1.0.0"

// appVersionRe - reliz raqami: nuqta bilan ajratilgan 2..4 ta raqam ("1.0", "1.0.0", "1.0.0.1").
var appVersionRe = regexp.MustCompile(`^[0-9]+(\.[0-9]+){1,3}$`)

// appCategoryRe - `category:` (dastur sohasi): kiçik lotin harflari, raqam va _.
var appCategoryRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)

// AppEditionDef - `kind: app_edition` (bitta fayl, ixtiyoriy): app.edition/app.version'ni almashtiradi.
type AppEditionDef struct {
	Edition     LocalizedString
	Version     string
	MinPlatform string // B51b: pullik qatlam talab qiladigan platforma (asosnikidan yuqori bo'lsa shu olinadi)
}

type rawAppEdition struct {
	Kind        string            `yaml:"kind"`
	Edition     map[string]string `yaml:"edition"`
	Version     string            `yaml:"version"`
	MinPlatform string            `yaml:"min_platform"`
}

// checkAppVersion - bo'sh bo'lishi mumkin; aks holda 2..4 ta nuqta bilan ajratilgan raqam.
func checkAppVersion(el errorList, owner, v string) string {
	if v == "" {
		return ""
	}
	if !appVersionRe.MatchString(v) {
		el.addf("version", "%s: version %q noto'g'ri - nuqta bilan ajratilgan 2-4 ta raqam bo'lishi kerak (masalan 1.0.0)", owner, v)
		return ""
	}
	return v
}

// checkAppWebsite - bo'sh yoki http:// / https:// bilan boshlanadigan manzil.
func checkAppWebsite(el errorList, v string) string {
	if v == "" {
		return ""
	}
	if !strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://") {
		el.addf("website", "App: website %q http:// yoki https:// bilan boshlanishi kerak", v)
		return ""
	}
	return v
}

// parseAppAbout - rawApp'ning "dastur haqida" maydonlarini AppDef'ga o'tkazadi.
func parseAppAbout(el errorList, ra rawApp, app *AppDef) {
	app.Vendor = ra.Vendor
	app.Copyright = ra.Copyright
	app.Website = checkAppWebsite(el, ra.Website)
	app.Support = strings.TrimSpace(ra.Support)
	if len([]rune(app.Support)) > 200 {
		el.addf("support", "App: support 200 belgidan uzun")
		app.Support = ""
	}
	app.Version = checkAppVersion(el, "App", ra.Version)
	app.MinPlatform = checkAppVersion(el, "App.min_platform", ra.MinPlatform)
	if c := strings.TrimSpace(ra.Category); c != "" {
		if !appCategoryRe.MatchString(c) {
			el.addf("category", "App: category %q - kiçik lotin harflari, raqam va _ (2-32 belgi), masalan savdo, kochmas_mulk", c)
		} else {
			app.Category = c
		}
	}
	app.Edition = parseSynonyms(el, "edition", "App.edition", ra.Edition)
	app.Logo = checkAppImage(el, "logo", ra.Logo)
	app.Icon = checkAppImage(el, "icon", ra.Icon)
	if ra.ExeIcon != "" {
		if !strings.HasSuffix(strings.ToLower(ra.ExeIcon), ".ico") || strings.Contains(ra.ExeIcon, "..") || strings.HasPrefix(ra.ExeIcon, "/") || strings.Contains(ra.ExeIcon, ":") {
			el.addf("exe_icon", "App: exe_icon %q - sxema ichidagi nisbiy .ico yo'l bo'lishi kerak", ra.ExeIcon)
		} else {
			app.ExeIcon = ra.ExeIcon
		}
	}
	seenVer := map[string]bool{}
	for i, m := range ra.Migrations {
		p := fmt.Sprintf("migrations[%d]", i)
		if m.Version == "" {
			el.addf(p+".version", "App: migratsiya versiyasi bo'sh bo'lmasligi kerak")
			continue
		}
		ver := checkAppVersion(el, p+".version", m.Version)
		if ver != "" && seenVer[ver] {
			el.addf(p+".version", "App: migratsiya versiyasi %q takrorlangan", ver)
		}
		seenVer[ver] = true
		if m.Script == "" || strings.HasPrefix(m.Script, "/") || strings.Contains(m.Script, "\\") || strings.Contains(m.Script, "..") || strings.Contains(m.Script, ":") || !strings.HasSuffix(strings.ToLower(m.Script), ".tengo") {
			el.addf(p+".script", "App: migratsiya skripti %q - sxema ichidagi nisbiy .tengo yo'l bo'lishi kerak", m.Script)
			continue
		}
		app.Migrations = append(app.Migrations, AppMigrationDef{Version: ver, Script: m.Script})
	}
	for i, d := range ra.HTTPAllowedDomains {
		d = strings.ToLower(strings.TrimSpace(d))
		if d == "" || strings.ContainsAny(d, "/:\\ ") {
			el.addf(fmt.Sprintf("http_allowed_domains[%d]", i), "App: http_allowed_domains[%d] %q — faqat domen nomi bo'lishi kerak (masalan \"cbu.uz\")", i, ra.HTTPAllowedDomains[i])
			continue
		}
		app.HTTPAllowedDomains = append(app.HTTPAllowedDomains, d)
	}
}

// checkAppImage - sxema ichidagi nisbiy yo'l: .svg yoki .png, ".." va mutlaq yo'lsiz.
// Fayl mavjudligi LoadFS oxirida tekshiriladi (checkAppImageFiles).
func checkAppImage(el errorList, field, v string) string {
	if v == "" {
		return ""
	}
	low := strings.ToLower(v)
	if strings.HasPrefix(v, "/") || strings.Contains(v, "\\") || strings.Contains(v, "..") || strings.Contains(v, ":") ||
		!(strings.HasSuffix(low, ".svg") || strings.HasSuffix(low, ".png")) {
		el.addf(field, "App: %s %q - sxema ichidagi nisbiy .svg yoki .png yo'l bo'lishi kerak", field, v)
		return ""
	}
	return v
}

func parseAppEdition(el errorList, re rawAppEdition) *AppEditionDef {
	e := &AppEditionDef{
		Edition:     parseSynonyms(el, "edition", "AppEdition.edition", re.Edition),
		Version:     checkAppVersion(el, "AppEdition", re.Version),
		MinPlatform: checkAppVersion(el, "AppEdition.min_platform", re.MinPlatform),
	}
	if e.Edition == nil && e.Version == "" && e.MinPlatform == "" {
		el.addf("edition", "AppEdition: edition yoki version ko'rsatilishi kerak")
		return nil
	}
	return e
}

// applyAppEdition - app_edition app.edition/app.version'ni almashtiradi (faqat ko'rsatilganini).
func applyAppEdition(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	if reg.AppEdition == nil {
		return
	}
	if reg.App == nil {
		el.withFile(fileOf["AppEdition.edition"]).addf("kind", "kind: app_edition uchun kind: app fayli kerak")
		return
	}
	if reg.AppEdition.Edition != nil {
		reg.App.Edition = reg.AppEdition.Edition
	}
	if reg.AppEdition.Version != "" {
		reg.App.Version = reg.AppEdition.Version
	}
	if mp := reg.AppEdition.MinPlatform; mp != "" && version.Compare(mp, reg.App.MinPlatform) > 0 {
		reg.App.MinPlatform = mp
	}
}

// checkMinPlatform - B51b (1C "Режим совместимости" ning teskari tomoni): konfiguratsiya joriy IRMOQ'dan
// yangiroq platformani talab qilsa yuklash aniq xabar bilan rad etiladi (yarim ishlaydigan dastur o'rniga).
func checkMinPlatform(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	if reg.App == nil || reg.App.MinPlatform == "" {
		return
	}
	if version.Compare(version.Version, reg.App.MinPlatform) < 0 {
		el.withFile(fileOf["App.app"]).addf("min_platform", "bu konfiguratsiya IRMOQ %s yoki yangiroq platformani talab qiladi, joriy platforma %s - platformani yangilang", reg.App.MinPlatform, version.Version)
	}
}
