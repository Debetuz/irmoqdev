// Package testutil — faqat testlar uchun umumiy yordamchilar (2026-09-14).
package testutil

import (
	"os"
	"testing"
	"time"
)

// TempDir — testing.T.TempDir o'rniga, SQLite fayli yoki ishga tushirilgan
// .exe yaratadigan testlar uchun.
//
// Sabab (to'liq progonda qayta hosil qilingan): Windows'da fayl yopilgandan
// keyin ham antivirus/indeksator uni qisqa vaqt "delete pending" holatida
// ushlab turadi — testing.TempDir tozalashi "The directory is not empty"
// xatosini qayta urinmaydi va O'TGAN testni FAIL deb belgilaydi (har
// progonda boshqa test). Bu yerda tozalash qayta urinishlar bilan (5s gacha);
// baribir o'chmasa — test yiqitilmaydi, faqat log (tizim Temp papkasi).
func TempDir(t testing.TB) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "irmoq-test-")
	if err != nil {
		t.Fatalf("vaqtinchalik papka yaratilmadi: %v", err)
	}
	t.Cleanup(func() {
		var err error
		for i := 0; i < 50; i++ {
			if err = os.RemoveAll(dir); err == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Logf("vaqtinchalik papka o'chirilmadi (Windows fayl qulfi, test natijasiga ta'sir qilmaydi): %v", err)
	})
	return dir
}
