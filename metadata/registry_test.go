package metadata

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

func TestSchemaHolder_GetAndSwap(t *testing.T) {
	first := mustLoadTestdata(t)
	h := NewSchemaHolder(first)

	if h.Get() != first {
		t.Fatal("Get() boshlang'ich registry'ni qaytarmadi")
	}
	if h.Version() != first.Version {
		t.Error("Version() mos kelmadi")
	}

	second := mustLoadTestdata(t)
	if old := h.Swap(second); old != first {
		t.Error("Swap eski registry'ni qaytarmadi")
	}
	if h.Get() != second {
		t.Error("Swap'dan keyin Get yangi registry'ni qaytarmadi")
	}
}

func TestSchemaHolder_MustGetPanicsWhenEmpty(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("bo'sh holder uchun panic kutilgandi")
		}
	}()
	NewSchemaHolder(nil).MustGet()
}

// Eng muhim xulq: noto'g'ri sxema ishlab turgan tizimni yiqita olmasligi kerak.
func TestSchemaHolder_ReloadFailureKeepsOldSchema(t *testing.T) {
	good := mustLoadTestdata(t)
	h := NewSchemaHolder(good)

	broken := fstest.MapFS{
		"catalogs/a.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: A\nattributes:\n  - name: x\n    type: ref\n    ref: Catalog.Yoq\n")},
	}
	reg, err := h.Reload(func() (*SchemaRegistry, error) { return LoadFS(broken, ".") })
	if err == nil {
		t.Fatal("buzuq sxema uchun xato kutilgandi")
	}
	if reg != nil {
		t.Error("xato holatida nil registry kutilgandi")
	}
	if !strings.Contains(err.Error(), "joriy versiya saqlanib qoldi") {
		t.Errorf("xato xabari tushunarli emas: %v", err)
	}
	if h.Get() != good {
		t.Error("muvaffaqiyatsiz reload joriy sxemani almashtirib yubordi")
	}

	var errs SchemaErrors
	if !errors.As(err, &errs) {
		t.Error("SchemaErrors errors.As orqali ochilishi kerak")
	}
}

func TestSchemaHolder_ReloadSuccessSwaps(t *testing.T) {
	h := NewSchemaHolder(mustLoadTestdata(t))
	old := h.Get()

	newReg, err := h.Reload(func() (*SchemaRegistry, error) { return LoadFS(minimalFS(), ".") })
	if err != nil {
		t.Fatalf("kutilmagan xato: %v", err)
	}
	if h.Get() != newReg || newReg == old {
		t.Error("muvaffaqiyatli reload'dan keyin yangi registry o'rnatilmadi")
	}
}

func TestSchemaHolder_ReloadRejectsNil(t *testing.T) {
	h := NewSchemaHolder(mustLoadTestdata(t))
	if _, err := h.Reload(func() (*SchemaRegistry, error) { return nil, nil }); err == nil {
		t.Error("nil registry uchun xato kutilgandi")
	}
}

// -race bilan ishlaydi: o'qish yo'lida mutex yo'qligi to'g'ri ekanini tekshiradi.
func TestSchemaHolder_ConcurrentReadDuringSwap(t *testing.T) {
	a := mustLoadTestdata(t)
	b, err := LoadFS(minimalFS(), ".")
	if err != nil {
		t.Fatalf("kutilmagan xato: %v", err)
	}
	h := NewSchemaHolder(a)

	const readers = 8
	const iterations = 500

	var wg sync.WaitGroup
	stop := make(chan struct{})

	for i := 0; i < readers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				reg := h.Get()
				if reg == nil {
					t.Error("Get nil qaytardi")
					return
				}
				// Snapshot ichini o'qish — hech qachon yarim holat bo'lmasligi kerak.
				if len(reg.Catalogs) == 0 || reg.Version == "" {
					t.Error("yarim qurilgan registry ko'rindi")
					return
				}
			}
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < iterations; i++ {
			if i%2 == 0 {
				h.Swap(b)
			} else {
				h.Swap(a)
			}
		}
		close(stop)
	}()

	wg.Wait()
}
