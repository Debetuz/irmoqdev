package metadata

import (
	"strings"
	"testing"
)

const literalCatalog = "kind: catalog\nname: Goods\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: on_sale, type: bool}\n" +
	"  - {name: rank, type: int}\n  - {name: price, type: decimal, precision: 15, scale: 2}\n  - {name: since, type: timestamp}\n" +
	"  - {name: kind, type: enum, values: [good, service]}\n"

// Şartli formatlaş qiymati ustun turiga mos bölişi yuklaşda tekşiriladi: avval "abc" ötib ketar, hisobot esa har
// oçilganda "qoida qiymati son emas" bilan yiqilardi.
func TestReportFormat_ValueMatchesType(t *testing.T) {
	load := func(rule string) error {
		_, err := loadFiles(map[string]string{"catalogs/goods.yaml": literalCatalog,
			"reports/r.yaml": "kind: report\nname: Goods\nsource: Catalog.Goods\ncolumns: [title, on_sale, rank, price, since, kind]\nformat:\n  - {" + rule + ", style: warn}\n"})
		return err
	}
	for _, ok := range []string{`field: price, op: lt, value: "10.5"`, `field: price, op: eq, value: "-1e3"`, `field: rank, op: gt, value: "0.5"`, `field: on_sale, op: eq, value: "true"`,
		`field: kind, op: ne, value: service`, `field: title, op: eq, value: "abc"`, `field: title, op: eq, value: ""`} {
		if err := load(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{`field: price, op: lt, value: "abc"`, `field: price, op: lt, value: ""`, `field: price, op: lt`, `field: rank, op: eq, value: "1,5"`,
		`field: price, op: lt, value: "1e30000000"`, `field: on_sale, op: eq, value: "maybe"`, `field: on_sale, op: eq, value: "True"`, `field: kind, op: eq, value: goods`} {
		if err := load(bad); err == nil || !strings.Contains(err.Error(), "format[0].value") {
			t.Errorf("%s: xato kutilgan, olingan: %v", bad, err)
		}
	}
}
