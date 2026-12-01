package testutil

import (
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// IndexSchemas — RunIndexSyncContract uchun ikki sxema (indekssiz va `sku` noyob).
func IndexSchemas(t *testing.T) (plain, withUnique *metadata.SchemaRegistry) {
	t.Helper()
	load := func(extra string) *metadata.SchemaRegistry {
		reg, err := metadata.LoadFS(fstest.MapFS{"catalogs/parts.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: Parts\nattributes:\n  - {name: sku, type: string, length: 20, optional: true}\n" + extra)}}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return reg
	}
	return load(""), load("indexes:\n  - {fields: [sku], unique: true}\n")
}
