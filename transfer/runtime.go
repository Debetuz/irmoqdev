package transfer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Iş vaqtida yaratiladigan xizmat jadvallari (irmoq_*, sys_*): sxema DDL'iga kirmaydi, şuning uçun ular alohida röyxatlanadi. Yangi
// jadval qöşilib bu yerda unutilsa, köçiriş «DIQQAT» deydi va TestTransfer_RuntimeTables yiqiladi (2027-01-01: yuborilmagan
// xabarlar va almaşuv jurnali şunday jimgina tuşib qolgan edi).

// notCopied - köçirilmaydigan jadvallar va sababi.
var notCopied = map[string]string{
	"irmoq_schema_fields": "nişonda joriy sxemadan yoziladi",
	"irmoq_meta":          "bitta faylli dasturning öz belgisi, PostgreSQL'da işlatilmaydi",
	"irmoq_phone_lease":   "telefon liniyasining bir daqiqalik ijarasi, yangi server uni özi oladi",
}

// copiedByEngine - SQLiteToPostgres'da storage usullari bilan köçiriladiganlari.
var copiedByEngine = []string{storage.SettingsTable, storage.UnpostLogTable, storage.ConfigLayerTable, storage.ConfigLayerVersionsTable,
	"irmoq_attachments", "irmoq_doc_links", "irmoq_events", storage.VersionsTable}

// rawTable - qatorlari öz holida köçiriladigan jadval: ustunlari ikkala bazada bir xil.
type rawTable struct {
	name   string
	cols   []string
	order  string
	ensure func(ctx context.Context, dst *postgres.Engine) error
	// diag - diagnostika matni (taşqi tizim javobi); done - qatorning özi ham faqat tarix bölgan holat (SQL şarti). Faqat şularda
	// PostgreSQL saqlamaydigan bayt almaştiriladi; boşqasida köçiriş töxtaydi: özgartirilgan tana yoki kalit bilan xabar ketmasin.
	diag []string
	done string
}

var rawTables = []rawTable{
	{"irmoq_outbox", []string{"id", "endpoint", "method", "path", "body", "headers", "msg_key", "recorder_type", "recorder_id", "status", "attempts",
		"next_at", "locked_until", "last_error", "resp_status", "resp_body", "created_at", "sent_at"}, "id",
		func(ctx context.Context, dst *postgres.Engine) error { return dst.EnsureOutbox(ctx) },
		[]string{"resp_body", "last_error"}, "status IN ('" + storage.OutboxSent + "', '" + storage.OutboxCanceled + "')"},
	{storage.ChangesTable, []string{"seq", "kind", "object", "object_id", "origin", "at"}, "seq",
		func(ctx context.Context, dst *postgres.Engine) error { _, err := dst.MaxChangeSeq(ctx); return err }, nil, "false"},
	{"irmoq_idempotency", []string{"scope", "key", "hash", "status", "body", "created_at"}, "scope, key",
		func(ctx context.Context, dst *postgres.Engine) error {
			_, err := dst.GetIdempotency(ctx, "", "")
			return err
		}, nil, "false"},
	// Qönğiroqlar jurnali (O148): kunlik çeklovlar ham şundan hisoblanadi. Hammasi tarix.
	{"irmoq_calls", []string{"id", "line", "phone", "started_at", "seconds", "end_reason", "test", "orders", "audio_in", "text_in", "audio_out", "text_out", "cost",
		"detail"}, "started_at, id",
		func(ctx context.Context, dst *postgres.Engine) error { return dst.EnsureCalls(ctx) }, nil, "true"},
}

// serviceTables - manbadagi xizmat jadvallari.
func serviceTables(ctx context.Context, src *sql.DB) ([]string, error) {
	return names(ctx, src, "SELECT name FROM sqlite_master WHERE type = 'table' AND (name LIKE 'irmoq~_%' ESCAPE '~' OR name LIKE 'sys~_%' ESCAPE '~') ORDER BY name")
}

// targetTables - nişonning joriy sxemasidagi hamma jadvallar.
func targetTables(ctx context.Context, dst *sql.DB) ([]string, error) {
	return names(ctx, dst, "SELECT tablename::text FROM pg_tables WHERE schemaname = current_schema() ORDER BY 1")
}

// visibleTables - nomi sxemasiz yozilganda topiladigan hamma jadvallar (search_path böyiça): yuqoridagi böş sxema pastdagi boşqa
// bazani yaşirib qöymasin.
func visibleTables(ctx context.Context, dst *sql.DB) ([]string, error) {
	return names(ctx, dst, "SELECT DISTINCT tablename::text FROM pg_tables WHERE schemaname = ANY(current_schemas(false)) ORDER BY 1")
}

// lockTarget - nişonga bir vaqtda bitta köçiriş: ikkinçisi yiqilib, birinçisining jadvallarini öçirib yuborardi. Qulf alohida ulanişdagi
// tranzaksiyada, unlock yoki ulaniş uzilgunça turadi.
func lockTarget(ctx context.Context, dst *sql.DB) (unlock func(), err error) {
	tx, err := dst.BeginTx(context.WithoutCancel(ctx), nil) // ctx bekor bölsa ham nişon tozalangunça qulf turadi
	if err != nil {
		return nil, fmt.Errorf("transfer: nishonni qulflab bo'lmadi: %w", err)
	}
	var got bool
	err = tx.QueryRowContext(ctx, "SELECT pg_try_advisory_xact_lock(hashtext('irmoq transfer'), hashtext(coalesce(current_schema(), '')))").Scan(&got)
	if err == nil && got {
		return func() { _ = tx.Rollback() }, nil
	}
	_ = tx.Rollback()
	if err != nil {
		return nil, fmt.Errorf("transfer: nishonni qulflab bo'lmadi: %w", err)
	}
	return nil, errors.New("transfer: bu nishonga hozir boshqa ko'chirish ketyapti - tugashini kuting; hech narsaga tegilmadi")
}

func quote(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

func names(ctx context.Context, db *sql.DB, q string) ([]string, error) {
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// ours - köçiriş yaratadigan jadvalmi: sxemadagi yoki xizmat jadvali.
func ours(name string, schema []string) bool {
	return slices.Contains(schema, name) || strings.HasPrefix(name, "irmoq_") || strings.HasPrefix(name, "sys_")
}

// dropNew - yiqilgan köçirişda paydo bölgan jadvallarni öçiradi; before - köçirişdan oldin bor edi, begona jadvalga tegilmaydi.
func dropNew(db *sql.DB, before, schema []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute) // köçirişning öz ctx'i bekor bölgan bölişi mumkin
	defer cancel()
	now, err := targetTables(ctx, db)
	if err != nil {
		return err
	}
	var left []string
	for _, n := range now {
		if slices.Contains(before, n) || !ours(n, schema) {
			continue
		}
		if _, err := db.ExecContext(ctx, "DROP TABLE IF EXISTS "+quote(n)+" CASCADE"); err != nil {
			left = append(left, n)
		}
	}
	if len(left) > 0 {
		return fmt.Errorf("öçmay qolgan jadvallar: %s", strings.Join(left, ", "))
	}
	return nil
}

// copyRuntime - rawTables dan manbada borlari. Almaşuv jurnalining raqamlari saqlanadi va keyingisi manbadagi oxirgisidan davom etadi:
// tugunlar şu raqamlar böyiça tasdiqlagan (exNode.AckedUpto).
func copyRuntime(ctx context.Context, src *sqlite.Engine, dst *postgres.Engine, have []string, logf func(string, ...any)) error {
	for _, rt := range rawTables {
		if !slices.Contains(have, rt.name) {
			continue
		}
		if err := rt.ensure(ctx, dst); err != nil {
			return fmt.Errorf("transfer: %s: %w", rt.name, err)
		}
		n, err := copyRaw(ctx, src.DB(), dst.DB(), rt)
		if err != nil {
			return fmt.Errorf("transfer: %s: %w", rt.name, err)
		}
		if rt.name == storage.ChangesTable {
			last, err := src.MaxChangeSeq(ctx)
			if err != nil {
				return fmt.Errorf("transfer: %s: %w", rt.name, err)
			}
			if last > 0 {
				if _, err := dst.DB().ExecContext(ctx, "SELECT setval($1::regclass, $2, true)", storage.ChangesTable+"_seq_seq", last); err != nil {
					return fmt.Errorf("transfer: %s raqami: %w", rt.name, err)
				}
			}
		}
		if n > 0 {
			logf("  %s: %d qator ko'chirildi", rt.name, n)
		}
	}
	return nil
}

func copyRaw(ctx context.Context, src, dst *sql.DB, rt rawTable) (n int64, err error) {
	rows, err := src.QueryContext(ctx, "SELECT "+rt.done+", "+strings.Join(rt.cols, ", ")+" FROM "+rt.name+" ORDER BY "+rt.order)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	tx, err := dst.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	ins, err := tx.PrepareContext(ctx, pq.CopyIn(rt.name, rt.cols...)) // har qatorga alohida sörov uzoqdagi serverda soatlab ketardi
	if err != nil {
		return 0, err
	}
	defer ins.Close()
	var done bool
	vals, ptrs := make([]any, len(rt.cols)), []any{&done}
	for i := range vals {
		ptrs = append(ptrs, &vals[i])
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return n, err
		}
		for i, v := range vals {
			if b, ok := v.([]byte); ok { // hamma ustun matn yoki son; COPY esa baytni bytea deb yozardi
				vals[i] = string(b)
			}
			s, ok := vals[i].(string)
			if !ok || utf8.ValidString(s) && !strings.Contains(s, "\x00") {
				continue
			}
			if !done && !slices.Contains(rt.diag, rt.cols[i]) {
				return n, fmt.Errorf("%s=%v qatorining %s ustunida PostgreSQL saqlay olmaydigan bayt bor (NUL yoki buzuq UTF-8): "+
					"avval eski bazada bu yozuvni yakunlang yoki bekor qiling", rt.cols[0], vals[0], rt.cols[i])
			}
			vals[i] = strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "")
		}
		if _, err := ins.ExecContext(ctx, vals...); err != nil {
			return n, err
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return n, err
	}
	if _, err := ins.ExecContext(ctx); err != nil {
		return n, err
	}
	return n, tx.Commit()
}

// verifyRuntime - xizmat jadvallarida ham qatorlar soni teng; röyxatda yöq jadval haqida ogohlantiriladi.
func verifyRuntime(ctx context.Context, src, dst *sql.DB, have, schema []string, logf func(string, ...any)) error {
	for _, n := range have {
		if notCopied[n] != "" || slices.Contains(schema, n) { // sxemadagisi (sys_audit_log) verifyTable'da
			continue
		}
		known := slices.Contains(copiedByEngine, n) || slices.ContainsFunc(rawTables, func(rt rawTable) bool { return rt.name == n })
		var ns, nd int64
		if err := src.QueryRowContext(ctx, "SELECT count(*) FROM "+quote(n)).Scan(&ns); err != nil {
			return fmt.Errorf("transfer: tekshiruv: %s: %w", n, err)
		}
		if ns == 0 {
			continue
		}
		if !known {
			logf("DIQQAT: %s jadvali ko'chirilmadi (%d qator): bu versiya uni bilmaydi", n, ns)
			continue
		}
		if err := dst.QueryRowContext(ctx, "SELECT count(*) FROM "+n).Scan(&nd); err != nil {
			return fmt.Errorf("transfer: tekshiruv: %s: %w", n, err)
		}
		if ns != nd {
			return fmt.Errorf("transfer: tekshiruv: %s: qatorlar soni mos emas (manba %d, nishon %d) - manba ko'chirish paytida o'zgargan bo'lishi mumkin", n, ns, nd)
		}
	}
	return nil
}
