package standalone

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Debetuz/irmoqdev/api"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Qatlamni papkaga chiqarish va papkadan qaytarish (B64e): hamkor mijoz o'zgarishlarini git'da saqlashi,
// boshqa bazaga ko'chirishi uchun. Papkada qatlam fayllari o'z yo'llarida va `.irmoq-layer.json` manifesti
// (yo'l -> base_hash). Dastur to'xtatilgan bo'lishi kerak (zaxira va tiklash kabi).

// layerExport — `-layer-export <papka>`. Papkadagi avvalgi eksport fayllari (eski manifestda sanalganlar)
// o'chiriladi, boshqa fayllarga (masalan .git) tegilmaydi.
func layerExport(ctx context.Context, dbPath, dir string) (int, error) {
	if _, err := os.Stat(dbPath); err != nil {
		return 0, fmt.Errorf("ma'lumotlar fayli topilmadi: %s", dbPath)
	}
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		return 0, err
	}
	defer func() { _ = eng.Close() }()
	files, err := readLayer(ctx, eng)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	if old, err := os.ReadFile(filepath.Join(dir, api.LayerManifest)); err == nil {
		var prev map[string]string
		if json.Unmarshal(old, &prev) == nil {
			for p := range prev {
				if p != "" && !strings.Contains(p, "..") {
					_ = os.Remove(filepath.Join(dir, filepath.FromSlash(p)))
				}
			}
		}
	}
	manifest := map[string]string{}
	for _, f := range files {
		dst := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return 0, err
		}
		if err := os.WriteFile(dst, f.Content, 0o644); err != nil {
			return 0, err
		}
		manifest[f.Path] = f.BaseHash
	}
	data, _ := json.MarshalIndent(manifest, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, api.LayerManifest), data, 0o644); err != nil {
		return 0, err
	}
	return len(files), nil
}

// layerImport — `-layer-import <papka>`: qatlam papkadagisi bilan TO'LIQ almashtiriladi (sxema tekshiriladi,
// avvalgi holat versiyalar tarixida qoladi). Baza tuzilishi keyingi ishga tushishda moslashtiriladi.
func layerImport(ctx context.Context, schema fs.FS, dbPath, dir string, locked bool) (int, error) {
	if _, err := os.Stat(dbPath); err != nil {
		return 0, fmt.Errorf("ma'lumotlar fayli topilmadi: %s (avval dasturni bir marta ishga tushiring)", dbPath)
	}
	files := map[string][]byte{}
	manifest := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") && rel != api.LayerManifest {
			if d.IsDir() {
				return filepath.SkipDir // .git va boshqa yashirin papkalar
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if rel == api.LayerManifest {
			if err := json.Unmarshal(data, &manifest); err != nil {
				return fmt.Errorf("%s buzilgan: %w", api.LayerManifest, err)
			}
			return nil
		}
		files[rel] = data
		return nil
	})
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return 0, fmt.Errorf("papka topilmadi: %s", dir)
		}
		return 0, err
	}
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		return 0, err
	}
	defer func() { _ = eng.Close() }()
	if _, err := eng.DB().ExecContext(ctx, "SELECT 1 FROM "+metaTable+" LIMIT 1"); err != nil {
		return 0, fmt.Errorf("%s - IRMOQ ilovasi ma'lumotlar fayli emas: %w", dbPath, err)
	}
	return api.ImportLayer(ctx, eng, schema, locked, files, manifest, "importdan oldin ("+filepath.Base(dir)+")")
}
