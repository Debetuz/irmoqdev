package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/storage"
)

// PostgreSQL SQLSTATE kodlari (https://www.postgresql.org/docs/current/errcodes-appendix.html).
const (
	sqlstateUniqueViolation     = "23505"
	sqlstateForeignKeyViolation = "23503"
	sqlstateNotNullViolation    = "23502"
	sqlstateCheckViolation      = "23514"
)

// Error — neytral qatlamga ko'chirilmagan (ya'ni ErrDuplicate/ErrNotFound/...
// to'rttasiga to'g'ri kelmaydigan) PostgreSQL xatosi uchun o'ram. Xom
// *pq.Error hech qachon chaqiruvchiga to'g'ridan-to'g'ri berilmaydi (§1.2) —
// bu tur o'rniga qaytadi, lekin errors.Unwrap orqali sababni saqlab qoladi.
type Error struct {
	Op  string
	Err error
}

func (e *Error) Is(target error) bool { return target == storage.ErrDriver && e.Op == opSQL }

const opSQL = "sql"

func (e *Error) Error() string { return fmt.Sprintf("postgres: %s: %v", e.Op, e.Err) }
func (e *Error) Unwrap() error { return e.Err }

// translateError — DB'ning xom xatosini shu paketning yoki storage
// paketining neytral turlariga o'giradi. Bu — StorageEngine ichidagi
// YAGONA joy, xato tarjimasi shu yerda markazlashgan.
func translateError(err error) error {
	if err == nil {
		return nil
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		switch pqErr.Code.Name() {
		case "division_by_zero":
			return &storage.ValueError{Msg: "nolga bo'lish", Err: pqErr}
		case "cardinality_violation":
			return &storage.ValueError{Msg: storage.ErrTextManyRows, Err: pqErr}
		case "unique_violation":
			ue := &storage.UniqueError{Table: pqErr.Table, Err: fmt.Errorf("%s", pqErr.Constraint), Declared: strings.HasPrefix(pqErr.Constraint, storage.IndexPrefixUnique)}
			if m := pgKeyRe.FindStringSubmatch(pqErr.Detail); m != nil {
				for _, c := range strings.Split(m[1], ", ") {
					ue.Columns = append(ue.Columns, c)
				}
				for _, v := range strings.Split(m[2], ", ") {
					ue.Values = append(ue.Values, "«"+v+"»")
				}
			}
			return ue
		case "foreign_key_violation":
			return pgRefError(pqErr)
		case "not_null_violation":
			return &storage.NotNullError{Table: pqErr.Table, Column: pqErr.Column, Err: &Error{Op: opSQL, Err: pqErr}}
		case "numeric_value_out_of_range":
			return &storage.ValueError{Msg: "son juda katta - ustunga yoki hisob natijasiga sig'maydi", Err: pqErr}
		case "string_data_right_truncation":
			return &storage.ValueError{Msg: "matn juda uzun - ustunga sig'maydi", Err: pqErr}
		case "datetime_field_overflow", "invalid_datetime_format":
			return &storage.ValueError{Msg: "sana noto'g'ri yoki ruxsat etilgan oraliqdan tashqarida", Err: pqErr}
		case "character_not_in_repertoire", "untranslatable_character":
			return &storage.ValueError{Msg: "matnda baza saqlay olmaydigan belgi bor (0 kodli yoki buzuq UTF-8)", Err: pqErr}
		case "check_violation":
			return &storage.ValueError{Msg: "qiymat ruxsat etilganlar ichida emas", Err: pqErr}
		case "invalid_text_representation":
			// Xabar tili serverga bog'liq, tur nomi va qiymat esa hamma tilda bir xil: ... uuid: "qiymat".
			if strings.Contains(pqErr.Message, "uuid") {
				v := ""
				if m := pgUUIDRe.FindStringSubmatch(pqErr.Message); m != nil {
					v = m[1]
				}
				return &storage.IDError{Value: v}
			}
			return &storage.ValueError{Msg: "qiymat turi mos emas", Err: pqErr}
		case "deadlock_detected":
			return fmt.Errorf("%w: %w", storage.ErrDeadlock, &Error{Op: opSQL, Err: pqErr})
		case "serialization_failure", "lock_not_available":
			return fmt.Errorf("%w: %w", storage.ErrBusy, &Error{Op: opSQL, Err: pqErr})
		case "query_canceled":
			return &Error{Op: "bekor qilindi", Err: pqErr}
		}
		return &Error{Op: opSQL, Err: pqErr}
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, sql.ErrNoRows) {
		return &Error{Op: "so'rov", Err: err} // baza nosozligi emas
	}
	return &Error{Op: opSQL, Err: err}
}

// writeError - translateError, lekin yozilayotgan qiymatlar ichidagi UUID bo'lmagan havola "noto'g'ri havola" bo'ladi
// (qaysi maydon ekani bilan) - SQLite'da ham FK shunday javob beradi.
func writeError(err error, table string, recs ...storage.Record) error {
	out := translateError(err)
	var ie *storage.IDError
	if !errors.As(out, &ie) {
		return out
	}
	re := &storage.RefError{Table: table, Value: ie.Value}
	for _, r := range recs {
		for _, k := range sortedMapKeysAny(r.Fields) {
			if s, ok := r.Fields[k].(string); ok && s == ie.Value {
				re.Column = k
				return re
			}
		}
	}
	return re
}

// Detail matni server tiliga bog'liq (rus/ingliz/...), shuning uchun "Key (ustun)=(qiymat)" qismi
// tildan mustaqil qavslar bo'yicha ajratiladi.
var pgKeyRe = regexp.MustCompile(`\(([^()]*)\)=\(([^()]*)\)`)

// jadval nomi Detail'da qo'shtirnoq ichida ("catalog_items") keladi.
var pgQuotedRe = regexp.MustCompile(`"([^"]+)"`)

// pgUUIDRe - `... uuid: "qiymat"` dagi qiymat: birinçi qöştirnoqdan oxirgisigaça, uning özida ham qöştirnoq bölişi mumkin.
var pgUUIDRe = regexp.MustCompile(`(?s)"(.*)"`)

func pgRefError(e *pq.Error) error {
	re := &storage.RefError{Table: e.Table}
	if m := pgKeyRe.FindStringSubmatch(e.Detail); m != nil {
		re.Column, re.Value = m[1], m[2]
		if q := pgQuotedRe.FindStringSubmatch(e.Detail[len(m[0]):]); q != nil {
			re.RefTable = q[1]
		}
	}
	return re
}
