package conftest

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"time"
)

// Repozitoriydagi hamma konfiguratsiya va namunaning öz testlari (`tests/`) ötişi kerak (С2, O157): papkalar röyxati qölda
// yozilmaydi, aks holda yangi konfiguratsiya testlari hech qayerda yurmay qolardi. Har biri ikki marta: hozirgi soatda va yangi yilning
// birinçi daqiqalarida (oy, yil va UTC kuni çegarasi). Parallel emas: kiriş sessiyalari butun jarayonga umumiy (api.sessionManager),
// bir xil nomli foydalanuvçi boşqa bazadagisini çiqarib yuborardi.
func TestConfigTests(t *testing.T) {
	newYear := time.Date(time.Now().Year()+2, 1, 1, 0, 20, 0, 0, time.Local) // testlardagi qotirilgan sanalardan keyin
	clocks := map[string]*time.Time{"hozir": nil, "yil boşi": &newYear}
	found := 0
	for _, root := range []string{"configs", "examples"} {
		dirs, err := filepath.Glob(filepath.Join("..", "..", root, "*", Dir))
		if err != nil {
			t.Fatal(err)
		}
		for _, dir := range dirs {
			found++
			schema := filepath.Dir(dir)
			for clock, now := range clocks {
				t.Run(filepath.Base(schema)+"/"+clock, func(t *testing.T) {
					results, err := Run(context.Background(), Options{SchemaDir: schema, Now: now})
					if err != nil {
						t.Fatal(err)
					}
					if _, failed, _, _ := Summary(results); failed > 0 {
						var buf bytes.Buffer
						_ = Write(&buf, "pretty", results)
						t.Errorf("%s:\n%s", schema, buf.String())
					}
				})
			}
		}
	}
	if found < 5 {
		t.Errorf("testli konfiguratsiyalar: %d - papkalar topilmadimi?", found)
	}
}
