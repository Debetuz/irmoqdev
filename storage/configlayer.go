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
// o'zgaruvchan (Append-Only emas). Asos obyektini qatlam orqali O'CHIRIB bo'lmaydi (loyiha qarori,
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
	// ChangeConfigLayerFiles - bir neça faylni BITTA tranzaksiyada yozadi va öçiradi (yöq faylni öçiriş xato emas).
	// ErrCommitUnknown - yozilgani nomaʼlum; boşqa har qanday xatoda heç narsa yozilmagan.
	ChangeConfigLayerFiles(ctx context.Context, puts []ConfigLayerFile, removes []string) error
	// UndoConfigLayerFiles - ChangeConfigLayerFiles yozganini bitta tranzaksiyada qaytaradi: puts - avvalgi holat, removes - qöşilgan
	// fayllar. written - biz qoldirgan holat: faylning UpdatedAt'i, yöq yozuv yoki nol vaqt - biz öçirganmiz. Birortasini boşqa server
	// özgartirgan bölsa heç narsa yozilmaydi: ErrStaleState.
	UndoConfigLayerFiles(ctx context.Context, puts []ConfigLayerFile, removes []string, written map[string]time.Time) error
	// ReplaceConfigLayerFiles — butun qatlamni BITTA tranzaksiyada almashtiradi (versiyaga qaytarish, import).
	ReplaceConfigLayerFiles(ctx context.Context, files []ConfigLayerFile) error

	// Qatlam versiyalari tarixi (B64e): har versiya - qatlamning zip surati (fayllar + base_hash manifesti).
	ConfigLayerVersions(ctx context.Context) ([]ConfigLayerVersion, error) // eng yangisi birinchi
	ConfigLayerVersion(ctx context.Context, id string) (ConfigLayerVersion, []byte, error)
	AddConfigLayerVersion(ctx context.Context, v ConfigLayerVersion, data []byte) error
}

// ConfigLayerVersionsTable — qatlam versiyalari jadvali (kerak bo'lganda yaratiladi).
const ConfigLayerVersionsTable = "irmoq_config_layer_versions"

// ConfigLayerVersion — qatlam versiyasi (surat mazmunisiz).
type ConfigLayerVersion struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	User      string    `json:"user,omitempty"`
	Note      string    `json:"note,omitempty"`
	Files     int       `json:"files"`
	Size      int64     `json:"size"`
}
