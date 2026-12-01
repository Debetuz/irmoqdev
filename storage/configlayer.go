package storage

import (
	"context"
	"time"
)

// Konfiguratsiya qatlami bazada (B64, 2026-12-01; tahlil docs/b64_konfiguratsiya_bazada_tahlil.md).
// Asos konfiguratsiya (va nashr qatlami) dastur ichida - faqat o'qish uchun; mijoz yoki hamkor
// o'zgarishlari shu jadvalda: yangi fayllar va asos fayllarining o'zgartirilgan nusxalari. Yuklashda
// `metadata.NewOverlayFS(asos, qatlam)` - bir xil yo'ldagi fayl qatlamdan olinadi.
//
// Jadval `irmoq_config_layer` kerak bo'lganda yaratiladi (sxema DDL'iga va versiyasiga kirmaydi),
// o'zgaruvchan (Append-Only emas). Asos obyektini qatlam orqali O'CHIRIB bo'lmaydi (Ibrohim qarori,
// 2026-12-01) - bu qoida yuqori qatlamda (api), jadval faqat saqlaydi.

// ConfigLayerTable — qatlam jadvali.
const ConfigLayerTable = "irmoq_config_layer"

// ConfigLayerFile — qatlamdagi bitta fayl. BaseHash — fayl asosdan nusxalangan bo'lsa o'sha paytdagi asos
// faylining SHA-256 (hex) xeshi; bo'sh — qatlamning o'z (yangi) fayli. Yetkazuvchi yangilanishida asos
// fayli o'zgargan bo'lsa (xesh farq qiladi) - ziddiyat.
type ConfigLayerFile struct {
	Path      string    `json:"path"` // nisbiy, "/" bilan: catalogs/Items.yaml
	Content   []byte    `json:"-"`
	BaseHash  string    `json:"base_hash,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ConfigLayerStore — Engine'ning ixtiyoriy imkoniyati (ikkala backend).
type ConfigLayerStore interface {
	// ConfigLayerFiles — barcha fayllar, yo'l bo'yicha tartibda (jadval yo'q - bo'sh ro'yxat).
	ConfigLayerFiles(ctx context.Context) ([]ConfigLayerFile, error)
	// PutConfigLayerFile — faylni yozadi (bor bo'lsa almashtiradi). UpdatedAt bo'sh bo'lsa hozirgi vaqt.
	PutConfigLayerFile(ctx context.Context, f ConfigLayerFile) error
	// DeleteConfigLayerFile — faylni o'chiradi (yo'q bo'lsa xato emas).
	DeleteConfigLayerFile(ctx context.Context, path string) error
}
