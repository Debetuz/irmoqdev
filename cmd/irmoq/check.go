package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
)

// langrefCmd - `irmoq langref [kontekst]` (0.34): skript API ma'lumotnomasi oddiy matnda (MCP'siz SI agentlar uçun).
// Kontekst: processor (işlov va Telegram bot), posting, fill, on_change, http, ...; bo'ş - hammasi.
func langrefCmd(args []string) int {
	ctx := ""
	if len(args) > 0 {
		ctx = args[0]
	}
	txt, err := businesslogic.LangRefText(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "XATO:", err)
		return 2
	}
	fmt.Print(txt)
	return 0
}

// checkCmd - `irmoq check -schema <papka>` (0.33): konfiguratsiyani yuklab tekşiradi (Go kerak emas). SI agentlar har
// özgarişdan keyin işlatadi: xato bo'lsa fayl va joyi bilan çiqadi, kod 1; toza bo'lsa obyektlar soni, kod 0.
func checkCmd(args []string) int {
	fl := flag.NewFlagSet("irmoq check", flag.ContinueOnError)
	schema := fl.String("schema", "", "konfiguratsiya papkasi (majburiy)")
	overlay := fl.String("overlay", "", "qatlam papkalari, vergul bilan")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if *schema == "" {
		fmt.Fprintln(os.Stderr, "XATO: -schema majburiy (irmoq check -schema <papka>)")
		return 2
	}
	layers := []string{*schema}
	for _, o := range strings.Split(*overlay, ",") {
		if o = strings.TrimSpace(o); o != "" {
			layers = append(layers, o)
		}
	}
	reg, err := metadata.LoadDirs(layers...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "XATO (sxema):\n%v\n", err)
		return 1
	}
	counts := map[string]int{
		"catalogs": len(reg.Catalogs), "documents": len(reg.Documents), "registers": len(reg.Registers),
		"information_registers": len(reg.InformationRegisters), "charts_of_accounts": len(reg.ChartsOfAccounts),
		"accounting_registers": len(reg.AccountingRegisters), "reports": len(reg.Reports), "roles": len(reg.Roles),
		"processors": len(reg.Processors), "journals": len(reg.Journals), "subsystems": len(reg.Subsystems),
		"dashboards": len(reg.Dashboards),
	}
	var parts []string
	for k, n := range counts {
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", k, n))
		}
	}
	sort.Strings(parts)
	fmt.Printf("OK: sxema %s (%s)\n", reg.Version[:12], strings.Join(parts, ", "))
	return 0
}
