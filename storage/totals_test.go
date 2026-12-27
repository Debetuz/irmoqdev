package storage

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// Jamlanma deltasi HAR QATOR bo'yicha ustun shkalasigacha yumaloqlangan qiymatdan
// hisoblanadi (2026-12-19): baza qatorni aynan shunday saqlaydi. Yig'indini
// yumaloqlash (eski xulq) shkaladan ortiq kasrli qiymatlarda jamlanmani
// harakatlardan ajratib yuborardi, Unpost esa buni qoplamasdi.

func TestMovementDeltas_RoundsEachRowToScale(t *testing.T) {
	rd := decimal.RequireFromString
	spec := TotalsSpec{Register: "Stock", Dimensions: []string{"item"}, Resources: []TotalsResource{
		{Name: "amount", Decimal: true, Scale: 2}, {Name: "pieces"},
	}}
	at := time.Date(2026, 9, 10, 8, 0, 0, 0, time.UTC)
	row := func(kind, amount string) Record {
		return Record{Fields: map[string]any{"item": "a", "period": at, "movement_kind": kind, "amount": amount, "pieces": int64(1)}}
	}
	cases := []struct {
		name string
		recs []Record
		want string // kutilgan amount deltasi (sign = +1)
	}{
		{"ikki kirim 0.004: har biri 0.00 bo'lib saqlanadi", []Record{row("receipt", "0.004"), row("receipt", "0.004")}, "0"},
		{"chiqim 0.005: 0.01 bo'lib saqlanadi", []Record{row("expense", "0.005")}, "-0.01"},
		{"storno kirim -0.005: -0.01 bo'lib saqlanadi", []Record{row("receipt", "-0.005")}, "-0.01"},
		{"uch kirim 3.33333: har biri 3.33", []Record{row("receipt", "3.33333"), row("receipt", "3.33333"), row("receipt", "3.33333")}, "9.99"},
		{"shkalaga sig'adigan qiymat o'zgarmaydi", []Record{row("receipt", "12.50"), row("expense", "2.25")}, "10.25"},
	}
	for _, c := range cases {
		got, err := MovementDeltas(spec, c.recs, +1)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(got) != 1 || got[0].Count != int64(len(c.recs)) {
			t.Fatalf("%s: kutilmagan deltalar: %+v", c.name, got)
		}
		if !got[0].Res[0].Equal(rd(c.want)) {
			t.Errorf("%s: amount deltasi %s, kutilgan %s", c.name, got[0].Res[0], c.want)
		}
		// Unpost: manfiy delta bazadagi (yumaloqlangan) qatorlardan olinadi va
		// yozishdagi deltani TO'LIQ qoplashi shart.
		stored := make([]Record, len(c.recs))
		for i, r := range c.recs {
			f := make(map[string]any, len(r.Fields))
			for k, v := range r.Fields {
				f[k] = v
			}
			f["amount"] = rd(r.Fields["amount"].(string)).StringFixed(2)
			stored[i] = Record{Fields: f}
		}
		back, err := MovementDeltas(spec, stored, -1)
		if err != nil {
			t.Fatalf("%s: o'chirish deltasi: %v", c.name, err)
		}
		if len(back) != 1 || got[0].Count+back[0].Count != 0 {
			t.Fatalf("%s: kutilmagan o'chirish deltalari: %+v", c.name, back)
		}
		for i := range spec.Resources {
			if rest := got[0].Res[i].Add(back[0].Res[i]); !rest.IsZero() {
				t.Errorf("%s: %s: yozish + o'chirish deltasi nol emas: %s", c.name, spec.Resources[i].Name, rest)
			}
		}
	}
}

// Har provodka ikki yarim beradi; debet tomonda subconto har xil (uch qator),
// kredit tomonda bitta qator bo'lsa ham ikkala tomon yig'indisi teng bo'lishi shart.
func TestLedgerDeltas_RoundsEachRowToScale(t *testing.T) {
	rd := decimal.RequireFromString
	spec := LedgerTotalsSpec{Ledger: "Journal", Resources: []TotalsResource{{Name: "amount", Decimal: true, Scale: 2}}}
	at := time.Date(2026, 9, 10, 8, 0, 0, 0, time.UTC)
	entry := func(cp string) Record {
		return Record{Fields: map[string]any{
			"period": at, "debit_account": "recv", "credit_account": "income",
			"subconto_dt": `{"Counterparties":"` + cp + `"}`, "subconto_ct": `{}`, "amount": "3.33333",
		}}
	}
	deltas, err := LedgerDeltas(spec, []Record{entry("A"), entry("B"), entry("C")}, +1)
	if err != nil {
		t.Fatal(err)
	}
	var dt, ct decimal.Decimal
	for _, d := range deltas {
		dt, ct = dt.Add(d.Dt[0]), ct.Add(d.Ct[0])
	}
	if !dt.Equal(rd("9.99")) || !ct.Equal(rd("9.99")) {
		t.Errorf("debet aylanma %s, kredit aylanma %s; ikkalasi 9.99 bo'lishi kerak (har qator 3.33 bo'lib saqlanadi)", dt, ct)
	}
}
