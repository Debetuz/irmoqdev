package apicmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/api"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
	"github.com/Debetuz/irmoqdev/version"
)

// applyAppUpdate - konfiguratsiya relizini bazaga yozadi (api.ApplyAppUpdate), lekin tuzilma mos bölgandagina. `run` mavjud
// bazani moslaştirmaydi (uni dasturning .exe oçişi yoki Konfiguratordagi "▶" qiladi). Avval yangi jadvallarsiz baza ham yangi
// reliz deb belgilanardi va yangilaş işlovçilari eski tuzilmada bajarilardi (2026-12-31).
func applyAppUpdate(ctx context.Context, srv *api.Server, store storage.Engine, reg *metadata.SchemaRegistry, logf func(string, ...any)) error {
	if ss, ok := store.(storage.SettingsStore); ok && reg.App != nil && reg.App.Version != "" {
		stored, found, err := ss.Setting(ctx, "app_version")
		if err != nil {
			return fmt.Errorf("konfiguratsiya relizi öqilmadi: %w", err)
		}
		if !found || stored == "" || version.Compare(stored, reg.App.Version) < 0 {
			missing, err := missingStructure(ctx, store, reg)
			if err != nil {
				missing = []string{err.Error()}
			}
			if len(missing) > 0 {
				n := len(missing)
				if n > 5 {
					missing = append(missing[:5:5], "...")
				}
				if stored == "" {
					stored = "belgilanmagan"
				}
				logf("DIQQAT: baza tuzilmasi konfiguratsiya %s ga mos emas (%d ta farq: %s). Baza relizi özgartirilmadi (%s), yangi "+
					"obyektlar işlamaydi. Bazani dasturning .exe si moslaştiradi: irmoq pack bilan yiğib, şu bazani u bilan bir marta oçing",
					reg.App.Version, n, strings.Join(missing, "; "), stored)
				return nil
			}
		}
	}
	return srv.ApplyAppUpdate(ctx, logf)
}

// missingStructure - sxemada bor, bazada yöq jadval va ustunlar (moslaştirişning sinov yuritişi, heç narsa saqlanmaydi).
func missingStructure(ctx context.Context, store storage.Engine, reg *metadata.SchemaRegistry) ([]string, error) {
	var out []string
	switch eng := store.(type) {
	case *sqlite.Engine:
		cs, err := sqlite.MigrateSchema(ctx, eng, reg, true)
		if err != nil {
			return nil, err
		}
		for _, c := range cs {
			switch c.Kind {
			case sqlite.MigrateCreateTable:
				out = append(out, c.Table)
			case sqlite.MigrateAddColumn, sqlite.MigrateRenameColumn:
				out = append(out, c.Table+"."+c.Column)
			}
		}
	case *postgres.Engine:
		cs, err := postgres.MigrateSchema(ctx, eng.DB(), reg, true)
		if err != nil {
			return nil, err
		}
		for _, c := range cs {
			switch c.Kind {
			case postgres.MigrateCreateTable:
				out = append(out, c.Table)
			case postgres.MigrateAddColumn, postgres.MigrateRenameColumn:
				out = append(out, c.Table+"."+c.Column)
			}
		}
	}
	return out, nil
}
