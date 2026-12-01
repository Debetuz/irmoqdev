package postgres

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Hujjatga bo'ysunuvchi ma'lumot registri DDL'i (2026-09-14).
func TestGenerateDDL_InformationRegister_Recorder(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n")},
		"information_registers/set.yaml": &fstest.MapFile{Data: []byte("kind: information_register\nname: SetPrices\nrecorder: true\n" +
			"dimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\nfields:\n  - name: price\n    type: decimal\n    precision: 18\n    scale: 2\n")},
		"information_registers/last.yaml": &fstest.MapFile{Data: []byte("kind: information_register\nname: LastWarehouse\nrecorder: true\nperiodic: false\n" +
			"dimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\nfields:\n  - name: warehouse\n    type: string\n")},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	ddl, err := GenerateDDL(reg)
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	all := strings.Join(ddl.Statements(), "\n")
	for _, want := range []string{
		"CREATE TABLE info_setprices (",
		"recorder_id UUID NOT NULL",
		"recorder_type VARCHAR(48) NOT NULL",
		"line_no INT NOT NULL",
		"PRIMARY KEY (item, period)",
		"CREATE INDEX idx_info_setprices_recorder ON info_setprices (recorder_id);",
		"CREATE TABLE info_lastwarehouse (",
		"PRIMARY KEY (item)",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("DDL'da %q yo'q:\n%s", want, all)
		}
	}
}
