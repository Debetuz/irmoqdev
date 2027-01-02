package api

import (
	"archive/zip"
	"bytes"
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

// Eski platforma yozgan suratda maxfiy fayl bölişi mumkin: u solişturişda körinmaydi, qaytarişda joriysi almaşmaydi (O203).
func TestConfigurator_VersionsOldSecret(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	base := ts.URL + "/api/v1/configurator/versions"
	_, v := doJSON(t, http.MethodPost, base, map[string]any{"note": "eski"})
	id, _ := v["id"].(string)
	file := filepath.Join(dir, historyDir, id+".zip")
	zr, err := zip.OpenReader(file)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		if err := zw.Copy(f); err != nil {
			t.Fatal(err)
		}
	}
	_ = zr.Close()
	for _, name := range []string{"app.db.auth.json", "sub/app.oidc.json"} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(`{"eski":"MAXFIY"}`))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(dir, "app.db.auth.json")
	if err := os.WriteFile(live, []byte(`{"joriy":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if resp, diff := doJSONArray(t, http.MethodGet, base+"/"+id+"/diff", nil); resp.StatusCode != http.StatusOK || len(diff) != 0 {
		t.Errorf("solişturiş: %d, %d ta fayl, farq kutilmagan", resp.StatusCode, len(diff))
	}
	if resp, rb := doJSON(t, http.MethodPost, base+"/"+id+"/rollback", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("qaytariş: %d %v", resp.StatusCode, rb)
	}
	if now, _ := os.ReadFile(live); string(now) != `{"joriy":1}` {
		t.Error("qaytariş joriy faylni almaştirdi")
	}
	if _, err := os.Stat(filepath.Join(dir, "sub")); !os.IsNotExist(err) {
		t.Error("qaytariş maxfiy faylni papkaga qöydi")
	}
}

// Havola ortidagi parol fayli yoki begona fayl versiyaga kirmaydi, oddiy fayllar surati esa olinadi (O238).
func TestHistoryFiles_Links(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "schema")
	if err := os.MkdirAll(filepath.Join(dir, "catalogs"), 0o755); err != nil {
		t.Fatal(err)
	}
	for p, data := range map[string]string{"schema/a.yaml": "a", "schema/app.db.auth.json": "maxfiy", "begona.txt": "maxfiy"} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(p)), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, target := range map[string]string{"parol.md": "schema/app.db.auth.json", "begona.md": "begona.txt", "papka.md": "schema/catalogs", "b.yaml": "schema/a.yaml"} {
		if err := os.Symlink(filepath.Join(root, filepath.FromSlash(target)), filepath.Join(dir, name)); err != nil {
			t.Skipf("havola yasab bölmadi: %v", err)
		}
	}
	files, err := historyFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || string(files["a.yaml"]) != "a" || string(files["b.yaml"]) != "a" {
		t.Errorf("suratdagi fayllar: %q", files)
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
