package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"regexp"
	"strings"

	"github.com/Debetuz/irmoqdev/internal/conftest"
)

// overlayDirs - "-overlay a,b" qiymatidan papkalar röyxati.
func overlayDirs(v string) []string {
	var out []string
	for _, o := range strings.Split(v, ",") {
		if o = strings.TrimSpace(o); o != "" {
			out = append(out, o)
		}
	}
	return out
}

// testCmd - `irmoq test` (B78): konfiguratsiya testlari. Xato bo'lsa chiqish kodi 1 (pre-commit va CI uchun).
func testCmd(args []string) int {
	fl := flag.NewFlagSet("irmoq test", flag.ContinueOnError)
	schema := fl.String("schema", ".", "konfiguratsiya papkasi (testlar: <papka>/tests/*.tengo)")
	overlay := fl.String("overlay", "", "qatlam papkalari, vergul bilan (ularning testlari ham bajariladi)")
	run := fl.String("run", "", "faqat nomi shu ifodaga mos testlar (regexp)")
	format := fl.String("format", "pretty", "natija ko'rinishi: pretty, tap, junit")
	out := fl.String("out", "", "natijani faylga yozish (standart - ekran)")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	opts := conftest.Options{SchemaDir: *schema, Overlays: overlayDirs(*overlay)}
	if *run != "" {
		re, err := regexp.Compile(*run)
		if err != nil {
			fmt.Fprintf(os.Stderr, "XATO: -run: %v\n", err)
			return 2
		}
		opts.Run = re
	}
	// Test serverining so'rov jurnali chiqishni bosib ketmasin (natija - pastdagi hisobot).
	log.SetOutput(io.Discard)
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	results, err := conftest.Run(context.Background(), opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		return 1
	}
	var w io.Writer = os.Stdout
	if *out != "" {
		f, err := os.Create(*out)
		if err != nil {
			fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
			return 1
		}
		defer f.Close()
		w = f
	}
	if err := conftest.Write(w, *format, results); err != nil {
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		return 2
	}
	tests, failed, checks, failedChecks := conftest.Summary(results)
	if *out != "" {
		fmt.Printf("%d test (%d xato), %d tekshiruv (%d xato) -> %s\n", tests, failed, checks, failedChecks, *out)
	}
	if failed > 0 {
		return 1
	}
	return 0
}
