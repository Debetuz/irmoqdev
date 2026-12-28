package query

import (
	"strings"
	"testing"
)

func TestIsDML(t *testing.T) {
	for src, want := range map[string]bool{
		"UPDATE Catalog.Items SET price = 1":                         true,
		"  -- izoh\n insert INTO Catalog.Units (title) VALUES ('a')": true,
		"DELETE FROM Catalog.Units":                                  true,
		"SELECT * FROM Catalog.Items":                                false,
		"":                                                           false,
	} {
		if got := IsDML(src); got != want {
			t.Errorf("IsDML(%q) = %v", src, got)
		}
	}
}

func TestPrepareDML(t *testing.T) {
	reg := demoReg(t)
	pl, err := PrepareDML(`UPDATE Catalog.Items AS i SET price = ROUND(i.price * 1.1, 2), title = &T WHERE i.price > &Min`, reg)
	if err != nil {
		t.Fatal(err)
	}
	if pl.Kind != "UPDATE" || pl.Group != "catalog" || pl.Object != "Items" || strings.Join(pl.Columns, ",") != "price,title" {
		t.Fatalf("plan = %+v", pl)
	}
	if pl.Read == nil || len(pl.Read.Params) != 2 {
		t.Fatalf("read params = %+v", pl.Read)
	}
	pl, err = PrepareDML(`INSERT INTO Catalog.Units (title) VALUES ('kg'), (&T), (NULL)`, reg)
	if err != nil || len(pl.Values) != 3 || pl.Values[1][0].Param != "T" {
		t.Fatalf("insert values: %v %+v", err, pl)
	}
	if pl, err = PrepareDML(`DELETE FROM Document.Sale AS s WHERE s.posted = FALSE`, reg); err != nil || pl.Kind != "DELETE" || pl.Group != "document" {
		t.Fatalf("delete: %v %+v", err, pl)
	}

	for src, want := range map[string]string{
		`UPDATE Register.Stock SET quantity = 1`:              "Catalog",
		`UPDATE Catalog.Items SET id = 'x'`:                   "id",
		`UPDATE Catalog.Items SET nope = 1`:                   "nope",
		`UPDATE Catalog.Items SET price = 'abc'`:              "price",
		`UPDATE Catalog.Items SET price = 1, price = 2`:       "ikki marta",
		`INSERT INTO Document.Sale (customer) VALUES ('x')`:   "INSERT",
		`INSERT INTO Catalog.Units (title) VALUES ('a', 'b')`: "",
		`INSERT INTO Catalog.Units (title) VALUES (1 + 1)`:    "",
		`UPDATE Catalog.Items SET title = &P, price = &P`:     "&P",
		`UPDATE Catalog.Items`:                                "SET",
	} {
		_, err := PrepareDML(src, reg)
		if err == nil {
			t.Errorf("%s: xato kutilgandi", src)
			continue
		}
		if want != "" && !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v (%q kutilgandi)", src, err, want)
		}
	}
}

// Skriptning query.run sörovi hujjat tranzaksiyasi içida ham bajariladi (storage.TxEngine), u yerda READ ONLY rejimi yöq: Prepare
// yozadigan sörovni qabul qilmasligi şart.
func TestPrepare_OnlySelect(t *testing.T) {
	reg := demoReg(t)
	for _, src := range []string{
		`UPDATE Catalog.Items SET price = 1`,
		`DELETE FROM Catalog.Items`,
		`INSERT INTO Catalog.Units (title) VALUES ('kg')`,
		`SELECT i.title AS t FROM Catalog.Items AS i; DELETE FROM Catalog.Items`,
		`SELECT i.title AS t FROM Catalog.Items AS i WHERE i.id IN (DELETE FROM Catalog.Items)`,
		`SELECT pg_advisory_lock(1) AS t FROM Catalog.Items AS i`,
	} {
		if plan, err := Prepare(src, reg); err == nil {
			t.Errorf("%s: qabul qilindi: %+v", src, plan)
		}
	}
}
