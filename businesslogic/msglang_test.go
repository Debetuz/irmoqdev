package businesslogic

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestReject_Langs(t *testing.T) {
	run := func(ctx context.Context, script string) (*HookResult, error) {
		return RunBefore(nil, script, HookContext{Ctx: ctx, Name: "T"})
	}
	en := WithLang(context.Background(), "en", "ru")
	const m = `{ru: "Нет товара", en: "No stock"}`
	_, err := run(en, "reject("+m+")")
	var re *RejectError
	if !errors.As(err, &re) || re.Message != "No stock" || !errors.Is(err, ErrRejected) || !strings.Contains(err.Error(), "No stock") {
		t.Fatalf("reject: %v", err)
	}
	if got := re.In(WithLang(context.Background(), "ru", "")); got != "Нет товара" { // xato boşqa tildagi kişiga körsatiladi
		t.Errorf("boşqa öquvçi: %q", got)
	}
	if _, err = run(nil, "reject("+m+")"); !errors.As(err, &re) || re.Message != "No stock" { // til nomaʼlum: alifbo böyiça birinçisi
		t.Errorf("tilsiz: %v", err)
	}
	res, err := run(en, `user_message(`+m+`); user_message("oddiy")`)
	if err != nil || !slices.Equal(res.Messages, []string{"No stock", "oddiy"}) {
		t.Errorf("user_message: %v %v", res, err)
	}
	// Notöğri argument - dastur xatosi, rad etiş emas: foydalanuvçiga böş xabar çiqmasin.
	for _, bad := range []string{`{}`, `{ru: " "}`, `{ru: undefined}`, `5`, `undefined`, `["a"]`} {
		if _, err := run(en, "reject("+bad+")"); err == nil || errors.Is(err, ErrRejected) {
			t.Errorf("reject(%s): %v", bad, err)
		}
	}
	for _, bad := range []string{`{}`, `{ru: ""}`, `""`, `{en: "` + strings.Repeat("x", maxUserMessageLen+1) + `"}`} {
		if _, err := run(en, "user_message("+bad+")"); err == nil {
			t.Errorf("user_message(%.20s) qabul qilindi", bad)
		}
	}
}

func TestPickLang_Region(t *testing.T) {
	m := map[string]string{"uz-Cyrl": "К", "uz-Latn": "L", "en": "E"}
	for lang, want := range map[string]string{"uz-Latn-UZ": "L", "uz-Cyrl-UZ": "К", "uz": "К", "en-US": "E", "fr": "E"} {
		if got := pickLang(m, lang, "en"); got != want {
			t.Errorf("%s: %q, kutilgan %q", lang, got, want)
		}
	}
}

func TestPlainMessages(t *testing.T) {
	src := `if a { reject("Matn") }
reject({ru: "a", en: "b"})
reject(import("msg").no_stock("x", 1))
user_message(prefix + ": " + string(x))
ask("Rozimisiz?")
reject(string(x) + " ta")
of(org, constants, reject)
ai.ask("savol")
// reject("izoh")
log("reject(\"satr\")")
reject(err) user_message("oxiri")`
	if got, want := PlainMessages(src), []int{1, 5, 6, 11}; !slices.Equal(got, want) {
		t.Errorf("%v, kutilgan %v", got, want)
	}
}

// Matn joy qatorining bir qismiga teng kelsa, tarjima faqat xabarni almaştiradi: xato joyi qoladi.
func TestReject_TranslateKeepsPlace(t *testing.T) {
	_, err := RunBefore(nil, `reject({en: "main", ru: "запрет"})`, HookContext{Ctx: WithLang(context.Background(), "ru", ""), Name: "T"})
	if err == nil || !strings.Contains(err.Error(), "запрет") || !strings.Contains(err.Error(), "at (main):1:") {
		t.Errorf("rad etiş: %v", err)
	}
	var re *RejectError
	if !errors.As(err, &re) {
		t.Fatal(err)
	}
	if got := re.Translate(WithLang(context.Background(), "en", ""), "posting: Order: "+err.Error()); !strings.Contains(got, "rad etdi: main\n") || !strings.Contains(got, "at (main):1:") {
		t.Errorf("boşqa öquvçi: %q", got)
	}
}
