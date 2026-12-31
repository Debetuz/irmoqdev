package metadata

import (
	"errors"
	"io/fs"
	"os"
	"sort"
)

// Sxema qatlamlari (B40, 2026-12-01): asos konfiguratsiya va uning ustidagi qo'shimcha papkalar
// (masalan configs/savdo + configs/savdo-boshqaruv) bitta sxema sifatida yuklanadi. Bir xil nisbiy
// yo'ldagi fayl yuqori qatlamdan olinadi (almashtiradi), qolganlari qo'shiladi. Asos fayllari
// o'zgarmaydi - "Standart" nashri alohida qoladi.

// OverlayFS — qatlamlar: layers[0] asos, oxirgisi eng yuqori.
type OverlayFS struct{ layers []fs.FS }

// NewOverlayFS — qatlamlardan bitta fs.FS.
func NewOverlayFS(layers ...fs.FS) *OverlayFS { return &OverlayFS{layers: layers} }

// Open — eng yuqori qatlamdagi faylni ochadi (katalog uchun ham).
func (o *OverlayFS) Open(name string) (fs.File, error) {
	var firstErr error
	for i := len(o.layers) - 1; i >= 0; i-- {
		f, err := o.layers[i].Open(name)
		if err == nil {
			return f, nil
		}
		if firstErr == nil || !errors.Is(err, fs.ErrNotExist) {
			firstErr = err
		}
	}
	return nil, firstErr
}

// ReadDir — barcha qatlamlardagi yozuvlar birlashmasi (takror nomda yuqori qatlam).
func (o *OverlayFS) ReadDir(name string) ([]fs.DirEntry, error) {
	seen := map[string]fs.DirEntry{}
	found := false
	var lastErr error
	for _, l := range o.layers {
		ents, err := fs.ReadDir(l, name)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				lastErr = err
			}
			continue
		}
		found = true
		for _, e := range ents {
			seen[e.Name()] = e
		}
	}
	if !found {
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	out := make([]fs.DirEntry, 0, len(seen))
	for _, e := range seen {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })
	return out, nil
}

func layersFS(dirs []string) fs.FS {
	if len(dirs) == 1 {
		return os.DirFS(dirs[0])
	}
	layers := make([]fs.FS, len(dirs))
	for i, d := range dirs {
		layers[i] = os.DirFS(d)
	}
	return NewOverlayFS(layers...)
}

// DirsFS - LoadDirs öqiydigan fayllar körinişi (`packages:` papkalari bilan).
func DirsFS(dirs ...string) (fs.FS, error) {
	all, _, err := ExpandLayers(dirs)
	if err != nil {
		return nil, err
	}
	return layersFS(all), nil
}

// LoadDirs — bir nechta papkani qatlam sifatida yuklaydi (birinchisi asos). Bitta papka - LoadDir bilan bir xil.
func LoadDirs(dirs ...string) (*SchemaRegistry, error) {
	// Paketlar (2026-12-12, packages.go): app.yaml `packages:` - paket papkalari eng pastki qatlamlar.
	all, pkgs, err := ExpandLayers(dirs)
	if err != nil {
		return nil, err
	}
	fsys := layersFS(all)
	reg, err := LoadFS(fsys, ".")
	if reg != nil {
		reg.Packages = pkgs
	}
	return reg, err
}
