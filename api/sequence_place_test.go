package api

import (
	"fmt"
	"math/rand"
	"net/http"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/internal/sequence"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Bir xil sana-vaqtdagi hujjatlar qayta ötkaziş navbatida BIRINÇI harakatining raqami böyiça turadi. Ikki hujjat bir paytda
// ötsa raqamlari aralaşadi: şu guruhdagi harakati keyin, özi esa oldin turgan hujjat "keyingi" emas (O38).

const placeAt = "2026-01-10T09:00:00Z"

func placeReg(t *testing.T) *metadata.SchemaRegistry {
	reg := func(name, dims, rule string) *fstest.MapFile {
		return rvFile("kind: register\nname: " + name + "\ntype: balance\ndimensions:\n  - {name: item, type: string, length: 10}\n" + dims + rule +
			"resources:\n  - {name: qty, type: decimal, precision: 18, scale: 2}\n")
	}
	doc := func(name, regs string) *fstest.MapFile {
		return rvFile("kind: document\nname: " + name + "\nheader:\n  - {name: note, type: string, length: 10, optional: true}\ntabular_sections:\n  lines:\n" +
			"    - {name: reg, type: string, length: 10}\n    - {name: move, type: string, length: 10}\n    - {name: item, type: string, length: 10}\n" +
			"    - {name: note, type: string, length: 10, optional: true}\npost_registers: [" + regs + "]\nscript_inline: |\n" +
			"  for l in lines {\n      m := {movement_kind: l.move, item: l.item, qty: decimal(\"1\")}\n      if l.reg != \"Plain\" { m.note = l.note == \"\" ? undefined : 1 }\n" +
			"      movements[l.reg].add(m)\n  }\n")
	}
	note := "  - {name: note, type: int, optional: true}\nlock_order: [item, note]\n"
	return rvLoad(t, fstest.MapFS{
		"registers/plain.yaml": reg("Plain", "lock_order: [item]\n", ""),
		"registers/lots.yaml":  reg("Lots", note, "lock_by: [item]\n"),
		"registers/avg.yaml":   reg("Avg", note, "sequence: true\n"),
		"documents/wide.yaml":  doc("Wide", "Plain, Lots, Avg"),
		"documents/lot.yaml":   doc("Lot", "Lots"),
	})
}

// placeDoc - ötkazilgan hujjat; qator: registr, harakat, tovar, izoh (böş - bazada NULL).
func (e *repostEnv) placeDoc(name string, lines ...[4]string) string {
	e.t.Helper()
	var rows []map[string]any
	for _, l := range lines {
		row := map[string]any{"reg": l[0], "move": l[1], "item": l[2]}
		if l[3] != "" {
			row["note"] = l[3]
		}
		rows = append(rows, row)
	}
	id := e.create("documents/"+name, map[string]any{"header": map[string]any{"date": placeAt}, "sections": map[string]any{"lines": rows}})
	if c, b := e.call("POST", "documents/"+name+"/"+id+"/post", map[string]any{}); c != http.StatusOK {
		e.t.Fatalf("%s ötmadi: %d %v", name, c, b)
	}
	return id
}

type placeRow struct{ table, id, doc string }

func (e *repostEnv) placeRows() (rows []placeRow) {
	e.t.Helper()
	for _, r := range []string{"Plain", "Lots", "Avg"} {
		recs, err := e.srv.Store.Find(e.t.Context(), storage.Query{Table: postgres.RegisterTable(r), OrderBy: []string{"id"}})
		if err != nil {
			e.t.Fatal(err)
		}
		for _, rec := range recs {
			rows = append(rows, placeRow{postgres.RegisterTable(r), rec.ID, rec.Fields["recorder_id"].(string)})
		}
	}
	return rows
}

// renumber - harakatlarga şu tartibda yangi, öşib boruvçi raqam beradi (bir paytda ötgan hujjatlardagidek).
func (e *repostEnv) renumber(rows []placeRow) {
	e.t.Helper()
	db, pg := storeDB(e.srv)
	tx, err := db.Begin()
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	for i := range rows {
		id := uuid.Must(uuid.NewV7()).String()
		q := "UPDATE " + rows[i].table + " SET id = ? WHERE id = ?"
		if pg {
			q = "UPDATE " + rows[i].table + " SET id = $1::uuid WHERE id = $2::uuid"
		}
		if _, err := tx.Exec(q, id, rows[i].id); err != nil {
			e.t.Fatal(err)
		}
		rows[i].id = id
	}
	if err := tx.Commit(); err != nil {
		e.t.Fatal(err)
	}
}

func TestSequence_SameMomentPlace(t *testing.T) {
	eachStore(t, placeReg, func(t *testing.T, e *repostEnv, _ bool) {
		out := [4]string{"Lots", "expense", "a", ""}
		// order - harakatlar tartibi: 0 - Wide'ning birinçi registridagi, 1 - bekor qilinadigan çiqim, 2 - Wide'ning çiqimi,
		// 3 - uçinçi hujjatning çiqimi.
		for _, c := range []struct {
			name  string
			order []int
			later bool
			gone  bool // Wide turi sxemadan olib taşlangan: örni nomaʼlum, eskirgan deb olinadi
		}{
			{"Wide oldin turadi, çiqimi keyin yozilgan", []int{0, 1, 2}, false, false},
			{"Wide butunlay keyin", []int{1, 0, 2}, true, false},
			{"Wide butunlay oldin", []int{0, 2, 1}, false, false},
			{"Wide oldin, uçinçi hujjat keyin", []int{0, 1, 2, 3}, true, false},
			{"Wide oldin, uçinçi hujjat undan ham oldin", []int{3, 0, 1, 2}, false, false},
			{"Wide oldin, turi sxemada yöq", []int{0, 1, 2}, true, true},
		} {
			e.t = t
			wide := e.placeDoc("Wide", [4]string{"Plain", "receipt", "z", ""}, out)
			docs := map[string]string{"wide": wide, "own": e.placeDoc("Lot", out)}
			if slices.Contains(c.order, 3) {
				docs["third"] = e.placeDoc("Lot", out)
			}
			var rows []placeRow
			all := e.placeRows()
			for _, n := range c.order {
				i := slices.IndexFunc(all, func(r placeRow) bool {
					return r.doc == docs[[]string{"wide", "own", "wide", "third"}[n]] && (r.table == postgres.RegisterTable("Plain")) == (n == 0)
				})
				rows = append(rows, all[i])
			}
			e.renumber(rows)
			rename := func(from, to string) {
				db, _ := storeDB(e.srv)
				if _, err := db.Exec("UPDATE " + postgres.RegisterTable("Lots") + " SET recorder_type = '" + to + "' WHERE recorder_type = '" + from + "'"); err != nil {
					t.Fatal(err)
				}
			}
			if c.gone {
				rename("Wide", "Gone")
			}
			if err := storage.SetSequence(t.Context(), e.srv.Store, storage.SequenceMark{}); err != nil {
				t.Fatal(err)
			}
			e.call("POST", "documents/Lot/"+docs["own"]+"/unpost", nil)
			var want any
			if c.later {
				want = placeAt
			}
			if got := e.ok("GET", "repost", nil)["sequence_from"]; got != want {
				t.Errorf("%s: belgi %v, kutilgan %v", c.name, got, want)
			}
			rename("Gone", "Wide")
			e.call("POST", "documents/Wide/"+wide+"/unpost", nil)
			if id := docs["third"]; id != "" {
				e.call("POST", "documents/Lot/"+id+"/unpost", nil)
			}
			if left := e.placeRows(); len(left) > 0 {
				t.Fatalf("%s: harakatlar qoldi: %v", c.name, left)
			}
		}
	})
}

// Tasodifiy hujjatlar va raqamlar: belgi aynan navbatda keyin turgan hujjat natijasi eskirganda qöyiladi.
func TestSequence_SameMomentRandom(t *testing.T) {
	eachStore(t, placeReg, func(t *testing.T, e *repostEnv, _ bool) {
		r := rand.New(rand.NewSource(38))
		pick := func(s ...string) string { return s[r.Intn(len(s))] }
		kinds := map[string]string{}
		for range 10 {
			name, regs := "Lot", []string{"Lots"}
			if r.Intn(2) == 0 {
				name, regs = "Wide", []string{"Plain", "Lots", "Avg"}
			}
			var lines [][4]string
			for range 1 + r.Intn(4) {
				lines = append(lines, [4]string{pick(regs...), pick("receipt", "expense"), pick("a", "b", "c", "d"), pick("", "n")})
			}
			kinds[e.placeDoc(name, lines...)] = name
		}
		for _, note := range []string{"", "n"} { // izohi bor va yöq qator - turli kalit
			kinds[e.placeDoc("Wide", [4]string{"Avg", "receipt", "e", note})] = "Wide"
		}
		rows, later, extra := e.placeRows(), 0, 0
		for range 15 {
			r.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
			e.renumber(rows)
			type move struct{ table, kind, item, note string }
			moves := map[string][]move{}
			items, err := e.srv.collectRows(t.Context(), time.Time{}, nil, true, func(table string, doc [2]string, f map[string]any) {
				moves[doc[1]] = append(moves[doc[1]], move{table, fmt.Sprint(f["movement_kind"]), fmt.Sprint(f["item"]), fmt.Sprint(f["note"])})
			})
			if err != nil || len(items) != len(kinds) {
				t.Fatal(len(items), err)
			}
			for i, it := range items {
				want := map[string]bool{}
				for _, m := range moves[it.ID] {
					for _, next := range items[i+1:] {
						for _, n := range moves[next.ID] {
							same := n.table == m.table && n.item == m.item
							switch m.table {
							case postgres.RegisterTable("Avg"):
								want["Avg"] = want["Avg"] || same && n.note == m.note
							case postgres.RegisterTable("Lots"):
								want["Lots"] = want["Lots"] || same && (n.kind == "expense" || m.kind == "expense" && n.note == m.note)
							}
						}
					}
				}
				got := map[string]bool{}
				keys, err := sequence.Posted(t.Context(), e.srv.Store, e.srv.reg().Documents[it.Doc], it.ID, nil)
				if err != nil {
					t.Fatal(err)
				}
				for _, k := range keys {
					got[k.Register] = true
				}
				for _, reg := range []string{"Avg", "Lots"} {
					if want[reg] {
						later++
					}
					if got[reg] != want[reg] {
						if extra++; extra < 4 {
							t.Errorf("%s %d-örinda, %s: belgi %v, navbat böyiça %v", it.Doc, i, reg, got[reg], want[reg])
						}
					}
				}
			}
		}
		t.Logf("belgi kerak bölgan %d, farq %d", later, extra)
	})
}
