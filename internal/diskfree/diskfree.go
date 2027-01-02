// Package diskfree - papka turgan diskdagi böş joy. Zaxira disk tölguniça yozilmasligi uçun: SQLite bazasi odatda şu diskda va joy
// tugasa hujjat ham saqlanmay qoladi.
package diskfree

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var errUnknown = errors.New("diskdagi böş joyni bilib bölmadi")

// At - dir turgan diskda şu foydalanuvçiga oçiq böş joy, bayt. Papka hali yaratilmagan bölsa - eng yaqin mavjud ota papkasi.
func At(dir string) (int64, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return 0, err
	}
	for {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return free(dir)
		}
		up := filepath.Dir(dir)
		if up == dir {
			return 0, errUnknown
		}
		dir = up
	}
}

// Require - dir diskida need baytdan kam joy bölsa xato. Joyni bilib bölmasa xato emas: tekşiruv nusxa olişni töxtatib qöymasin.
func Require(dir string, need int64) error {
	if have, err := At(dir); err == nil && have < need {
		return fmt.Errorf("diskda joy yetmaydi (%s): %s kerak, %s böş", dir, Size(need), Size(have))
	}
	return nil
}

// WithRoom - n baytli nusxa yozişga keragi: yana köpi bilan 1 GB böş qolsin, şu diskdagi işlayotgan baza yozolmay qolmasin.
func WithRoom(n int64) int64 { return n + min(n, 1<<30) }

// Size - "1.5 GB", "320 MB".
func Size(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%d MB", (n+1<<20-1)>>20)
}
