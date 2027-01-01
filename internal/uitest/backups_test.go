package uitest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/autobackup"
	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// Zaxira xatosi har sahifada administratorga körinadi, bartaraf bölgaç ketadi; sahifada böş joy bor (O144).
func TestUI_BackupProblem(t *testing.T) {
	a := startApp(t)
	broken := true
	a.srv.Backups = &autobackup.Runner{Dir: testutil.TempDir(t), Prefix: "x-", Ext: ".db", Every: time.Hour, KeepLast: 2,
		Need: func() int64 { return 1 },
		Do: func(context.Context, string, time.Time) (string, error) {
			if broken {
				return "", errors.New("disk uzildi")
			}
			return "x.db", nil
		}}
	_, _ = a.srv.Backups.Now(context.Background())
	p := newPage(t, a.url)
	box := `document.getElementById("backup-notice")`
	p.open("/#/")
	p.until("ogohlantiriş", `!`+box+`.hidden && `+box+`.textContent === t("backup.problems") && `+box+`.title.includes("disk uzildi")`)
	p.click("tafsilot", box+`.querySelector("a")`)
	now := byText("main button", `t("backup.now")`)
	p.until("zaxira sahifasi", `!!`+now+` && document.querySelector("main").textContent.includes(t("backup.free"))`)
	broken = false
	p.click("hozir nusxa", now)
	p.until("ogohlantiriş ketdi", box+`.hidden`)
}
