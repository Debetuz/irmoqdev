package api

import (
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// storage.PastShortages bazadagi natijasi oddiy hisob bilan bir xil: tasodifiy harakatlar, böş ölçov, oy çegarasi, bir
// paytdagi harakatlar, jamlanma bor va yöq registr.
func TestPastShortage_Random(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		for _, totals := range []string{"", "totals: {enabled: true}\n"} {
			fs := fstest.MapFS{"registers/stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\nlock_order: [place, day]\n" + totals +
				"dimensions:\n  - {name: place, type: string, length: 10}\n  - {name: day, type: timestamp, optional: true}\n" +
				"resources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3, non_negative: true}\n  - {name: pieces, type: int, non_negative: true}\n")}}
			reg, err := metadata.LoadFS(fs, ".")
			if err != nil {
				t.Fatal(err)
			}
			var store storage.Engine
			set := func(s *Server) { store = s.Store }
			if pg {
				testServerPostgresReg(t, reg, nil, set)
			} else {
				testServerSQLiteReg(t, reg, nil, set)
			}
			seen := map[bool]int{}
			for seed := range uint64(60) {
				got, want := randomPast(t, store, reg.Registers["Stock"], rand.New(rand.NewPCG(seed, 31)))
				if got != want {
					t.Fatalf("totals %q, seed %d:\n%s\nkutilgan:\n%s", totals, seed, got, want)
				}
				seen[want != ""]++
			}
			if seen[true] < 10 || seen[false] < 5 {
				t.Errorf("maʼlumot bir xil: %v", seen)
			}
		}
	})
}

func randomPast(t *testing.T, store storage.Engine, rd *metadata.RegisterDef, rnd *rand.Rand) (got, want string) {
	t.Helper()
	ctx := t.Context()
	base := time.Date(2026, 1, 30, 22, 0, 0, 0, time.UTC)
	moment := func() time.Time { return base.Add(time.Duration(rnd.IntN(14)) * 7 * time.Hour) } // 1-fevralni kesib ötadi
	days := []any{nil, time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 5, 2, 0, 0, 0, 0, time.UTC)}
	move := func(at time.Time, kind string, scale int) storage.Record {
		id, _ := uuid.NewV7()
		return storage.Record{Table: postgres.RegisterTable(rd.Name), ID: id.String(), Fields: map[string]any{
			"period": at, "movement_kind": kind, "recorder_id": uuid.NewString(), "recorder_type": "X", "line_no": int64(1),
			"place": string(rune('a' + rnd.IntN(2))), "day": days[rnd.IntN(3)],
			"quantity": decimal.New(int64(rnd.IntN(4000*scale)), -3).String(), "pieces": int64(rnd.IntN(4 * scale))}}
	}
	kinds := []string{"receipt", "expense"}
	var other []storage.Record
	for range 30 {
		other = append(other, move(moment(), kinds[rnd.IntN(2)], 1))
	}
	c := storage.PastChange{}
	oldAt, newAt, kind := moment(), moment(), kinds[rnd.IntN(2)]
	for range 4 {
		c.Removed = append(c.Removed, move(oldAt, kind, 3))
	}
	if rnd.IntN(4) > 0 { // aks holda bekor qiliş
		for _, r := range c.Removed {
			n := move(newAt, kind, 3)
			n.Fields["place"], n.Fields["day"] = r.Fields["place"], r.Fields["day"]
			c.Added = append(c.Added, n)
		}
	}

	tx, err := store.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	now := append(append([]storage.Record{}, other...), c.Added...)
	if err := tx.BulkInsert(ctx, postgres.RegisterTable(rd.Name), now); err != nil {
		t.Fatal(err)
	}
	keys := storage.KeysOf(store)
	list, err := storage.PastShortages(ctx, tx, keys, rd, []string{"quantity", "pieces"}, c)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, s := range list {
		k := storage.BalanceKey{Dims: map[string]any{"place": s.Dims[0].Value, "day": s.Dims[1].Value}}
		lines = append(lines, fmt.Sprintf("%s %s %s %s", k.Hash(), s.Resource, s.At.Format(time.RFC3339), s.Missing))
	}

	// Oddiy hisob: har kalit va resurs uçun har paytda amaldan oldingi va keyingi qoldiq.
	sum := func(recs []storage.Record, hash, res string, at time.Time) decimal.Decimal {
		out := decimal.Zero
		for _, r := range recs {
			if keys.Key(rd, r.Fields).Hash() != hash || r.Fields["period"].(time.Time).After(at) {
				continue
			}
			v := decimal.RequireFromString(fmt.Sprint(r.Fields[res]))
			if r.Fields["movement_kind"] == "expense" {
				v = v.Neg()
			}
			out = out.Add(v)
		}
		return out
	}
	var expect []string
	done := map[string]bool{}
	for _, r := range c.Removed {
		k := keys.Key(rd, r.Fields)
		if done[k.Hash()] {
			continue
		}
		done[k.Hash()] = true
		for _, res := range []string{"quantity", "pieces"} {
			for i := range 14 {
				at := base.Add(time.Duration(i) * 7 * time.Hour)
				after := sum(now, k.Hash(), res, at)
				before := sum(append(append([]storage.Record{}, other...), c.Removed...), k.Hash(), res, at)
				if after.IsNegative() && after.LessThan(before) {
					expect = append(expect, fmt.Sprintf("%s %s %s %s", k.Hash(), res, at.Format(time.RFC3339), after.Neg()))
					break
				}
			}
		}
	}
	sort.Strings(lines)
	sort.Strings(expect)
	return strings.Join(lines, "\n"), strings.Join(expect, "\n")
}
