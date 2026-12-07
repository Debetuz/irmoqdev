package metadata

import (
	"encoding/base64"
	"net/url"
	"regexp"
)

// AppUpdateDef - `app.yaml` `update:` bo'limi (2026-12-07, B74 / B50e): qadoqlangan dasturni o'zidan yangilash.
//
//	update:
//	  product: savdo          # yangilanish shu nomli mahsulot uchun imzolangan bo'lishi kerak
//	  url: https://example.uz/savdo/latest.update.json   # ixtiyoriy kanal (imzolangan manifest)
//	  public_keys: ["base64..."]                          # ixtiyoriy: yetkazuvchining ochiq kalitlari
//
// Platforma kalitlari (internal/selfupdate.PlatformKeys) har doim ishonchli.
type AppUpdateDef struct {
	Product    string
	URL        string
	PublicKeys []string
}

type rawAppUpdate struct {
	Product    string   `yaml:"product"`
	URL        string   `yaml:"url"`
	PublicKeys []string `yaml:"public_keys"`
}

var productRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

func parseAppUpdate(el errorList, r *rawAppUpdate) *AppUpdateDef {
	if r == nil {
		return nil
	}
	d := &AppUpdateDef{Product: r.Product, URL: r.URL, PublicKeys: r.PublicKeys}
	if !productRe.MatchString(r.Product) {
		el.addf("update.product", "App: update.product %q - kichik lotin harf, raqam, - yoki _ (masalan savdo)", r.Product)
	}
	if r.URL != "" {
		if u, err := url.Parse(r.URL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			el.addf("update.url", "App: update.url %q - http(s) manzil bo'lishi kerak", r.URL)
		}
	}
	for i, k := range r.PublicKeys {
		if b, err := base64.StdEncoding.DecodeString(k); err != nil || len(b) != 32 {
			el.addf("update.public_keys", "App: update.public_keys[%d] - base64 ed25519 ochiq kalit (32 bayt) bo'lishi kerak", i)
		}
	}
	return d
}

// UpdateProduct - yangilanish mahsulot nomi: `update.product` yoki bo'sh (sozlanmagan).
func (r *SchemaRegistry) UpdateProduct() string {
	if r == nil || r.App == nil || r.App.Update == nil {
		return ""
	}
	return r.App.Update.Product
}
