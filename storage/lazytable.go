package storage

import (
	"sync"
	"sync/atomic"
)

// LazyTable - sxemaga kirmaydigan, birinçi murojaatda yaratiladigan xizmat jadvali. Xatosi eslab qolinmaydi: birinçi sörov
// uzilgan yoki baza band bölgan bölsa, keyingisi qaytadan urinadi. Avval (sync.Once) şunday xato dastur qayta oçilguniça
// qaytaverardi: ilova fayllar, takroriy sörov kaliti va tarix işlamay qolardi.
type LazyTable struct {
	mu    sync.Mutex
	ready atomic.Bool
}

// Ensure - jadval tayyor bölmasa create ni çaqiradi; bir vaqtda bitta çaqiruv.
func (l *LazyTable) Ensure(create func() error) error {
	if l.ready.Load() {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ready.Load() {
		return nil
	}
	if err := create(); err != nil {
		return err
	}
	l.ready.Store(true)
	return nil
}
