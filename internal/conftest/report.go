package conftest

import (
	"encoding/xml"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

// Formats - natija ko'rinishlari: pretty (odam uchun), tap (Test Anything Protocol), junit (CI uchun XML).
var Formats = []string{"pretty", "tap", "junit"}

// Write - natijalarni tanlangan ko'rinishda yozadi.
func Write(w io.Writer, format string, results []Result) error {
	switch format {
	case "", "pretty":
		return writePretty(w, results)
	case "tap":
		return writeTAP(w, results)
	case "junit":
		return writeJUnit(w, results)
	}
	return fmt.Errorf("noma'lum ko'rinish %q (%s)", format, strings.Join(Formats, ", "))
}

// Summary - testlar, tekshiruvlar va muvaffaqiyatsizlar soni.
func Summary(results []Result) (tests, failedTests, checks, failedChecks int) {
	for _, r := range results {
		tests++
		if !r.Passed() {
			failedTests++
		}
		for _, c := range r.Checks {
			checks++
			if !c.OK {
				failedChecks++
			}
		}
	}
	return
}

func writePretty(w io.Writer, results []Result) error {
	for _, r := range results {
		status := "OK  "
		if !r.Passed() {
			status = "XATO"
		}
		fmt.Fprintf(w, "%s %s (%d tekshiruv, %s)\n", status, r.Name, len(r.Checks), r.Duration.Round(1e6))
		for _, c := range r.Checks {
			if c.OK {
				fmt.Fprintf(w, "     + %s\n", c.Name)
			} else {
				fmt.Fprintf(w, "     - %s: %s%s\n", c.Name, c.Message, at(r, c, " (", ")"))
			}
		}
		if r.Error != "" {
			fmt.Fprintf(w, "     ! skript: %s\n", r.Error)
		}
	}
	t, ft, c, fc := Summary(results)
	fmt.Fprintf(w, "\nJami: %d test (%d xato), %d tekshiruv (%d xato)\n", t, ft, c, fc)
	return nil
}

func writeTAP(w io.Writer, results []Result) error {
	n := 0
	for _, r := range results {
		n += len(r.Checks)
		if r.Error != "" {
			n++
		}
	}
	fmt.Fprintf(w, "TAP version 13\n1..%d\n", n)
	i := 0
	for _, r := range results {
		for _, c := range r.Checks {
			i++
			if c.OK {
				fmt.Fprintf(w, "ok %d - %s: %s\n", i, r.Name, tapLine(c.Name))
			} else {
				fmt.Fprintf(w, "not ok %d - %s: %s\n  ---\n  message: %q\n%s  ...\n", i, r.Name, tapLine(c.Name), c.Message, at(r, c, "  at: ", "\n"))
			}
		}
		if r.Error != "" {
			i++
			fmt.Fprintf(w, "not ok %d - %s: skript\n  ---\n  message: %q\n  ...\n", i, r.Name, r.Error)
		}
	}
	return nil
}

// at - yiqilgan tekşiruv joyi ("tests/fifo.tengo:12"), qatori nomaʼlum bölsa böş.
func at(r Result, c Check, before, after string) string {
	if c.Line == 0 {
		return ""
	}
	return fmt.Sprintf("%s%s:%d%s", before, filepath.ToSlash(r.File), c.Line, after)
}

func tapLine(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\n", " "), "#", "\\#")
}

type junitSuites struct {
	XMLName  xml.Name     `xml:"testsuites"`
	Tests    int          `xml:"tests,attr"`
	Failures int          `xml:"failures,attr"`
	Suites   []junitSuite `xml:"testsuite"`
}

type junitSuite struct {
	Name     string      `xml:"name,attr"`
	Tests    int         `xml:"tests,attr"`
	Failures int         `xml:"failures,attr"`
	Errors   int         `xml:"errors,attr"`
	Time     string      `xml:"time,attr"`
	Cases    []junitCase `xml:"testcase"`
}

type junitCase struct {
	Name    string        `xml:"name,attr"`
	Class   string        `xml:"classname,attr"`
	Failure *junitFailure `xml:"failure,omitempty"`
	Error   *junitFailure `xml:"error,omitempty"`
}

type junitFailure struct {
	Message string `xml:"message,attr"`
	Text    string `xml:",chardata"`
}

func writeJUnit(w io.Writer, results []Result) error {
	out := junitSuites{}
	for _, r := range results {
		s := junitSuite{Name: r.Name, Time: fmt.Sprintf("%.3f", r.Duration.Seconds())}
		for _, c := range r.Checks {
			jc := junitCase{Name: c.Name, Class: r.Name}
			if !c.OK {
				jc.Failure = &junitFailure{Message: c.Message, Text: c.Message + at(r, c, "\n", "")}
				s.Failures++
			}
			s.Cases = append(s.Cases, jc)
		}
		if r.Error != "" {
			s.Cases = append(s.Cases, junitCase{Name: "skript", Class: r.Name, Error: &junitFailure{Message: r.Error, Text: r.Error}})
			s.Errors++
		}
		s.Tests = len(s.Cases)
		out.Tests += s.Tests
		out.Failures += s.Failures + s.Errors
		out.Suites = append(out.Suites, s)
	}
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(out); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}
