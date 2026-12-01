package metadata

import (
	"fmt"
	"sync"
	"sync/atomic"
)

// SchemaHolder — immutable SchemaRegistry'ni ushlab turuvchi atomik konteyner.
//
// O'qish yo'li mutex'siz: Get() bitta atomik load. Yozish yo'li (AI Configurator
// yoki admin sxemani o'zgartirganda) — yangi registry to'liq qurilib, so'ng bir
// zumda almashtiriladi. Eski so'rovlar o'z ishini eski (hamon to'g'ri) versiyada
// tugatadi; downtime yo'q, yarim yangilangan holat yo'q.
type SchemaHolder struct {
	p atomic.Pointer[SchemaRegistry]

	// reloadMu faqat yangilovchilarni ketma-ketlashtiradi: ikkita parallel
	// reload bir-birining natijasini bosib ketmasin. O'quvchilar bu mutex'ni
	// hech qachon ushlamaydi.
	reloadMu sync.Mutex
}

// NewSchemaHolder — tayyor registry bilan konteyner yaratadi.
func NewSchemaHolder(reg *SchemaRegistry) *SchemaHolder {
	h := &SchemaHolder{}
	if reg != nil {
		h.p.Store(reg)
	}
	return h
}

// Get — joriy snapshot. Lock yo'q, allokatsiya yo'q.
// Bitta so'rov davomida Get() bir marta chaqirilib, natija saqlanishi kerak:
// shunda so'rov o'rtasida sxema almashib ketmaydi.
func (h *SchemaHolder) Get() *SchemaRegistry { return h.p.Load() }

// MustGet — sxema hali yuklanmagan bo'lsa panic qiladi. Ishga tushish tartibi
// buzilganini erta ko'rsatish uchun.
func (h *SchemaHolder) MustGet() *SchemaRegistry {
	reg := h.p.Load()
	if reg == nil {
		panic("metadata: sxema hali yuklanmagan")
	}
	return reg
}

// Version — joriy sxema versiyasi (yuklanmagan bo'lsa bo'sh satr).
func (h *SchemaHolder) Version() string {
	if reg := h.p.Load(); reg != nil {
		return reg.Version
	}
	return ""
}

// Swap — yangi registry'ni o'rnatadi va eskisini qaytaradi.
func (h *SchemaHolder) Swap(reg *SchemaRegistry) *SchemaRegistry {
	if reg == nil {
		panic("metadata: nil registry bilan Swap")
	}
	h.reloadMu.Lock()
	defer h.reloadMu.Unlock()
	return h.p.Swap(reg)
}

// Reload — sxemani qayta yuklaydi va FAQAT to'liq muvaffaqiyatli bo'lsa
// almashtiradi. Xato bo'lsa joriy sxema tegilmagan holda qoladi — noto'g'ri
// YAML ishlab turgan tizimni yiqita olmaydi.
//
// Qaytaradi: yangi registry (yoki xato bo'lsa nil va xato).
func (h *SchemaHolder) Reload(load func() (*SchemaRegistry, error)) (*SchemaRegistry, error) {
	h.reloadMu.Lock()
	defer h.reloadMu.Unlock()

	reg, err := load()
	if err != nil {
		return nil, fmt.Errorf("sxema qayta yuklanmadi (joriy versiya saqlanib qoldi): %w", err)
	}
	if reg == nil {
		return nil, fmt.Errorf("sxema qayta yuklanmadi: loader nil qaytardi")
	}
	h.p.Store(reg)
	return reg, nil
}

// ReloadDir — Reload'ning eng ko'p ishlatiladigan ko'rinishi.
func (h *SchemaHolder) ReloadDir(dir string) (*SchemaRegistry, error) {
	return h.Reload(func() (*SchemaRegistry, error) { return LoadDir(dir) })
}
