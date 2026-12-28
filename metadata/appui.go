package metadata

import (
	"strings"
)

// Interfeys sozlamalari (2026-12-06): `kind: app` da
//
//	ui:
//	  theme: emerald         # rang sxemasi; bo'sh - daftar
//	  form_actions: both     # hujjat formasi tugmalari: panel | top | bottom | both (tepada, uzun hujjatda pastda ham); bo'sh - panel
//	  nav_style: popover     # menyu: sidebar (chap daraxt) | popover (1C "Меню функций"); bo'sh - sidebar
//	  form_gap: 6            # hujjat formasi bloklari orasi, px (AppFormGaps); bo'sh - platforma standarti (6)
//	  density: compact       # zichlik: normal | compact (13px, past qatorlar, kartochkasiz); bo'sh - normal
//
// Bu faqat STANDART qiymatlar: administrator (hamma uchun) va foydalanuvchi (o'zi uchun)
// interfeysda boshqasini tanlashi mumkin. Yorug'/qorong'i rejim alohida (foydalanuvchi tanlovi).

// AppThemes - tayyor rang sxemalari (api/ui/style.css dagi html[data-scheme] bloklari bilan bir xil).
// daftar (2026-12-08, standart) - qat'iy hisob dafturi: soyasiz, ingichka chiziqlar, bitta urg'u rangi,
// sariq tanlangan qator; default - avvalgi "Индиго" sxemasi.
var AppThemes = []string{"daftar", "default", "1c-taxi", "emerald", "graphite", "ocean"}

// AppFormActions - hujjat formasi tugmalar paneli joylashuvi. panel (2026-12-08, standart) - o'ngdagi qotirilgan
// panel: holat, bosqich, kelişuv, amallar va so'nggi tarix doim ko'rinadi (tor ekranda formaning tepasida).
var AppFormActions = []string{"panel", "bottom", "top", "both"}

// AppNavStyles - bo'limlar menyusi (2026-12-07; 0.33 dan standart - popover): sidebar - chap panelda joriy bo'lim daraxti; popover - 1C "Меню
// функций" kabi: bo'lim bosilganda o'ngda bo'lim tarkibi bir necha ustunli keng panelda ochiladi.
var AppNavStyles = []string{"sidebar", "popover"}

// AppDensities - interfeys zichligi (2026-12-08): normal - kartochkalar, keng qatorlar; compact - hisob
// dasturlari uslubi (13px shrift, past jadval qatorlari, kartochka o'rniga chiziqlar, jamilar bir qatorda).
var AppDensities = []string{"normal", "compact"}

// AppFormGaps - hujjat formasidagi bloklar (kartalar) orasi, px (2026-12-28): `ui.form_gap` - butun dastur uçun,
// `form.gap` - bitta hujjat formasi uçun (undan ustun). Berilmasa 6 px (style.css).
var AppFormGaps = []string{"0", "4", "6", "8", "10", "12", "16", "20", "24"}

// Sonlar ko'rinishi (2026-12-07): ming ajratgichi, kasr belgisi va nol kasrni yashirish ("590 000").
// Bo'sh group/decimal - interfeys tilining namunasi (fmt.group, fmt.decimal). Faqat ko'rsatish: bazadagi
// qiymat va kiritish (nuqta yoki vergul) o'zgarmaydi.
var (
	AppNumberGroups   = []string{"space", "none", "comma", "dot", "apostrophe"}
	AppNumberDecimals = []string{"comma", "dot"}
	AppNumberZeros    = []string{"hide", "show"}
)

// AppUIDef - `app.yaml` `ui:` bo'limi; maydonlar doim to'ldirilgan (standart qiymatlar bilan).
type AppUIDef struct {
	Theme         string
	FormActions   string
	NumberGroup   string // "" - til namunasi
	NumberDecimal string // "" - til namunasi
	NumberZeros   string // hide (standart) | show
	NavStyle      string // popover (standart, 0.33) | sidebar
	Density       string // normal (standart) | compact
	FormGap       string // "" - platforma standarti; AppFormGaps dan biri
}

type rawAppUI struct {
	Theme         string `yaml:"theme"`
	FormActions   string `yaml:"form_actions"`
	NumberGroup   string `yaml:"number_group"`
	NumberDecimal string `yaml:"number_decimal"`
	NumberZeros   string `yaml:"number_zeros"`
	NavStyle      string `yaml:"nav_style"`
	Density       string `yaml:"density"`
	FormGap       string `yaml:"form_gap"`
}

// DefaultAppUI - `ui:` yo'q yoki app.yaml yo'q bo'lganda.
func DefaultAppUI() AppUIDef {
	return AppUIDef{Theme: "daftar", FormActions: "panel", NumberZeros: "hide", NavStyle: "popover", Density: "normal"}
}

func oneOf(v string, list []string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func parseAppUI(el errorList, r *rawAppUI) AppUIDef {
	ui := DefaultAppUI()
	if r == nil {
		return ui
	}
	if v := strings.TrimSpace(r.Theme); v != "" {
		if oneOf(v, AppThemes) {
			ui.Theme = v
		} else {
			el.addf("ui.theme", "App: ui.theme %q noma'lum - %s dan biri", v, strings.Join(AppThemes, ", "))
		}
	}
	if v := strings.TrimSpace(r.FormActions); v != "" {
		if oneOf(v, AppFormActions) {
			ui.FormActions = v
		} else {
			el.addf("ui.form_actions", "App: ui.form_actions %q noma'lum - %s", v, strings.Join(AppFormActions, " | "))
		}
	}
	for _, x := range []struct {
		key, v string
		list   []string
		dst    *string
	}{
		{"number_group", r.NumberGroup, AppNumberGroups, &ui.NumberGroup},
		{"number_decimal", r.NumberDecimal, AppNumberDecimals, &ui.NumberDecimal},
		{"number_zeros", r.NumberZeros, AppNumberZeros, &ui.NumberZeros},
		{"nav_style", r.NavStyle, AppNavStyles, &ui.NavStyle},
		{"density", r.Density, AppDensities, &ui.Density},
		{"form_gap", r.FormGap, AppFormGaps, &ui.FormGap},
	} {
		if v := strings.TrimSpace(x.v); v != "" {
			if oneOf(v, x.list) {
				*x.dst = v
			} else {
				el.addf("ui."+x.key, "App: ui.%s %q noma'lum - %s", x.key, v, strings.Join(x.list, " | "))
			}
		}
	}
	if ui.NumberGroup != "" && ui.NumberGroup == ui.NumberDecimal {
		el.addf("ui.number_group", "App: ui.number_group va ui.number_decimal bir xil (%s) - son o'qib bo'lmaydi", ui.NumberGroup)
	}
	return ui
}

// UI - sxemaning interfeys standartlari (app.yaml bo'lmasa ham to'liq qiymat).
func (r *SchemaRegistry) UI() AppUIDef {
	if r == nil || r.App == nil {
		return DefaultAppUI()
	}
	return r.App.UI
}
