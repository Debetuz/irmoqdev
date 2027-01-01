package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Bazadagi konfiguratsiya qatlamining versiyalari, eksporti va importi (B64e, 2026-12-01).
//
// Qatlam surati - zip: qatlam fayllari o'z yo'llarida va `.irmoq-layer.json` manifesti (yo'l -> base_hash, ya'ni
// nusxa asosning qaysi variantidan olingani; ziddiyatni aniqlash shunga tayanadi). Bir xil format: versiyalar
// tarixi (`irmoq_config_layer_versions`), eksport (yuklab olish) va import. Papka ko'rinishi (hamkor git'da
// saqlashi uchun) - `Savdo.exe -layer-export <papka>` / `-layer-import <papka>` (standalone), xuddi shu manifest
// bilan.
//
// Papka rejimidagi versiyalar tarixi (B54) endpoint'lari qatlam rejimida shu yerga yo'naltiriladi.

// LayerManifest — qatlam suratidagi manifest fayli nomi.
const LayerManifest = ".irmoq-layer.json"

// layerArchiveMax — import qilinadigan zip hajmi chegarasi.
const layerArchiveMax = 32 << 20

// LayerZip — qatlam fayllaridan zip (fayllar + manifest). Tartib barqaror (bir xil qatlam - bir xil bayt).
func LayerZip(files []storage.ConfigLayerFile) ([]byte, error) {
	sorted := append([]storage.ConfigLayerFile(nil), files...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })
	manifest := map[string]string{}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range sorted {
		w, err := zw.Create(f.Path)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(f.Content); err != nil {
			return nil, err
		}
		manifest[f.Path] = f.BaseHash
	}
	mdata, _ := json.MarshalIndent(manifest, "", "  ")
	w, err := zw.Create(LayerManifest)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(mdata); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// readLayerZip — zip'dan fayllar va manifest (manifest bo'lmasa - bo'sh).
func readLayerZip(data []byte) (map[string][]byte, map[string]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, fmt.Errorf("zip o'qilmadi: %w", err)
	}
	files := map[string][]byte{}
	manifest := map[string]string{}
	var total int64
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, nil, err
		}
		b, err := io.ReadAll(io.LimitReader(rc, layerArchiveMax+1))
		rc.Close()
		if err != nil {
			return nil, nil, err
		}
		total += int64(len(b))
		if total > layerArchiveMax {
			return nil, nil, fmt.Errorf("arxiv juda katta (%d MB dan ortiq)", layerArchiveMax>>20)
		}
		name := strings.ReplaceAll(zf.Name, "\\", "/")
		if name == LayerManifest {
			if err := json.Unmarshal(b, &manifest); err != nil {
				return nil, nil, fmt.Errorf("%s buzilgan: %w", LayerManifest, err)
			}
			continue
		}
		files[name] = b
	}
	return files, manifest, nil
}

// LayerFilesFromSet — fayllar to'plamidan (arxiv yoki papka) qatlam fayllari: yo'llar tekshiriladi, asos bilan
// bir xil fayllar tashlab yuboriladi, base_hash manifestdan (yo'q bo'lsa - joriy asos fayli xeshi; asosda yo'q
// fayl - qatlamning o'z fayli). Qulflangan nashrda asos fayli qatlamga tushmaydi.
func LayerFilesFromSet(base fs.FS, locked bool, files map[string][]byte, manifest map[string]string) ([]storage.ConfigLayerFile, error) {
	names := make([]string, 0, len(files))
	for p := range files {
		names = append(names, p)
	}
	sort.Strings(names)
	var out []storage.ConfigLayerFile
	for _, p := range names {
		// Hamkor papkasidagi boshqa fayllar (README.md va h.k.) qatlamga tushmaydi: faqat manifestdagilar va sxema fayllari.
		if _, listed := manifest[p]; !listed {
			switch strings.ToLower(path.Ext(p)) {
			case ".yaml", ".yml", ".tengo", ".json", ".xlsx", ".png", ".jpg", ".jpeg": // bosma şakl blanki va rasmi ham sxema fayli
			default:
				continue
			}
		}
		clean := path.Clean(p)
		if clean != p || path.IsAbs(p) || clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(p, ":") || !versionedFile(p) {
			return nil, fmt.Errorf("noto'g'ri fayl yo'li: %q", p)
		}
		data := files[p]
		baseData, baseErr := fs.ReadFile(base, p)
		if baseErr == nil {
			if locked {
				return nil, fmt.Errorf("%w: %s", errLockedBaseFile, p)
			}
			if bytes.Equal(baseData, data) {
				continue
			}
		}
		f := storage.ConfigLayerFile{Path: p, Content: data}
		if h, ok := manifest[p]; ok {
			f.BaseHash = h
		} else if baseErr == nil {
			f.BaseHash = contentHash(baseData)
		}
		out = append(out, f)
	}
	return out, nil
}

// replaceLayer — butun qatlamni almashtirish: avval yangi qatlam bilan sxema tekshiriladi (yuklanmasa hech narsa
// o'zgarmaydi), joriy holat surati olinadi, so'ng qatlam bitta tranzaksiyada almashtiriladi.
func replaceLayer(ctx context.Context, l layerFiles, files []storage.ConfigLayerFile, user, note string) (*configVersion, error) {
	if _, err := metadata.LoadFS(metadata.NewOverlayFS(l.base, LayerFS(files)), "."); err != nil {
		return nil, fmt.Errorf("yangi qatlam bilan sxema yuklanmadi, hech narsa o'zgarmadi:\n%w", err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	before, err := snapshotLayer(ctx, l, user, note)
	if err != nil {
		return nil, fmt.Errorf("joriy holat surati olinmadi, hech narsa o'zgarmadi: %w", err)
	}
	if err := l.store.ReplaceConfigLayerFiles(ctx, files); err != nil {
		return nil, err
	}
	return before, nil
}

// snapshotLayer — joriy qatlam surati; oxirgi versiya bilan bir xil bo'lsa yangisi yozilmaydi.
func snapshotLayer(ctx context.Context, l layerFiles, user, note string) (*configVersion, error) {
	files, err := l.store.ConfigLayerFiles(ctx)
	if err != nil {
		return nil, err
	}
	data, err := LayerZip(files)
	if err != nil {
		return nil, err
	}
	list, err := l.store.ConfigLayerVersions(ctx)
	if err != nil {
		return nil, err
	}
	if len(list) > 0 {
		if _, prev, err := l.store.ConfigLayerVersion(ctx, list[0].ID); err == nil && bytes.Equal(prev, data) {
			v := configVersion(list[0])
			return &v, nil
		}
	}
	now := time.Now()
	v := storage.ConfigLayerVersion{ID: strings.ReplaceAll(now.Format("20060102-150405.000"), ".", "-"), CreatedAt: now.UTC(), User: user, Note: note, Files: len(files), Size: int64(len(data))}
	if len(list) > 0 && list[0].ID >= v.ID { // bir millisekundda ikki surat
		v.ID = list[0].ID + "x"
	}
	if err := l.store.AddConfigLayerVersion(ctx, v, data); err != nil {
		return nil, err
	}
	cv := configVersion(v)
	return &cv, nil
}

// layerVersionFiles — versiya surati: fayllar va manifest.
func layerVersionFiles(ctx context.Context, l layerFiles, id string) (map[string][]byte, map[string]string, error) {
	_, data, err := l.store.ConfigLayerVersion(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	return readLayerZip(data)
}

func currentLayerFiles(ctx context.Context, l layerFiles) (map[string][]byte, error) {
	files, err := l.store.ConfigLayerFiles(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]byte, len(files))
	for _, f := range files {
		out[f.Path] = f.Content
	}
	return out, nil
}

// --- versiyalar tarixi endpoint'larining qatlam rejimi (configurator_versions.go chaqiradi) ---

func (s *Server) layerVersionsList(w http.ResponseWriter, r *http.Request, l layerFiles) {
	list, err := l.store.ConfigLayerVersions(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]configVersion, len(list))
	for i, v := range list {
		out[i] = configVersion(v)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) layerVersionsCreate(w http.ResponseWriter, r *http.Request, l layerFiles, note string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	v, err := snapshotLayer(r.Context(), l, principalName(r), note)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) layerVersionsDiff(w http.ResponseWriter, r *http.Request, l layerFiles) {
	from, _, err := layerVersionFiles(r.Context(), l, r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	var to map[string][]byte
	if t := r.URL.Query().Get("to"); t != "" && t != "current" {
		to, _, err = layerVersionFiles(r.Context(), l, t)
	} else {
		to, err = currentLayerFiles(r.Context(), l)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, diffFileSets(from, to))
}

func (s *Server) layerVersionsRollback(w http.ResponseWriter, r *http.Request, l layerFiles) {
	id := r.PathValue("id")
	files, manifest, err := layerVersionFiles(r.Context(), l, id)
	if err != nil {
		writeError(w, err)
		return
	}
	target, err := LayerFilesFromSet(l.base, l.locked, files, manifest)
	if err != nil {
		writeError(w, err)
		return
	}
	before, err := replaceLayer(r.Context(), l, target, principalName(r), "qaytarishdan oldin ("+id+")")
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"restored": id, "before": before.ID,
		"note": "o'zgarishlar tiklandi; kuchga kirishi uchun ▶ (qayta yuklash) bosing"})
}

// GET /api/v1/configurator/layer/export — qatlam zip arxivi (yuklab olish).
func (s *Server) handleLayerExport(w http.ResponseWriter, r *http.Request) {
	l, err := s.layerMode()
	if err != nil {
		writeError(w, err)
		return
	}
	files, err := l.store.ConfigLayerFiles(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	data, err := LayerZip(files)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="layer-`+time.Now().Format("20060102-1504")+`.zip"`)
	_, _ = w.Write(data)
}

// POST /api/v1/configurator/layer/import (tana - zip) — qatlamni arxivdagisi bilan TO'LIQ almashtiradi. Sxema
// tekshiriladi (yuklanmasa hech narsa o'zgarmaydi), avvalgi holat versiyalar tarixiga yoziladi.
func (s *Server) handleLayerImport(w http.ResponseWriter, r *http.Request) {
	l, err := s.layerMode()
	if err != nil {
		writeError(w, err)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, layerArchiveMax))
	if tooLarge(w, err, layerArchiveMax) {
		return
	}
	if err != nil {
		writeError(w, fmt.Errorf("arxiv o'qilmadi: %w", err))
		return
	}
	files, manifest, err := readLayerZip(data)
	if err != nil {
		writeError(w, err)
		return
	}
	target, err := LayerFilesFromSet(l.base, l.locked, files, manifest)
	if err != nil {
		writeError(w, err)
		return
	}
	before, err := replaceLayer(r.Context(), l, target, principalName(r), "importdan oldin")
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": len(target), "before": before.ID,
		"note": "o'zgarishlar yuklandi; kuchga kirishi uchun ▶ (qayta yuklash) bosing"})
}

// ImportLayer — qatlamni fayllar to'plami (papka yoki arxiv) bilan to'liq almashtiradi (standalone
// `-layer-import`): sxema asos bilan tekshiriladi, avvalgi holat versiyalar tarixiga yoziladi. Natija - fayllar soni.
func ImportLayer(ctx context.Context, store storage.ConfigLayerStore, base fs.FS, locked bool, files map[string][]byte, manifest map[string]string, note string) (int, error) {
	l := layerFiles{base: base, store: store, locked: locked, mu: &sync.Mutex{}}
	target, err := LayerFilesFromSet(base, locked, files, manifest)
	if err != nil {
		return 0, err
	}
	if _, err := replaceLayer(ctx, l, target, "", note); err != nil {
		return 0, err
	}
	return len(target), nil
}
