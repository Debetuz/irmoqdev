package storage

// MigrateNote - baza özgarişining tarjima uçun şakli: kod va qiymatlar (MigrateChange.Note, ikkala Engine). Konfigurator undan
// foydalanuvçi tilida gap tuzadi (`cfg.note_db_<kod>`), texnik matn - MigrateChange.String.
func MigrateNote(kind, table, column, from, to string) (string, map[string]any) {
	if kind == "account_mark" {
		kind = map[bool]string{true: "account_off", false: "account_on"}[to == "true"]
	}
	args := map[string]any{"table": table}
	for k, v := range map[string]string{"column": column, "from": from, "to": to} {
		if v != "" {
			args[k] = v
		}
	}
	return kind, args
}
