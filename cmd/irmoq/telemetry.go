package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Debetuz/irmoqdev/internal/telemetry"
	"github.com/Debetuz/irmoqdev/metadata"
)

// objectCounts - konfiguratsiyadagi obyektlar soni turlari bo'yiça (check çiqişi va statistika uçun).
func objectCounts(reg *metadata.SchemaRegistry) map[string]int {
	return map[string]int{
		"catalogs": len(reg.Catalogs), "documents": len(reg.Documents), "registers": len(reg.Registers),
		"information_registers": len(reg.InformationRegisters), "charts_of_accounts": len(reg.ChartsOfAccounts),
		"accounting_registers": len(reg.AccountingRegisters), "reports": len(reg.Reports), "roles": len(reg.Roles),
		"processors": len(reg.Processors), "journals": len(reg.Journals), "subsystems": len(reg.Subsystems),
		"dashboards": len(reg.Dashboards),
	}
}

// trackSchema - loyiha hodisasini anonim statistikaga yuboradi (docs/TELEMETRY.md). hints - variantni aniqlaş uçun
// fayl nomlari (pack: -out, run: -db): nomida "demo" bo'lsa dasturning demo varianti alohida loyiha.
func trackSchema(event, schemaDir string, reg *metadata.SchemaRegistry, daily bool, hints ...string) {
	info := telemetry.Info{SchemaDir: schemaDir, Daily: daily, AppKey: appKey(reg), Variant: appVariant(schemaDir, hints...)}
	if reg != nil {
		info.Objects = objectCounts(reg)
		if reg.App != nil {
			info.Category = reg.App.Category
		}
	}
	telemetry.Track(event, info)
}

// appKey - dastur nomi: app.yaml update.product, bo'lmasa sinonim (en, ru, uz-Latn, uz-Cyrl). Bo'ş - noma'lum.
func appKey(reg *metadata.SchemaRegistry) string {
	if reg == nil || reg.App == nil {
		return ""
	}
	if reg.App.Update != nil && strings.TrimSpace(reg.App.Update.Product) != "" {
		return reg.App.Update.Product
	}
	for _, l := range []string{"en", "ru", "uz-Latn", "uz-Cyrl"} {
		if v := strings.TrimSpace(reg.App.Synonyms[l]); v != "" {
			return v
		}
	}
	return ""
}

// appVariant - "demo", agar konfiguratsiya papkasining yoki berilgan faylning (exe, baza) özi nomida "demo" bo'lsa.
// Faqat oxirgi qism qaraladi: yuqoridagi papkalar nomi (masalan "DemoFor_...") hisobga olinmaydi.
func appVariant(schemaDir string, hints ...string) string {
	for _, p := range append([]string{schemaDir}, hints...) {
		if p == "" {
			continue
		}
		if strings.Contains(strings.ToLower(filepath.Base(filepath.Clean(p))), "demo") {
			return "demo"
		}
	}
	return ""
}

// trackRun - `irmoq run -schema <papka>`: loyiha kuniga bir marta (server uzoq ishlaydi, yuboriş fonda).
func trackRun(args []string) {
	schema, db := "", ""
	for i, a := range args {
		a = strings.TrimLeft(a, "-")
		if a == "schema" && i+1 < len(args) {
			schema = args[i+1]
		} else if strings.HasPrefix(a, "schema=") {
			schema = strings.TrimPrefix(a, "schema=")
		} else if a == "db" && i+1 < len(args) {
			db = args[i+1]
		} else if strings.HasPrefix(a, "db=") {
			db = strings.TrimPrefix(a, "db=")
		}
	}
	if schema == "" {
		return
	}
	reg, err := metadata.LoadDir(schema)
	if err != nil {
		reg = nil
	}
	trackSchema("run", schema, reg, true, db)
}

// telemetryCmd - `irmoq telemetry status|on|off|show|tag <teg>|tag none`.
func telemetryCmd(args []string) int {
	sub := "status"
	if len(args) > 0 {
		sub = args[0]
	}
	c, _, err := telemetry.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "XATO:", err)
		return 1
	}
	save := func() int {
		if err := telemetry.Save(c); err != nil {
			fmt.Fprintln(os.Stderr, "XATO:", err)
			return 1
		}
		return 0
	}
	switch sub {
	case "status":
		on, why, c := telemetry.Status()
		if on {
			fmt.Println("Anonim statistika: yoqiq")
		} else {
			fmt.Printf("Anonim statistika: o'çiq (%s)\n", why)
		}
		if c.InstallID != "" {
			fmt.Println("O'rnatiş ID:", c.InstallID)
		}
		tag := c.Tag
		if t := os.Getenv("IRMOQ_TELEMETRY_TAG"); t != "" {
			tag = t + " (IRMOQ_TELEMETRY_TAG)"
		}
		if tag == "" {
			tag = "-"
		}
		fmt.Println("Teg:", tag)
		agent := telemetry.Agent()
		if agent == "" {
			agent = "yo'q (qöl bilan)"
		}
		fmt.Println("SI agent (hozirgi muhit):", agent)
		fmt.Println("Batafsil:", telemetry.DocURL)
		return 0
	case "on":
		c.Disabled = false
		if r := save(); r != 0 {
			return r
		}
		fmt.Println("Anonim statistika yoqildi.")
		return 0
	case "off":
		c.Disabled = true
		c.NoticeShown = true
		if r := save(); r != 0 {
			return r
		}
		fmt.Println("Anonim statistika o'çirildi. Şu kompyuterdan (şu foydalanuvçi) hech narsa yuborilmaydi.")
		return 0
	case "tag":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "XATO: irmoq telemetry tag <teg> (masalan owner) yoki irmoq telemetry tag none")
			return 2
		}
		t := strings.ToLower(strings.TrimSpace(args[1]))
		if t == "none" || t == "-" {
			c.Tag = ""
		} else if !telemetry.ValidTag(t) {
			fmt.Fprintln(os.Stderr, "XATO: teg - kiçik lotin harflari, raqam, _ va - (32 belgigaça)")
			return 2
		} else {
			c.Tag = t
		}
		if r := save(); r != 0 {
			return r
		}
		fmt.Printf("Teg: %q\n", c.Tag)
		return 0
	case "show":
		b, _ := json.MarshalIndent(telemetry.Sample(), "", "  ")
		fmt.Println("Yuboriladigan xabar namunasi (pack):")
		fmt.Println(string(b))
		return 0
	}
	fmt.Fprintln(os.Stderr, "XATO: irmoq telemetry status|on|off|show|tag <teg>|tag none")
	return 2
}
