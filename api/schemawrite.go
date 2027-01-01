package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Debetuz/irmoqdev/internal/schemacheck"
	"github.com/Debetuz/irmoqdev/metadata"
)

// writeSchemaFiles - fayllarni birga yozadi va öçiradi. Yangi sxema avval xotirada tekşiriladi: töğri kelmasa diskka heç narsa
// tuşmaydi. Yozib bölmasa yoki yozilgandan keyin sxema yuklanmasa hammasi avvalgi holiga qaytadi.
func writeSchemaFiles(sf schemaFiles, writes map[string][]byte, removes []string) error {
	_, err := writeSchemaFilesUndo(sf, "sxema tekşiruvdan ötmadi", writes, removes)
	return err
}

// writeSchemaFile - bitta fayl; bad - sxemaga töğri kelmasa xato şu matn bilan boşlanadi.
func writeSchemaFile(sf schemaFiles, rel string, data []byte, bad string) error {
	_, err := writeSchemaFilesUndo(sf, bad, map[string][]byte{rel: data}, nil)
	return err
}

// writeSchemaFilesUndo - writeSchemaFiles; qaytgan undo muvaffaqiyatdan keyin ham bekor qiliş uçun (masalan qayta yuklaş rad etilsa).
func writeSchemaFilesUndo(sf schemaFiles, bad string, writes map[string][]byte, removes []string) (func(), error) {
	old := map[string][]byte{}
	var added []string
	for _, rel := range append(slices.Sorted(maps.Keys(writes)), removes...) {
		switch data, err := sf.Read(rel); {
		case err == nil:
			old[rel] = data
		case errors.Is(err, fs.ErrNotExist):
			added = append(added, rel)
		default:
			return nil, fmt.Errorf("fayl öqilmadi: %w", err)
		}
	}
	fsys, err := draftFS(sf, writes, removes)
	if err == nil {
		_, err = metadata.LoadFS(fsys, ".")
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", bad, err)
	}
	undo := func() { _ = applySchemaFiles(sf, old, added) }
	if err := applySchemaFiles(sf, writes, removes); err != nil {
		undo()
		return nil, fmt.Errorf("fayl yozilmadi: %w", err)
	}
	if _, err := sf.Load(); err != nil {
		undo()
		return nil, fmt.Errorf("%s: %w", bad, err)
	}
	return undo, nil
}

// draftFS - özgariş yozilgandan keyingi sxema (paketlari bilan), hali yozilmagan holda.
func draftFS(sf schemaFiles, writes map[string][]byte, removes []string) (fs.FS, error) {
	switch x := sf.(type) {
	case dirFiles:
		return schemacheck.DraftFS(writes, removes, x.root)
	case layerFiles:
		m, err := x.files()
		if err != nil {
			return nil, err
		}
		for _, rel := range removes {
			delete(m, rel)
		}
		for rel, data := range writes {
			f := m[rel]
			f.Path, f.Content = rel, data
			m[rel] = f
		}
		return metadata.NewOverlayFS(x.base, layerMapFS(m)), nil
	}
	return sf.FS()
}

func applySchemaFiles(sf schemaFiles, writes map[string][]byte, removes []string) error {
	if d, ok := sf.(dirFiles); ok {
		return d.apply(writes, removes)
	}
	return swapFiles(sf, writes, removes, func(string) bool { return false })
}

// swapFiles - avval yozadi, keyin öçiradi: orada uzilsa obyekt yöqolmaydi. Nomining faqat harfi özgargan fayl (Windows'da u bitta
// fayl) esa yozişdan oldin öçiriladi.
func swapFiles(sf schemaFiles, writes map[string][]byte, removes []string, done func(rel string) bool) error {
	names := slices.Sorted(maps.Keys(writes))
	remove := func(first bool) error {
		for _, rel := range removes {
			same := slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, rel) })
			if same != first || done(rel) {
				continue
			}
			if err := sf.Remove(rel); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		return nil
	}
	if err := remove(true); err != nil {
		return err
	}
	for _, rel := range names {
		if done(rel) {
			continue
		}
		if err := sf.Write(rel, writes[rel]); err != nil {
			return err
		}
	}
	return remove(false)
}

// pendingFile - birga almaşadigan fayllarning rejasi. Yozişdan oldin diskka tuşadi, oxirida öçiriladi: orada tok öçsa sxema yarim
// eski, yarim yangi qolib, dastur oçilmasdi. Qolib ketgan rejani keyingi işga tuşiş oxiriga yetkazadi (FinishSchemaWrite).
const pendingFile = historyDir + "/pending.json"

type pendingWrite struct {
	Writes  map[string][]byte `json:"writes,omitempty"`
	Removes []string          `json:"removes,omitempty"`
}

func (d dirFiles) apply(writes map[string][]byte, removes []string) error {
	if len(writes)+len(removes) > 1 {
		plan, err := json.Marshal(pendingWrite{writes, removes})
		if err == nil {
			err = d.Write(pendingFile, plan)
		}
		if err != nil {
			return err
		}
	}
	// Mazmuni özgarmaydigan faylga tegilmaydi: yozib bölmaydigan fayl qaytarişni ham yarmida töxtatardi.
	if err := swapFiles(d, writes, removes, func(rel string) bool {
		now, err := d.Read(rel)
		data, write := writes[rel]
		return err == nil && write && bytes.Equal(now, data)
	}); err != nil {
		return err
	}
	if err := d.Remove(pendingFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// FinishSchemaWrite - uzilib qolgan yozişni oxiriga yetkazadi (sxema öqilişidan oldin çaqiriladi); true - reja bor edi. Reja
// yozilgandan keyin özgargan faylga tegilmaydi: u almaşib bölgan yoki keyin qölda tahrirlangan.
func FinishSchemaWrite(dir string) (bool, error) {
	d := dirFiles{root: dir}
	st, err := os.Stat(d.full(pendingFile))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	var plan pendingWrite
	if err == nil {
		var data []byte
		if data, err = d.Read(pendingFile); err == nil {
			err = json.Unmarshal(data, &plan)
		}
	}
	if err == nil {
		err = swapFiles(d, plan.Writes, plan.Removes, func(rel string) bool {
			f, err := os.Stat(d.full(rel))
			return !filepath.IsLocal(rel) || err == nil && f.ModTime().After(st.ModTime())
		})
	}
	if err == nil {
		err = d.Remove(pendingFile)
	}
	if err != nil {
		return true, fmt.Errorf("uzilib qolgan sxema yozişi tugallanmadi (%s): %w", d.full(pendingFile), err)
	}
	return true, nil
}
