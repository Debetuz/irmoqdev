package uitest

import (
	"context"
	"errors"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Taşqi fayl yuklandi va yangi sxema qabul qilindi, lekin oxirgi qadam yiqildi: xato körinadi, röyxat va menyu esa yangi holatni
// körsatadi (avval eskisi qolardi va odam faylni qayta yuklardi).
func TestUI_ExtFilesUnfinishedReload(t *testing.T) {
	a := startApp(t)
	fail := true
	a.srv.OnSchemaReloaded = func(context.Context, *metadata.SchemaRegistry) error {
		if fail {
			fail = false
			return errors.New("disk tölgan")
		}
		return nil
	}
	p := newPage(t, a.url)
	has := `state.meta.reports.some((r) => r.name === "ExtraUnits")`
	p.open("/#/ext-files")
	p.until("sahifa", `document.querySelector("main textarea") && document.querySelector("main").textContent.includes(t("ext.none"))`)
	p.fill("matn", `document.querySelector("main textarea")`, "kind: report\nname: ExtraUnits\nquery: |\n  SELECT u.title AS title FROM Catalog.Units AS u\n")
	p.expectError("500")
	p.click("yuklaş", byText("main button", `t("ext.upload")`))
	p.until("xato", `document.querySelector("main .alert.err")?.textContent.includes("disk tölgan")`)
	p.until("fayl röyxatda, hisobot sxemada", `document.querySelectorAll("main tbody tr").length === 1 && `+has)
	if got := p.str(`document.querySelector("main textarea").value.includes("ExtraUnits") + "|" + document.querySelector("main tbody tr").textContent.includes(t("ext.enabled"))`); got != "true|true" {
		t.Errorf("matn va holat: %s", got)
	}
	// Keyingi amal qolgan qadamlarni ham tugatadi.
	p.click("öçiriş", byText("main tbody button", `t("ext.disable")`))
	p.until("öçdi, xato ketdi", `document.querySelector("main tbody tr").textContent.includes(t("ext.disabled")) && !document.querySelector("main .alert.err") && !`+has)
	if fail {
		t.Error("oxirgi qadam çaqirilmagan")
	}
}
