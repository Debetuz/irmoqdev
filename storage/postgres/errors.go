package postgres

import (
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
			return &Error{Op: "sql", Err: errors.New("nolga bo'lish")}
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
			return &storage.NotNullError{Table: pqErr.Table, Column: pqErr.Column, Err: &Error{Op: "sql", Err: pqErr}}
		}
		return &Error{Op: "sql", Err: pqErr}
	}
	return &Error{Op: "sql", Err: err}
}

// Detail matni server tiliga bog'liq (rus/ingliz/...), shuning uchun "Key (ustun)=(qiymat)" qismi
// tildan mustaqil qavslar bo'yicha ajratiladi.
var pgKeyRe = regexp.MustCompile(`\(([^()]*)\)=\(([^()]*)\)`)

// jadval nomi Detail'da qo'shtirnoq ichida ("catalog_items") keladi.
var pgQuotedRe = regexp.MustCompile(`"([^"]+)"`)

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
