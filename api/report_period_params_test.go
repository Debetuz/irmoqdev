package api

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/query"
)

// Davr oxiri parametrlari bitta röyxat: server ularni davrga kirmaydigan çegara deb oladi, oyna esa oxirgi kun qilib söraydi va keyingi
// kun boşini yuboradi. Nom faqat bittasida bölsa, hisobot oxirgi kunni taşlab ketadi.
func TestReport_PeriodEndNames(t *testing.T) {
	js, err := os.ReadFile("ui/app.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`const DATE_TO_PARAMS = \[([^\]]*)\]`).FindSubmatch(js)
	if m == nil {
		t.Fatal("DATE_TO_PARAMS topilmadi")
	}
	ui := strings.Split(strings.NewReplacer(`"`, "", " ", "").Replace(string(m[1])), ",")
	if slices.Sort(ui); !slices.Equal(ui, slices.Sorted(slices.Values(query.PeriodEndParams))) {
		t.Errorf("oynada %v, serverda %v", ui, query.PeriodEndParams)
	}
	at := time.Date(2027, 1, 15, 10, 0, 0, 0, time.UTC)
	for _, n := range query.PeriodEndParams {
		if got, want := builtinDateParam(n, at), builtinDateParam("To", at); got != want {
			t.Errorf("%s standart qiymati %q, kutilgan %q", n, got, want)
		}
	}
	for _, n := range periodStartParams {
		if got, want := builtinDateParam(n, at), builtinDateParam("From", at); got != want {
			t.Errorf("%s standart qiymati %q, kutilgan %q", n, got, want)
		}
	}
}
