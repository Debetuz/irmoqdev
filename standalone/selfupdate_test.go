package standalone

import (
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/selfupdate"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/version"
)

// Qadoqlangan dastur yangilanishi (B74): mahsulot va versiya app.yaml dan, kalitlar - platforma + update.public_keys.
func TestAppCurrent(t *testing.T) {
	const key = "gesyDFAJ4bnuq6DGtYutlMSrlvhWDwM7XKOmVJvEj1Q="
	app := "kind: app\nversion: 1.2.0\nupdate:\n  product: savdo\n  public_keys: [\"" + key + "\"]\n"
	reg, err := metadata.LoadFS(fstest.MapFS{"app.yaml": &fstest.MapFile{Data: []byte(app)}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	cur := appCurrent("C:/x/Savdo.exe", reg)
	if cur.Product != "savdo" || cur.Version != "1.2.0" || cur.Platform != version.Version {
		t.Fatalf("current: %+v", cur)
	}
	if len(cur.Keys) != len(selfupdate.PlatformKeys) {
		// kalit platforma kaliti bilan bir xil - takrorlanmaydi
		t.Fatalf("kalitlar: %d", len(cur.Keys))
	}
	for in, want := range map[string]string{"0.0.0.0:8080": "127.0.0.1:8080", "[::]:80": "127.0.0.1:80", "10.0.0.5:8080": "10.0.0.5:8080", "127.0.0.1:1": "127.0.0.1:1"} {
		if got := loopbackAddr(in); got != want {
			t.Errorf("loopbackAddr(%s) = %s, kutilgan %s", in, got, want)
		}
	}
}
