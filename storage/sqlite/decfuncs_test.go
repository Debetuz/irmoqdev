package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// So'rov tili uchun SQLite funksiyalari (decfuncs.go): aniq decimal, butun son to'lib ketishi, LIKE, kollatsiya.

func TestDecFuncs(t *testing.T) {
	e, err := Open(filepath.Join(testutil.TempDir(t), "f.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	ctx := context.Background()
	one := func(q string) (string, error) {
		var s *string
		if err := e.db.QueryRowContext(ctx, q).Scan(&s); err != nil {
			return "", err
		}
		if s == nil {
			return "NULL", nil
		}
		return *s, nil
	}
	cases := []struct{ q, want string }{
		{`SELECT irm_dec_add('0.1', '0.2', 2)`, "0.30"}, // float: 0.30000000000000004
		{`SELECT irm_dec_mul('1234567.89', '9876543.21', 4)`, "12193263111263.5269"},
		{`SELECT irm_dec_div('10.005', '2', 6)`, "5.002500"},
		{`SELECT irm_dec_div('1', '3', 6)`, "0.333333"},
		{`SELECT irm_dec_div('2', '3', 6)`, "0.666667"},
		{`SELECT irm_dec_div('-1', '3', 6)`, "-0.333333"},
		{`SELECT irm_dec_div('5', '2', 0)`, "3"}, // yarimdan yuqoriga
		{`SELECT irm_dec_round('2.675', 2)`, "2.68"},
		{`SELECT irm_dec_neg('10.50', 2)`, "-10.50"},
		{`SELECT irm_dec_fmt(5, 2)`, "5.00"},
		{`SELECT irm_dec_add(NULL, '1', 2)`, "NULL"},
		{`SELECT irm_dec_sum_s2(x) FROM (SELECT '0.10' AS x UNION ALL SELECT '0.20' UNION ALL SELECT '0.30')`, "0.60"},
		{`SELECT irm_dec_sum_s2(x) FROM (SELECT '1' AS x WHERE 0)`, "NULL"},
		{`SELECT irm_dec_avg_s6(x) FROM (SELECT '1' AS x UNION ALL SELECT '2')`, "1.500000"},
		{`SELECT irm_dec_max(x) FROM (SELECT '9' AS x UNION ALL SELECT '10' UNION ALL SELECT '9.5')`, "10"},
		{`SELECT irm_dec_min(x) FROM (SELECT '-1' AS x UNION ALL SELECT '0.5')`, "-1"},
		{`SELECT irm_int_add(9223372036854775806, 1)`, "9223372036854775807"},
		{`SELECT irm_like('a%', 'apple')`, "1"},
		{`SELECT irm_like('a%', 'Apple')`, "0"}, // registrga sezgir
		{`SELECT irm_like('a\%', 'a%')`, "1"},
		{`SELECT irm_like('a\%', 'ab')`, "0"},
		{`SELECT irm_like('_b', 'ab')`, "1"},
		{`SELECT irm_lower('РУЧКА')`, "ручка"},
		{`SELECT x FROM (SELECT '10' AS x UNION ALL SELECT '9' UNION ALL SELECT '-1' UNION ALL SELECT '0.5') ORDER BY x COLLATE IRM_DEC LIMIT 1`, "-1"},
		{`SELECT '10.50' = '10.5' COLLATE IRM_DEC`, "1"},
		{`SELECT '9' < '10' COLLATE IRM_DEC`, "1"},
	}
	for _, c := range cases {
		got, err := one(c.q)
		if err != nil {
			t.Errorf("%s: %v", c.q, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s = %s, %s kutilgan edi", c.q, got, c.want)
		}
	}

	// To'lib ketish va nolga bo'lish — jim natija emas, XATO.
	for _, q := range []string{
		`SELECT irm_int_add(9223372036854775807, 1)`,
		`SELECT irm_int_mul(4611686018427387904, 2)`,
		`SELECT irm_int_sub(-9223372036854775807, 2)`,
		`SELECT irm_int_mod(5, 0)`,
		`SELECT irm_dec_div('1', '0', 2)`,
		`SELECT irm_dec_add(1.5, '1', 2)`, // float argument (REAL) qabul qilinmaydi — AGENTS.md qoida 1
	} {
		if _, err := one(q); err == nil {
			t.Errorf("%s: xato kutilgan edi", q)
		} else if !strings.Contains(err.Error(), "to'lib") && !strings.Contains(err.Error(), "nolga") && !strings.Contains(err.Error(), "float") {
			t.Errorf("%s: kutilmagan xato: %v", q, err)
		}
	}
}
