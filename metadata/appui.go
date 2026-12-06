package metadata

import (
	"strings"
)

// Interfeys sozlamalari (2026-12-06): `kind: app` da
//
//	ui:
//	  theme: emerald         # rang sxemasi; bo'sh - default
//	  form_actions: both     # hujjat formasi tugmalari: top | bottom | both; bo'sh - bottom
//
// Bu faqat STANDART qiymatlar: administrator (hamma uchun) va foydalanuvchi (o'zi uchun)
// interfeysda boshqasini tanlashi mumkin. Yorug'/qorong'i rejim alohida (foydalanuvchi tanlovi).

// AppThemes - tayyor rang sxemalari (api/ui/style.css dagi html[data-scheme] bloklari bilan bir xil).
var AppThemes = []string{"default", "1c-taxi", "emerald", "graphite", "ocean"}

// AppFormActions - hujjat formasi tugmalar paneli joylashuvi.
var AppFormActions = []string{"bottom", "top", "both"}

// AppUIDef - `app.yaml` `ui:` bo'limi; maydonlar doim to'ldirilgan (standart qiymatlar bilan).
type AppUIDef struct {
	Theme       string
	FormActions string
}

type rawAppUI struct {
	Theme       string `yaml:"theme"`
	FormActions string `yaml:"form_actions"`
}

// DefaultAppUI - `ui:` yo'q yoki app.yaml yo'q bo'lganda.
func DefaultAppUI() AppUIDef { return AppUIDef{Theme: "default", FormActions: "bottom"} }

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
	return ui
}

// UI - sxemaning interfeys standartlari (app.yaml bo'lmasa ham to'liq qiymat).
func (r *SchemaRegistry) UI() AppUIDef {
	if r == nil || r.App == nil {
		return DefaultAppUI()
	}
	return r.App.UI
}
