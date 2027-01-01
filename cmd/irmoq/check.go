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
	dirs := append([]string{*schema}, overlayDirs(*overlay)...)
	reg, err := metadata.LoadDirs(dirs...)
	if err != nil {
		printSchemaError(os.Stderr, dirs, err)
		return 1
	}
	if !checkScripts(os.Stderr, dirs) {
		return 1
	}
	trackSchema("check", *schema, reg, true)
	defer telemetry.Wait(3 * time.Second)
	var parts []string
	for _, g := range reg.ObjectGroups() {
		parts = append(parts, fmt.Sprintf("%s %d", g.Kind, len(g.Names)))
	}
	sort.Strings(parts)
	fmt.Printf("OK: sxema %s (%s)\n", reg.Version[:12], strings.Join(parts, ", "))
	for _, p := range reg.Packages {
		title := p.Name
		if s := p.Synonyms.Get("uz-Latn"); s != "" {
			title += " \"" + s + "\""
		}
		fmt.Printf("  paket %s %s (%s)\n", title, p.Version, p.Dir)
	}
	retailHint(os.Stdout, reg)
	nonNegativeHint(os.Stdout, reg)
	minPlatformHint(os.Stdout, reg)
	messageHint(os.Stdout, reg, dirs)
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
		ok = ok && p.Severity == "warning"
		printProblem(w, p)
	}
	return ok
}

// printSchemaError - sxema xatolari fayl qatori bilan (C-F37): avval faqat fayl va YAML yöli çiqar edi.
func printSchemaError(w io.Writer, dirs []string, err error) {
	fsys, ferr := schemacheck.DirFS(dirs...)
	if ferr != nil { // papka yoki paket oçilmadi - şuning özi sabab
		fmt.Fprintf(w, "XATO (sxema): %v\n", err)
		return
	}
	ps := schemacheck.SchemaProblems(fsys, err)
	for _, p := range ps {
		printProblem(w, p)
	}
	fmt.Fprintf(w, "Sxemada %d ta xato.\n", len(ps))
}

func printProblem(w io.Writer, p schemacheck.Problem) {
	label, where := "XATO", "sxema"
	if p.Severity == "warning" {
		label = "OGOHLANTIRISH"
	}
	if p.Script {
		where = "skript"
	}
	at := ""
	switch {
	case p.Path != "" && p.Line > 0:
		at = fmt.Sprintf("%s:%d:%d: ", p.Path, p.Line, p.Column)
	case p.Path != "":
		at = p.Path + ": "
	}
	fmt.Fprintf(w, "%s (%s): %s%s\n", label, where, at, p.Message)
}
