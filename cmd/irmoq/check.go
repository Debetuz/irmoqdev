package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/internal/schemacheck"
	"github.com/Debetuz/irmoqdev/internal/telemetry"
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
	reg, err := metadata.LoadDirs(append([]string{*schema}, overlayDirs(*overlay)...)...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "XATO (sxema):\n%v\n", err)
		return 1
	}
	if !checkScripts(os.Stderr, append([]string{*schema}, overlayDirs(*overlay)...)) {
		return 1
	}
	counts := objectCounts(reg)
	trackSchema("check", *schema, reg, true)
	defer telemetry.Wait(3 * time.Second)
	var parts []string
	for k, n := range counts {
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", k, n))
		}
	}
	sort.Strings(parts)
	fmt.Printf("OK: sxema %s (%s)\n", reg.Version[:12], strings.Join(parts, ", "))
	for _, p := range reg.Packages {
		fmt.Printf("  paket %s %s (%s)\n", p.Name, p.Version, p.Dir)
	}
	retailHint(os.Stdout, reg)
	nonNegativeHint(os.Stdout, reg)
	minPlatformHint(os.Stdout, reg)
	return 0
}

// checkScripts - Tengo skriptlari (YAML içidagi, modullar, testlar) kompilyatsiya qilinadi: sintaksis xatosi - false,
// nomaʼlum nom - faqat ogohlantiriş (2026-12-26).
func checkScripts(w io.Writer, dirs []string) bool {
	fsys, err := schemacheck.DirFS(dirs...)
	if err != nil {
		fmt.Fprintf(w, "XATO (skript): %v\n", err)
		return false
	}
	ok := true
	for _, p := range schemacheck.Check(fsys) {
		label := "XATO (skript)"
		if p.Severity == "warning" {
			label = "OGOHLANTIRISH (skript)"
		} else {
			ok = false
		}
		fmt.Fprintf(w, "%s: %s:%d:%d: %s\n", label, p.Path, p.Line, p.Column, p.Message)
	}
	return ok
}
