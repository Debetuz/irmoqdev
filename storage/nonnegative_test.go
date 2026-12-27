package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// balanceTx - faqat BatchGetBalances: qoldiqlar "bazadagi" turda saqlanadi, sörovlar sanaladi.
type balanceTx struct {
	Tx
	rows  []BalanceRow
	calls []int // har sörovdagi kalitlar soni
	types map[string]metadata.DataType
}

func (b *balanceTx) BatchGetBalances(_ context.Context, q BalanceQuery) (map[string]Balance, error) {
	b.calls = append(b.calls, len(q.Keys))
	var found []BalanceRow
	for _, k := range q.Keys {
		for _, r := range b.rows {
			same := true
			for n, v := range k.Dims {
				same = same && fmt.Sprint(norm(v)) == fmt.Sprint(norm(r.Dims[n]))
			}
			if same {
				found = append(found, r)
			}
		}
	}
	return RegisterKeys{}.BalancesByKey(q.Keys, found, b.types), nil
}

// norm - baza kabi: ustun turiga keltiradi (sana - lahza, "7" - son).
func norm(v any) any {
	if s, ok := v.(string); ok {
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return t.UTC().UnixNano()
		}
	}
	if t, ok := v.(time.Time); ok {
		return t.UTC().UnixNano()
	}
	return v
}

func sale(dim string, v any, qty string) Record {
	return Record{Fields: map[string]any{dim: v, "movement_kind": "expense", "quantity": qty}}
}

func check(t *testing.T, tx *balanceTx, dim string, recs []Record) []string {
	t.Helper()
	rd := &metadata.RegisterDef{Name: "Stock", Dimensions: []metadata.FieldDef{{Name: dim, Type: metadata.TypeString}}}
	if typ, ok := tx.types[dim]; ok {
		rd.Dimensions[0].Type = typ
	}
	short, err := CheckNonNegative(context.Background(), tx, KeysOf(nil), rd, []string{"quantity"}, recs, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, s := range short {
		out = append(out, fmt.Sprintf("%v:%s", s.Dims[0].Value, s.Missing))
	}
	return out
}

func TestCheckNonNegative_Batched(t *testing.T) {
	row := func(v any, q string) BalanceRow {
		return BalanceRow{Dims: map[string]any{"d": v}, Resources: map[string]string{"quantity": q}}
	}

	// 450 kalit - 3 ta sörov, hamma manfiy topiladi, tartib harakatlardagidek.
	tx := &balanceTx{}
	var recs []Record
	for i := 0; i < 450; i++ {
		q := "1"
		if i%200 == 199 || i == 0 {
			q = "-2"
		}
		recs = append(recs, sale("d", fmt.Sprintf("k%d", i), "3"))
		tx.rows = append(tx.rows, row(fmt.Sprintf("k%d", i), q))
	}
	if got := check(t, tx, "d", recs); strings.Join(got, " ") != "k0:2 k199:2 k399:2" || fmt.Sprint(tx.calls) != "[200 200 50]" {
		t.Errorf("%v, sörovlar %v", got, tx.calls)
	}

	// Skript bergan sana - matn (boşqa mintaqada ham), bazadan kelgani - time.Time: bitta sörov yetadi.
	day := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	tx = &balanceTx{rows: []BalanceRow{row(day, "-1"), row(day.Add(time.Hour), "4"), row(day.Add(100*time.Nanosecond), "5")}, types: map[string]metadata.DataType{"d": metadata.TypeTimestamp}}
	got := check(t, tx, "d", []Record{sale("d", "2026-05-01T05:00:00+05:00", "1"), sale("d", "2026-05-01T01:00:00Z", "1")})
	if len(got) != 1 || !strings.HasSuffix(got[0], ":1") || fmt.Sprint(tx.calls) != "[2]" {
		t.Errorf("sana: %v, sörovlar %v", got, tx.calls)
	}

	// Tur mos kelmadi: moslaşmagan qator bor - topilmagan kalitlar bittalab söraladi, yetişmovçilik yöqolmaydi.
	tx = &balanceTx{rows: []BalanceRow{row(int64(7), "-5"), row("a", "1")}}
	if got := check(t, tx, "d", []Record{sale("d", "7", "5"), sale("d", "a", "1")}); strings.Join(got, " ") != "7:5" || fmt.Sprint(tx.calls) != "[2 1]" {
		t.Errorf("tur farqi: %v, sörovlar %v", got, tx.calls)
	}

	// Harakati qolmagan kalit (bekor qiliş) - qoldiq nol, ortiqça sörov yöq.
	tx = &balanceTx{rows: []BalanceRow{row("a", "1")}}
	if got := check(t, tx, "d", []Record{sale("d", "a", "1"), sale("d", "b", "1")}); len(got) != 0 || fmt.Sprint(tx.calls) != "[2]" {
		t.Errorf("böş kalit: %v, sörovlar %v", got, tx.calls)
	}
}

func TestShortages_Error(t *testing.T) {
	one := func(i int) *ShortageError {
		return &ShortageError{Register: fmt.Sprintf("R%d", i), Err: fmt.Errorf("%w: R%d", ErrInsufficientStock, i)}
	}
	if Shortages(nil) != nil {
		t.Error("böş röyxat xato emas")
	}
	first := one(0)
	if err := Shortages([]*ShortageError{first}); err != error(first) {
		t.Errorf("bitta: %v", err)
	}
	var list []*ShortageError
	for i := 0; i < 12; i++ {
		list = append(list, one(i))
	}
	err := fmt.Errorf("posting: %w", Shortages(list))
	var se *ShortageError
	if !errors.Is(err, ErrInsufficientStock) || !errors.As(err, &se) || se.Register != "R0" {
		t.Errorf("errors.Is/As: %v", err)
	}
	if s := err.Error(); !strings.Contains(s, "R9") || strings.Contains(s, "R10") || !strings.HasSuffix(s, "; yana 2 ta") {
		t.Errorf("matn: %s", s)
	}
}
