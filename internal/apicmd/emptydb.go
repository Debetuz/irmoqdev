package apicmd

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
)

// checkHasTables - bazada konfiguratsiyaning birorta jadvali yöq bölsa, işni boşlamasdan nima qiliş kerakligini aytadi.
// Avval bunday baza "no such table: totals_..." bilan töxtardi. Jadvallar özidan-özi yaratilmaydi: -db yöli xato
// yozilgan bölsa, foydalanuvçi bilmasdan yangi böş bazada işlab ketardi. Bir qism jadval yetişmasa bu yerda xato yöq.
func checkHasTables(ctx context.Context, want []string, have func(context.Context) ([]string, error), where string) error {
	if len(want) == 0 {
		return nil
	}
	got, err := have(ctx)
	if err != nil {
		return fmt.Errorf("baza jadvallarini öqişda xato: %w", err)
	}
	if slices.ContainsFunc(got, func(n string) bool { return slices.Contains(want, n) }) {
		return nil
	}
	if len(got) == 0 {
		return errNoTables("baza böş, jadvallar hali yaratilmagan", where)
	}
	more := ""
	if len(got) > 3 {
		more = ", ..."
		got = got[:3]
	}
	return errNoTables(fmt.Sprintf("bazada boşqa dasturning jadvallari bor (%s%s), bu konfiguratsiyaniki yöq", strings.Join(got, ", "), more), where)
}

func errNoTables(what, where string) error {
	return fmt.Errorf("%s%s.\n  - Mavjud bazani oçmoqçi bölsangiz: -db da körsatilgan manzilni tekşiring.\n  - Yangi baza bölsa: şu buyruqqa -apply-ddl qöşib, bir marta işga tuşiring (keyingi safar -apply-ddl kerak emas)", what, where)
}

// checkSQLiteFile - fayl yöq bölsa oçişdan OLDIN xato: sqlite.Open uni yaratib qöyardi.
func checkSQLiteFile(path string, want []string) error {
	if _, err := os.Stat(path); len(want) > 0 && os.IsNotExist(err) {
		return errNoTables("baza fayli topilmadi", ": "+path)
	}
	return nil
}
