package businesslogic

import (
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/d5/tengo/v2"
)

// NewScript - skriptni platforma yordamchilari (decimal, irmoq/text/json modullari) va sxemaning umumiy
// modullari (`modules/*.tengo`) bilan tayyorlaydi. Konfiguratsiya testlari (`irmoq test`, B78) shu orqali
// modul funksiyalarini to'g'ridan-to'g'ri sinaydi.
func NewScript(reg *metadata.SchemaRegistry, src string) *tengo.Script {
	return newScript(reg, src).Script
}
