package standalone

import (
	"context"
	"fmt"
	"io/fs"

	"github.com/Debetuz/irmoqdev/api"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Konfiguratsiya qatlami bazada (B64): asos konfiguratsiya dastur ichida, mijoz/hamkor o'zgarishlari
// baza faylining `irmoq_config_layer` jadvalida. Ishga tushishda sxema = asos + qatlam.

// readLayer — bazadagi qatlam fayllari. Jadval yo'q bo'lsa nil (jadval YARATILMAYDI: fayl IRMOQ
// bazasi ekani hali tekshirilmagan bo'lishi mumkin).
func readLayer(ctx context.Context, eng *sqlite.Engine) ([]storage.ConfigLayerFile, error) {
	var n int
	if err := eng.DB().QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?", storage.ConfigLayerTable).Scan(&n); err != nil {
		return nil, fmt.Errorf("konfiguratsiya qatlami tekshirilmadi: %w", err)
	}
	if n == 0 {
		return nil, nil
	}
	return eng.ConfigLayerFiles(ctx)
}

// loadLayered — asos + qatlam bilan sxema. Qatlam bo'sh bo'lsa base qaytadi.
func loadLayered(schema fs.FS, base *metadata.SchemaRegistry, files []storage.ConfigLayerFile) (*metadata.SchemaRegistry, error) {
	if len(files) == 0 {
		return base, nil
	}
	return metadata.LoadFS(metadata.NewOverlayFS(schema, api.LayerFS(files)), ".")
}

// effectiveSchema — Run va transfer uchun: bazadagi qatlamni o'qib, sxemani yuklaydi. Qatlam bilan
// yuklanmasa asos qaytadi va layerErr to'ldiriladi (dastur ochiladi, administrator xatoni ko'radi va
// Konfiguratorda tuzatadi).
func effectiveSchema(ctx context.Context, eng *sqlite.Engine, schema fs.FS, base *metadata.SchemaRegistry) (reg *metadata.SchemaRegistry, layerErr error, err error) {
	files, err := readLayer(ctx, eng)
	if err != nil {
		return nil, nil, err
	}
	reg, lerr := loadLayered(schema, base, files)
	if lerr != nil {
		return base, lerr, nil
	}
	return reg, nil, nil
}
