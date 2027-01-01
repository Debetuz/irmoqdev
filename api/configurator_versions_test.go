package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// B54: konfiguratsiya versiyalari - surat, solishtirish, qaytarish.
func TestConfigurator_Versions(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	base := ts.URL + "/api/v1/configurator/versions"
	units := filepath.Join(dir, "catalogs", "units.yaml")
	orig, err := os.ReadFile(units)
	if err != nil {
		t.Fatal(err)
	}

	resp, v1 := doJSON(t, http.MethodPost, base, map[string]any{"note": "boshlang'ich"})
	if resp.StatusCode != http.StatusOK || v1["id"] == nil || v1["note"] != "boshlang'ich" {
		t.Fatalf("surat: %d %v", resp.StatusCode, v1)
	}
	id1 := v1["id"].(string)
	// O'zgarishsiz qayta surat - yangi versiya yozilmaydi.
	if _, again := doJSON(t, http.MethodPost, base, map[string]any{}); again["id"] != id1 {
		t.Fatalf("o'zgarishsiz surat yangi versiya yaratdi: %v", again)
	}

	// Faylni o'zgartirib, yangi fayl qo'shamiz.
	changed := strings.Replace(string(orig), "length: 50", "length: 60", 1)
	if err := os.WriteFile(units, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "releases.md"), []byte("yangi"), 0o644)

	_, diff := doJSONArray(t, http.MethodGet, base+"/"+id1+"/diff", nil)
	got := map[string]string{}
	for _, d := range diff {
		got[d["path"].(string)] = d["status"].(string)
		if d["path"] == "catalogs/units.yaml" && !strings.Contains(d["diff"].(string), "+     length: 60") {
			t.Errorf("qatorlar farqi: %v", d["diff"])
		}
	}
	if got["catalogs/units.yaml"] != "changed" || got["releases.md"] != "added" || len(got) != 2 {
		t.Fatalf("diff: %v", got)
	}

	// Qaytarish: fayl asl holiga, qo'shilgan fayl o'chadi, oldingi holat surati olinadi.
	resp, rb := doJSON(t, http.MethodPost, base+"/"+id1+"/rollback", nil)
	if resp.StatusCode != http.StatusOK || rb["restored"] != id1 || rb["before"] == id1 {
		t.Fatalf("rollback: %d %v", resp.StatusCode, rb)
	}
	if now, _ := os.ReadFile(units); string(now) != string(orig) {
		t.Fatal("units.yaml tiklanmadi")
	}
	if _, err := os.Stat(filepath.Join(dir, "releases.md")); !os.IsNotExist(err) {
		t.Fatal("qo'shilgan fayl o'chirilmadi")
	}
	_, list := doJSONArray(t, http.MethodGet, base, nil)
	if len(list) != 2 {
		t.Fatalf("versiyalar: %v", list)
	}
	// Tarix papkasi sxema tarixiga kirmaydi; noma'lum versiya - 404.
	if resp, _ := doJSON(t, http.MethodGet, base+"/20000101-000000-000/diff", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("noma'lum versiya: %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodGet, base+"/..%2F..%2Fx/diff", nil); resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("yo'l: %d", resp.StatusCode)
	}

	// Buzuq versiyaga qaytarish (sxema yuklanmaydi) - joriy holat saqlanadi.
	bad := strings.Replace(string(orig), "kind: catalog", "kind: catalog\nnoma_lum_kalit: 1", 1)
	_ = os.WriteFile(units, []byte(bad), 0o644)
	_, vBad := doJSON(t, http.MethodPost, base, map[string]any{"note": "buzuq"})
	_ = os.WriteFile(units, orig, 0o644)
	resp, _ = doJSON(t, http.MethodPost, base+"/"+vBad["id"].(string)+"/rollback", nil)
	if resp.StatusCode == http.StatusOK {
		t.Fatal("buzuq versiyaga qaytarish rad etilishi kerak edi")
	}
	if now, _ := os.ReadFile(units); string(now) != string(orig) {
		t.Fatal("rad etilgan qaytarishdan keyin joriy holat buzildi")
	}

	// Obyekt boşqa faylga köçirilgan: eski va yangi fayl birga yuklansa nom takrorlanardi. Joriy sxema buzuq bölsa ham qaytadi.
	moved := filepath.Join(dir, "catalogs", "zz_units.yaml")
	for what, text := range map[string]string{"köçirilgan": string(orig), "buzuq": bad} {
		if err := os.Remove(units); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(moved, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if resp, rb := doJSON(t, http.MethodPost, base+"/"+id1+"/rollback", nil); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %v", what, resp.StatusCode, rb)
		}
		if now, _ := os.ReadFile(units); string(now) != string(orig) {
			t.Errorf("%s: units.yaml tiklanmadi", what)
		}
		if _, err := os.Stat(moved); !os.IsNotExist(err) {
			t.Errorf("%s: yangi fayl qoldi", what)
		}
	}
}

func TestLineDiff(t *testing.T) {
	d := lineDiff([]byte("a\nb\nc\nd\ne\nf\ng\n"), []byte("a\nb\nC\nd\ne\nf\ng\nh\n"))
	for _, want := range []string{"- c", "+ C", "+ h", "  b"} {
		if !strings.Contains(d, want) {
			t.Errorf("diff'da %q yo'q:\n%s", want, d)
		}
	}
	if lineDiff([]byte("x\x00"), nil) != "(ikkilik fayl)" {
		t.Error("ikkilik fayl")
	}
}
