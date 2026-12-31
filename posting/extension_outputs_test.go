package posting

import (
	"context"
	"testing"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Kengaytmadagi notify(...) va user_message(...) ötkaziş natijasida qoladi (2026-12-31), DebugRun ham şunday.
func TestPost_ExtensionOutputs(t *testing.T) {
	in := postedStateInput(t)
	in.Document.Extensions = []*metadata.DocumentExtensionDef{{Name: "X", TengoScript: `user_message("eslatma")` + "\n" + `notify("*", "bildirişnoma")`}}
	reg := testSchema(t)
	check := func(name string, msgs []string, notes []businesslogic.Notification) {
		t.Helper()
		if len(msgs) != 1 || msgs[0] != "eslatma" {
			t.Errorf("%s: xabarlar %v", name, msgs)
		}
		if len(notes) != 1 || notes[0].Message != "bildirişnoma" {
			t.Errorf("%s: bildirişnomalar %+v", name, notes)
		}
	}
	res, err := Post(context.Background(), reg, newFakeStore(), businesslogic.NewTengoEngine(), in)
	if err != nil {
		t.Fatal(err)
	}
	check("Post", res.Messages, res.Notifications)
	dbg, err := DebugRun(context.Background(), reg, newFakeStore(), in, nil)
	if err != nil {
		t.Fatal(err)
	}
	check("DebugRun", dbg.Messages, dbg.Notifications)
}
