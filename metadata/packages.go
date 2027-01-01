package metadata

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Konfiguratsiya paketlari (2026-12-12; docs/packages.md). Paket - qayta işlatiladigan konfiguratsiya qismi
// (masalan `packages/fiscal` - fiskal provayder adapterlari, `packages/kassa` - tayyor kassa). Dastur
// `app.yaml` da e'lon qiladi:
//
//	kind: app
//	packages: [kassa]
//
// Yuklaşda paket papkalari dasturning ostiga qatlam bo'lib qöşiladi (B40 OverlayFS): paket fayllari, ularning
// ustida dasturniki (bir xil yöldagi faylni dastur almaştira oladi). Paket nusxa bo'lib köçmaydi - yangilansa,
// uni işlatadigan har dastur yangisini oladi. `irmoq pack` paket fayllarini dastur ichiga yiğadi.
//
// Paket papkasida `package.yaml`:
//
//	kind: package
//	name: kassa
//	version: 1.0.0
//	min_platform: "0.39"
//	requires: [fiscal]
//	contract:                       # asosiy dasturdan kutiladigan narsalar (irmoq check tekşiradi)
//	  catalogs: {Items: [ikpu, package_code], Warehouses: []}
//	  modules: [kassa_stock]
//
// Paket qayerdan topiladi (birinçi topilgani): IRMOQ_PACKAGES (papkalar röyxati), dastur papkasidan yuqoriga
// qarab har `<papka>/packages/<nom>`, irmoq.exe yonidagi `packages/<nom>`.

// PackageInfo - ulangan paket.
type PackageInfo struct {
	Name        string
	Version     string
	Dir         string
	Description string
	MinPlatform string
	Requires    []string
	Contract    *PackageContract
	Synonyms    LocalizedString // ekranda va `irmoq check` da körinadigan nom
}

// PackageContract - paket asosiy dasturdan kutadigan obyektlar.
type PackageContract struct {
	Catalogs             map[string][]string `yaml:"catalogs"`
	InformationRegisters map[string][]string `yaml:"information_registers"`
	Modules              []string            `yaml:"modules"`
}

type rawPackage struct {
	Kind        string            `yaml:"kind"`
	Name        string            `yaml:"name"`
	Version     string            `yaml:"version"`
	MinPlatform string            `yaml:"min_platform"`
	Requires    []string          `yaml:"requires"`
	Description string            `yaml:"description"`
	Synonyms    map[string]string `yaml:"synonyms"`
	Contract    *PackageContract  `yaml:"contract"`
}

var packageNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// PackageManifest - paket papkasidagi manifest fayli.
const PackageManifest = "package.yaml"

// ExpandLayers - dastur qatlamlari (asos + B40 qatlamlari) app.yaml `packages:` bilan kengaytiriladi: paket
// papkalari boğliqlik tartibida eng pastga qöyiladi. Paketlar bo'lmasa dirs özgarişsiz qaytadi.
func ExpandLayers(dirs []string) ([]string, []PackageInfo, error) {
	return ExpandLayersDraft(dirs, nil)
}

// ExpandLayersDraft - ExpandLayers, lekin paketlar röyxati va şartnoma dirs ustiga qöyilgan saqlanmagan fayllar (drafts, nil -
// yöq) bilan birga tekşiriladi. Qaytgan qatlamlarda drafts yöq.
func ExpandLayersDraft(dirs []string, drafts fs.FS) ([]string, []PackageInfo, error) {
	if len(dirs) == 0 {
		return dirs, nil, nil
	}
	names, err := appPackages(dirsFS(dirs, drafts))
	if err != nil || len(names) == 0 {
		return dirs, nil, err
	}
	var errs SchemaErrors
	var order []PackageInfo
	state := map[string]int{} // 1 - işlanmoqda, 2 - tayyor
	var visit func(name, from string)
	visit = func(name, from string) {
		switch state[name] {
		case 2:
			return
		case 1:
			errs = append(errs, SchemaError{File: from, Msg: fmt.Sprintf("paketlar halqa hosil qiladi: %s", name)})
			return
		}
		state[name] = 1
		p, err := findPackage(name, dirs[0])
		if err != nil {
			errs = append(errs, SchemaError{File: from, Msg: err.Error()})
			state[name] = 2
			return
		}
		for _, r := range p.Requires {
			visit(r, filepath.Join(p.Dir, PackageManifest))
		}
		state[name] = 2
		order = append(order, *p)
	}
	for _, n := range names {
		visit(n, "app.yaml")
	}
	if len(errs) > 0 {
		return dirs, order, errs
	}
	all := make([]string, 0, len(order)+len(dirs))
	for _, p := range order {
		all = append(all, p.Dir)
	}
	all = append(all, dirs...)
	if cerrs := checkContracts(dirsFS(all, drafts), order); len(cerrs) > 0 {
		return all, order, cerrs
	}
	return all, order, nil
}

func dirsFS(dirs []string, drafts fs.FS) fs.FS {
	layers := make([]fs.FS, len(dirs), len(dirs)+1)
	for i, d := range dirs {
		layers[i] = os.DirFS(d)
	}
	if drafts != nil {
		layers = append(layers, drafts)
	}
	return NewOverlayFS(layers...)
}

// appPackages - dastur qatlamlaridagi `kind: app` faylining `packages:` röyxati (ildizdagi .yaml fayllar).
func appPackages(fsys fs.FS) ([]string, error) {
	ents, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, nil // papka yo'q - xatoni asosiy yuklaş beradi
	}
	for _, e := range ents {
		if e.IsDir() || !(strings.HasSuffix(e.Name(), ".yaml") || strings.HasSuffix(e.Name(), ".yml")) {
			continue
		}
		data, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			continue
		}
		// Yangiroq IRMOQ kerak bölsa - paket qidirişdan oldin aytiladi (paketlar ham yangi versiyada bölişi mumkin).
		if e := newerPlatformError(e.Name(), data); e != nil {
			return nil, SchemaErrors{*e}
		}
		var head struct {
			Kind     string   `yaml:"kind"`
			Packages []string `yaml:"packages"`
		}
		if yaml.Unmarshal(data, &head) != nil || head.Kind != "app" {
			continue
		}
		for _, n := range head.Packages {
			if !packageNameRe.MatchString(n) {
				return nil, SchemaErrors{{File: e.Name(), Msg: fmt.Sprintf("packages: %q - kiçik lotin harflari, raqam va _ (masalan kassa)", n)}}
			}
		}
		return head.Packages, nil
	}
	return nil, nil
}

// packageSearchDirs - paket qidiriladigan papkalar tartibi.
func packageSearchDirs(appDir string) []string {
	var out []string
	for _, d := range filepath.SplitList(os.Getenv("IRMOQ_PACKAGES")) {
		if d != "" {
			out = append(out, d)
		}
	}
	if abs, err := filepath.Abs(appDir); err == nil {
		for d := abs; ; {
			out = append(out, filepath.Join(d, "packages"))
			parent := filepath.Dir(d)
			if parent == d {
				break
			}
			d = parent
		}
	}
	if exe, err := os.Executable(); err == nil {
		out = append(out, filepath.Join(filepath.Dir(exe), "packages"))
	}
	return out
}

func findPackage(name, appDir string) (*PackageInfo, error) {
	searched := packageSearchDirs(appDir)
	for _, base := range searched {
		dir := filepath.Join(base, name)
		data, err := os.ReadFile(filepath.Join(dir, PackageManifest))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("paket %s: %w", name, err)
		}
		return parsePackageManifest(name, dir, data)
	}
	return nil, fmt.Errorf("paket %q topilmadi (qidirildi: <papka>/packages/%s yuqoriga qarab, irmoq.exe yonidagi packages/, IRMOQ_PACKAGES)", name, name)
}

func parsePackageManifest(name, dir string, data []byte) (*PackageInfo, error) {
	// Avval min_platform (yumşoq öqiş): yangiroq paket manifestida bu platforma bilmagan kalit bölişi mumkin.
	if e := newerPlatformError(filepath.Join(dir, PackageManifest), data); e != nil {
		return nil, *e
	}
	var rp rawPackage
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	file := filepath.Join(dir, PackageManifest)
	if err := dec.Decode(&rp); err != nil {
		return nil, fmt.Errorf("%s: %s", file, yamlMsg(err))
	}
	var errs SchemaErrors
	syn := parseSynonyms(errorList{file: file, errs: &errs}, "synonyms", "paket "+name, rp.Synonyms)
	if len(errs) > 0 {
		return nil, errs
	}
	if rp.Kind != "package" {
		return nil, fmt.Errorf("%s: kind: package bo'lişi kerak", file)
	}
	if rp.Name != name {
		return nil, fmt.Errorf("%s: name %q, papka nomi %q bilan bir xil bo'lişi kerak", file, rp.Name, name)
	}
	for _, r := range rp.Requires {
		if !packageNameRe.MatchString(r) {
			return nil, fmt.Errorf("%s: requires %q noto'g'ri nom", file, r)
		}
	}
	return &PackageInfo{Name: rp.Name, Version: rp.Version, Dir: dir, Description: rp.Description,
		MinPlatform: rp.MinPlatform, Requires: rp.Requires, Contract: rp.Contract, Synonyms: syn}, nil
}

// checkContracts - paket şartnomasi: kutilgan ma'lumotnoma va maydonlar, ma'lumot registrlari, modullar
// birlaşgan sxemada borligi. Yuklaşdan oldin - "Catalog.Items topilmadi" degan umumiy xato o'rniga aniq xabar.
func checkContracts(fsys fs.FS, pkgs []PackageInfo) SchemaErrors {
	need := false
	for _, p := range pkgs {
		if p.Contract != nil {
			need = true
		}
	}
	if !need {
		return nil
	}
	type obj struct{ fields map[string]bool }
	catalogs := map[string]obj{}
	infos := map[string]obj{}
	_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !(strings.HasSuffix(p, ".yaml") || strings.HasSuffix(p, ".yml")) {
			return nil
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return nil
		}
		var raw struct {
			Kind       string `yaml:"kind"`
			Name       string `yaml:"name"`
			Attributes []struct {
				Name string `yaml:"name"`
			} `yaml:"attributes"`
			Dimensions []struct {
				Name string `yaml:"name"`
			} `yaml:"dimensions"`
			Fields []struct {
				Name string `yaml:"name"`
			} `yaml:"fields"`
		}
		if yaml.Unmarshal(data, &raw) != nil {
			return nil
		}
		o := obj{fields: map[string]bool{}}
		for _, f := range raw.Attributes {
			o.fields[f.Name] = true
		}
		for _, f := range raw.Dimensions {
			o.fields[f.Name] = true
		}
		for _, f := range raw.Fields {
			o.fields[f.Name] = true
		}
		switch raw.Kind {
		case "catalog":
			catalogs[raw.Name] = o
		case "information_register":
			infos[raw.Name] = o
		}
		return nil
	})
	var errs SchemaErrors
	for _, p := range pkgs {
		c := p.Contract
		if c == nil {
			continue
		}
		file := filepath.Join(p.Dir, PackageManifest)
		check := func(kind string, have map[string]obj, want map[string][]string) {
			for _, name := range sortedKeys(want) {
				o, ok := have[name]
				if !ok {
					errs = append(errs, SchemaError{File: file, Msg: fmt.Sprintf("%s paketi dasturda %s.%s ni kutadi (şartnoma) - uni yarating", p.Name, kind, name)})
					continue
				}
				for _, f := range want[name] {
					if !o.fields[f] {
						errs = append(errs, SchemaError{File: file, Msg: fmt.Sprintf("%s paketi %s.%s da %q maydonini kutadi (şartnoma)", p.Name, kind, name, f)})
					}
				}
			}
		}
		check("Catalog", catalogs, c.Catalogs)
		check("InformationRegister", infos, c.InformationRegisters)
		for _, m := range c.Modules {
			if _, err := fs.Stat(fsys, path.Join("modules", m+".tengo")); err != nil {
				errs = append(errs, SchemaError{File: file, Msg: fmt.Sprintf("%s paketi modules/%s.tengo modulini kutadi (şartnoma) - dasturda yozing", p.Name, m)})
			}
		}
	}
	sort.SliceStable(errs, func(i, j int) bool { return errs[i].Msg < errs[j].Msg })
	return errs
}
