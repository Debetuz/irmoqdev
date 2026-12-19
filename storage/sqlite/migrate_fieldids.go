package sqlite

import (
	"context"
	"fmt"

	"github.com/Debetuz/irmoqdev/metadata"
)

// SyncFieldIDs - `id:` bilan belgilangan maydonlarning JORIY ustun nomini `irmoq_schema_fields` xaritasiga yozadi
// (faqat xaritada hali yöq va ustuni bazada bor maydonlar; maʼlum yozuvlarga tegilmaydi - ular kutilayotgan
// qayta nomlaşning eski nomini saqlayotgan bölişi mumkin).
//
// Nima uçun kerak (2026-12-19): xarita ilgari faqat MigrateSchema işlaganda töldirilardi. GenerateDDL bilan
// yaratilgan yoki sxemasi hali özgarmagan bazada u böş edi, şuning uçun birinçi `id:` böyiça qayta nomlaş
// "yangi ustun" deb öqilardi: eski qiymat taşlandiq ustunda qolar, yangi ustun böş bölardi. Endi baza
// yaratilganda va har işga tuşişda çaqiriladi - qayta nomlaş kelgunga qadar eski nom xaritada böladi.
//
// `id:` li maydon bölmasa hech narsa yaratilmaydi (pay-as-you-go).
func (e *Engine) SyncFieldIDs(ctx context.Context, reg *metadata.SchemaRegistry) error {
	type target struct {
		table  string
		fields []metadata.FieldDef
	}
	var targets []target
	add := func(table string, fields []metadata.FieldDef) {
		for _, f := range fields {
			if f.ID != "" {
				targets = append(targets, target{table, fields})
				return
			}
		}
	}
	for _, name := range sortedKeys2(reg.Catalogs) {
		c := reg.Catalogs[name]
		add(CatalogTable(c.Name), c.Attributes)
	}
	for _, name := range sortedKeys2(reg.Documents) {
		d := reg.Documents[name]
		add(DocumentTable(d.Name), d.HeaderFields)
		for _, sec := range d.TabularOrder {
			add(DocumentSectionTable(d.Name, sec), d.TabularSections[sec])
		}
	}
	if len(targets) == 0 {
		return nil
	}
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return translateError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS `+schemaFieldsTable+` (
		table_name TEXT NOT NULL,
		field_id TEXT NOT NULL,
		column_name TEXT NOT NULL,
		PRIMARY KEY (table_name, field_id)
	);`); err != nil {
		return fmt.Errorf("%s: %w", schemaFieldsTable, translateError(err))
	}
	for _, t := range targets {
		exists, err := tableExists(ctx, tx, t.table)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		known, err := loadSchemaFieldMap(ctx, tx, t.table)
		if err != nil {
			return err
		}
		for _, f := range t.fields {
			if f.ID == "" {
				continue
			}
			if _, ok := known[f.ID]; ok {
				continue
			}
			col := sqliteColumnName(f.Name)
			has, err := columnExists(ctx, tx, t.table, col)
			if err != nil {
				return err
			}
			if !has {
				continue // ustun hali yöq: migratsiya özi qöşadi va yozadi
			}
			if err := setSchemaField(ctx, tx, t.table, f.ID, col); err != nil {
				return err
			}
		}
	}
	return translateError(tx.Commit())
}
