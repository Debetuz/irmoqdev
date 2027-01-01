package api

import (
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// Sxema fayli joyida qayta yozilmaydi: yoziş yarmida uzilgan dastur buzuq fayl qoldirsa, u qayta oçilmasdi. Yangi mazmun yonidagi
// faylga yozilib, nomi almaşadi - şuning uçun eski faylga ulangan ikkinçi nom (hard link) eski mazmunda qoladi.
func TestDirFiles_WriteReplacesWhole(t *testing.T) {
	dir := t.TempDir()
	d := dirFiles{root: dir}
	read := func(rel string) string {
		b, err := d.Read(rel)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if err := d.Write("catalogs/a.yaml", []byte("eski")); err != nil {
		t.Fatal(err)
	}
	file, old := filepath.Join(dir, "catalogs", "a.yaml"), filepath.Join(dir, "asl")
	if err := os.Link(file, old); err != nil {
		t.Skip("hard link yöq: ", err)
	}
	if err := os.Chmod(file, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := d.Write("catalogs/a.yaml", []byte("yangi")); err != nil {
		t.Fatal(err)
	}
	if a, b := read("catalogs/a.yaml"), read("asl"); a != "yangi" || b != "eski" {
		t.Errorf("fayl %q, eskisi %q: joyida yozilgan", a, b)
	}
	if st, err := os.Stat(file); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("huquqi özgardi: %v %v", st.Mode(), err)
	}

	// Yozib bölmasa eskisi butun qoladi: faqat öqişga oçiq fayl, nomi papka bilan band fayl.
	if err := os.Chmod(file, 0o444); err != nil {
		t.Fatal(err)
	}
	if err := d.Write("catalogs/a.yaml", []byte("boşqa")); err == nil && os.Getuid() != 0 {
		t.Error("faqat öqişga oçiq fayl almaştirildi")
	}
	if got := read("catalogs/a.yaml"); got != "yangi" && os.Getuid() != 0 {
		t.Errorf("fayl özgardi: %q", got)
	}
	_ = os.Chmod(file, 0o600)
	if err := os.Mkdir(filepath.Join(dir, "catalogs", "b.yaml"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := d.Write("catalogs/b.yaml", []byte("x")); err == nil {
		t.Error("papka örniga fayl yozildi")
	}

	// Havola havola bölib qoladi, mazmuni asl faylda almaşadi.
	link := filepath.Join(dir, "catalogs", "c.yaml")
	if err := os.Symlink(file, link); err == nil {
		if err := d.Write("catalogs/c.yaml", []byte("havoladan")); err != nil {
			t.Fatal(err)
		}
		if st, err := os.Lstat(link); err != nil || st.Mode()&fs.ModeSymlink == 0 || read("catalogs/a.yaml") != "havoladan" {
			t.Errorf("havola buzildi: %v %v", st, err)
		}
	}
	// Havola körsatgan fayl hali yöq bölsa u tuziladi, havolaning özi qoladi.
	if err := os.Symlink("yöq.yaml", filepath.Join(dir, "catalogs", "d.yaml")); err == nil {
		if err := d.Write("catalogs/d.yaml", []byte("yangi asl")); err != nil {
			t.Fatal(err)
		}
		st, err := os.Lstat(filepath.Join(dir, "catalogs", "d.yaml"))
		if err != nil || st.Mode()&fs.ModeSymlink == 0 || read("catalogs/yöq.yaml") != "yangi asl" {
			t.Errorf("havola oddiy faylga aylandi: %v %v", st, err)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "catalogs", "*.tmp")); len(left) != 0 {
		t.Errorf("vaqtinçalik fayl qoldi: %v", left)
	}
}

// Vaqtinçalik fayl har safar yangidan oçiladi: uzilgan yozişdan qolgani (kengroq huquqli yoki boşqa faylga ulangan) işlatilmaydi.
func TestDirFiles_WriteFreshTemp(t *testing.T) {
	d := dirFiles{root: t.TempDir()}
	for rel, data := range map[string]string{"a.yaml": "eski", "begona": "begona"} {
		if err := d.Write(rel, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(d.full("begona"), d.full(".a.yaml.tmp")); err != nil {
		t.Skip("hard link yöq: ", err)
	}
	if err := d.Write("a.yaml", []byte("yangi")); err != nil {
		t.Fatal(err)
	}
	if b, _ := d.Read("begona"); string(b) != "begona" {
		t.Errorf("qolib ketgan vaqtinçalik fayl orqali boşqa fayl yozildi: %q", b)
	}
}

// Sxemaga töğri kelmaydigan özgariş diskka umuman tuşmaydi: avval yozilib, keyin qaytarilsa, orada uzilgan dastur (tok öçişi)
// buzuq sxema bilan qolib, qayta oçilmasdi.
func TestConfigurator_RejectedNeverWritten(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	base := ts.URL + "/api/v1/configurator"
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	state := func() map[string]time.Time {
		t.Helper()
		out := map[string]time.Time{}
		err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				if e != nil && e.Name() == historyDir {
					return fs.SkipDir
				}
				return err
			}
			st, err := e.Info()
			if err != nil {
				return err
			}
			out[p] = st.ModTime()
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	units := filepath.Join(dir, "catalogs", "units.yaml")
	good := readText(t, units)
	if err := os.WriteFile(units, []byte(good+"bogus: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, bad := doJSON(t, http.MethodPost, base+"/versions", map[string]any{"note": "buzuq"})
	if err := os.WriteFile(units, []byte(good), 0o644); err != nil {
		t.Fatal(err)
	}
	for p := range state() {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		method, url string
		body        any
	}{
		{"PUT", "/file?path=catalogs/units.yaml", map[string]any{"content": "kind: catalog\nname: Units\nbogus: 1\n"}},
		{"PUT", "/file?path=catalogs/new.yaml", map[string]any{"content": "kind: catalog\nname: New\nbogus: 1\n"}},
		{"PUT", "/object/document/Sale", map[string]any{"set": map[string]any{"order_by": "bogus"}}},
		{"PUT", "/reports/StockByItem", map[string]any{"query": "SELECT a FROM Bogus.X"}},
		{"PUT", "/reports/New", map[string]any{"query": "SELECT a FROM Bogus.X"}},
		{"PUT", "/documents/Sale/form", map[string]any{"groups": []any{map[string]any{"title": "x", "fields": []any{"bogus"}}}}},
		{"PUT", "/roles/Accountant", map[string]any{"permissions": map[string]any{"catalogs": map[string]any{"Bogus": []any{"read"}}}}},
		{"POST", "/ai/apply", map[string]any{"files": []any{map[string]any{"path": "catalogs/units.yaml", "content": "kind: catalog\nname: Units\nbogus: 1\n"}}}},
		{"POST", "/versions/" + bad["id"].(string) + "/rollback", nil},
	} {
		resp, b := doJSON(t, c.method, base+c.url, c.body)
		if resp.StatusCode < 400 {
			t.Errorf("%s %s qabul qilindi: %v", c.method, c.url, b)
		}
		for p, at := range state() {
			if !at.Equal(old) {
				t.Errorf("%s %s: %s yozildi", c.method, c.url, p)
				_ = os.Chtimes(p, old, old)
			}
		}
	}
}

// Birga almaşadigan fayllarning yarmi yozilganda uzilib qolgan özgariş keyingi işga tuşişda oxiriga yetadi. Undan keyin qölda
// tahrirlangan faylga tegilmaydi.
func TestFinishSchemaWrite(t *testing.T) {
	d := dirFiles{root: t.TempDir()}
	put := func(rel, data string) {
		t.Helper()
		if err := d.Write(rel, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	files := func() string {
		t.Helper()
		m, err := historyFiles(d.root)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, p := range slices.Sorted(maps.Keys(m)) {
			out = append(out, p+"="+string(m[p]))
		}
		return strings.Join(out, " ")
	}
	writes := map[string][]byte{"a.yaml": []byte("a2"), "b.yaml": []byte("b2"), "sub/c.yaml": []byte("c2")}
	cut := func(hand func()) {
		t.Helper()
		for _, rel := range []string{"a.yaml", "b.yaml", "sub/c.yaml"} {
			_ = d.Remove(rel)
		}
		put("a.yaml", "a1")
		put("b.yaml", "b1")
		put("old.yaml", "o1")
		// b.yaml örnida papka: yoziş a.yaml dan keyin töxtaydi, xuddi dastur uzilganidek.
		if err := errors.Join(d.Remove("b.yaml"), os.MkdirAll(d.full("b.yaml/x"), 0o755)); err != nil {
			t.Fatal(err)
		}
		if err := d.apply(writes, []string{"old.yaml"}); err == nil {
			t.Fatal("yoziş töxtamadi")
		}
		if err := os.RemoveAll(d.full("b.yaml")); err != nil {
			t.Fatal(err)
		}
		hand()
		if done, err := FinishSchemaWrite(d.root); err != nil || !done {
			t.Fatalf("tugallanmadi: %v %v", done, err)
		}
	}
	cut(func() {})
	if got := files(); got != "a.yaml=a2 b.yaml=b2 sub/c.yaml=c2" {
		t.Errorf("fayllar: %s", got)
	}
	if done, err := FinishSchemaWrite(d.root); err != nil || done {
		t.Errorf("reja qoldi: %v %v", done, err)
	}
	cut(func() {
		later := time.Now().Add(time.Minute)
		for _, rel := range []string{"b.yaml", "old.yaml"} {
			put(rel, "qölda")
			if err := os.Chtimes(d.full(rel), later, later); err != nil {
				t.Fatal(err)
			}
		}
	})
	if got := files(); got != "a.yaml=a2 b.yaml=qölda old.yaml=qölda sub/c.yaml=c2" {
		t.Errorf("qölda tahrirdan keyin: %s", got)
	}

	// Almaştirib bölmaydigan fayl (örnida papka) qaytarişni ham töxtatmaydi: mazmuni özgarmagan fayl qayta yozilmaydi.
	for _, rel := range []string{"a.yaml", "b.yaml", "old.yaml", "sub/c.yaml"} {
		_ = d.Remove(rel)
	}
	put("a.yaml", "a1")
	put("b.yaml", "b1")
	if err := os.MkdirAll(d.full(".a.yaml.tmp/x"), 0o755); err != nil { // a.yaml ni yozib bölmaydi
		t.Fatal(err)
	}
	if err := d.apply(map[string][]byte{"a.yaml": []byte("a1"), "b.yaml": []byte("b2")}, nil); err != nil {
		t.Errorf("özgarmagan fayl yozildi: %v", err)
	}
	if err := os.RemoveAll(d.full(".a.yaml.tmp")); err != nil {
		t.Fatal(err)
	}
	if got := files(); got != "a.yaml=a1 b.yaml=b2" {
		t.Errorf("fayllar: %s", got)
	}

	// Papkadan taşqariga yozilmaydi: sxema papkasi boşqa odamdan kelgan bölişi mumkin.
	plan := `{"writes":{"../out.txt":"eA==","..\\out.txt":"eA==","sub\\..\\..\\out.txt":"eA=="},"removes":["../keep.txt","..\\keep.txt"]}`
	up := dirFiles{root: t.TempDir()}
	in := dirFiles{root: up.full("schema")}
	if err := errors.Join(up.Write("keep.txt", []byte("k")), in.Write(pendingFile, []byte(plan))); err != nil {
		t.Fatal(err)
	}
	if done, err := FinishSchemaWrite(in.root); err != nil || !done {
		t.Errorf("taşqi yöl: %v %v", done, err)
	}
	if _, err := up.Read("out.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("papkadan taşqariga yozildi: %v", err)
	}
	if _, err := up.Read("keep.txt"); err != nil {
		t.Errorf("papkadan taşqaridagi fayl öçdi: %v", err)
	}
	put("sub/c.yaml", "c2")

	// Muvaffaqiyatli yozişdan reja qolmaydi; nomining faqat harfi özgargan fayl (Windows'da bitta fayl) öçib ketmaydi.
	if err := d.apply(map[string][]byte{"A.yaml": []byte("a3"), "b.yaml": []byte("b3")}, []string{"a.yaml", "old.yaml"}); err != nil {
		t.Fatal(err)
	}
	if got := files(); got != "A.yaml=a3 b.yaml=b3 sub/c.yaml=c2" {
		t.Errorf("harfi özgargan nom: %s", got)
	}
	if done, err := FinishSchemaWrite(d.root); err != nil || done {
		t.Errorf("muvaffaqiyatdan keyin reja qoldi: %v %v", done, err)
	}
}

// Tiklaş rejasi qolgan bölsa, keyingi saqlaş uni yöqotmaydi: böş saqlaş tegmaydi, boşqasi avval uni tugatadi.
func TestSchemaWrite_KeepsPendingPlan(t *testing.T) {
	d := dirFiles{root: t.TempDir()}
	plan := `{"writes":{"a.md":"ZXNraQ=="}}` // "eski"
	old := time.Now().Add(-time.Minute)
	if err := errors.Join(d.Write("a.md", []byte("yangi")), os.Chtimes(d.full("a.md"), old, old), d.Write(pendingFile, []byte(plan))); err != nil {
		t.Fatal(err)
	}
	save := func(writes map[string][]byte) {
		t.Helper()
		if _, err := swapSchemaFiles(d, writes, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	save(nil)
	if _, err := d.Read(pendingFile); err != nil {
		t.Errorf("böş saqlaş rejani öçirdi: %v", err)
	}
	save(map[string][]byte{"b.md": []byte("b")})
	if a, _ := d.Read("a.md"); string(a) != "eski" {
		t.Errorf("reja tugallanmadi: %q", a)
	}
	if _, err := d.Read(pendingFile); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("reja qoldi: %v", err)
	}
}
