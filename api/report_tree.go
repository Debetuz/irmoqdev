package api

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
)

// reportTree - manbali hisobotda oraliq jamilar (O126): ikki va undan köp guruhlaş maydoni bölsa, oxirgisidan boşqa har biri daraja
// böladi. Natija - sörovdagi TOTALS daraxtining özi, şuning uçun ekran, CSV va Excel uni bir xil çizadi. Har tugun jamisi öz
// qatorlaridan qayta hisoblanadi (reportTotals): nisbat ham, qoldiq ham bolalarniki qöşilib çiqmaydi.
//
// rows - buildReportResult tartibidagi qatorlar, hidden - öçiq opsiya yaşirgan ustunlar: ular daraja bölmaydi (hamma qatorda
// qiymati bir xil). Daraja yoki jamlanma ustuni bölmasa - nil.
func reportTree(rep *metadata.ReportDef, rows []map[string]any, recs []storage.Record, dims []string, hidden map[string]bool) (*placedTotals, error) {
	var levels []string
	for _, g := range rep.GroupBy {
		if !hidden[g] {
			levels = append(levels, g)
		}
	}
	if len(levels) < 2 || len(rows) == 0 {
		return nil, nil
	}
	levels = levels[:len(levels)-1]

	tr := &query.TotalsResult{Levels: levels, Root: &query.TotalsNode{Level: "OVERALL"}}
	var fields []metadata.FieldDef
	cols := rep.EffectiveColumns()
	for i, c := range cols {
		f, _ := rep.Field(c)
		pc := reportPlanColumn(rep, f)
		tr.Columns = append(tr.Columns, pc)
		if slices.Contains(rep.Totals, c) || slices.ContainsFunc(rep.Calculated, func(x metadata.ReportCalc) bool { return x.Name == c }) {
			f.Synonyms = nil // sarlavha ustunniki (placeTotals kabi)
			fields = append(fields, f)
			tr.Totals = append(tr.Totals, pc)
			tr.Source = append(tr.Source, i)
		}
	}
	if len(fields) == 0 {
		return nil, nil
	}

	recsOf := map[string][]storage.Record{} // qoldiq manba qatorlaridan olinadi
	if edgeTotals(rep) {
		for _, r := range recs {
			k := reportGroupKey(rep, r.Fields)
			recsOf[k] = append(recsOf[k], r)
		}
	}
	type group struct {
		node   *query.TotalsNode
		idx    []int // qatorlarining örni
		totals map[string]any
		kids   []*group
		byKey  map[string]*group
	}
	root := &group{node: tr.Root, byKey: map[string]*group{}}
	for ri, row := range rows {
		g := root
		g.idx = append(g.idx, ri)
		for _, l := range levels {
			k := fmt.Sprint(row[l])
			if row[l] == nil {
				k = "\x00"
			}
			kid := g.byKey[k]
			if kid == nil {
				kid = &group{node: &query.TotalsNode{Level: l, Key: row[l]}, byKey: map[string]*group{}}
				g.byKey[k] = kid
				g.kids = append(g.kids, kid)
			}
			g = kid
			g.idx = append(g.idx, ri)
		}
	}
	var fill func(g *group) error
	fill = func(g *group) error {
		var own []map[string]any
		var src []storage.Record
		for _, ri := range g.idx {
			own = append(own, rows[ri])
			if len(recsOf) > 0 {
				src = append(src, recsOf[reportGroupKey(rep, rows[ri])]...)
			}
		}
		var err error
		if g.totals, err = reportTotals(rep, own, src, dims); err != nil {
			return err
		}
		for _, f := range fields {
			g.node.Totals = append(g.node.Totals, g.totals[f.Name])
		}
		for _, k := range g.kids {
			if err := fill(k); err != nil {
				return err
			}
		}
		var cmpErr error
		slices.SortStableFunc(g.kids, func(a, b *group) int {
			for _, s := range rep.Sort { // guruhlar öz jamisi yoki nomi böyiça; içkaridagi maydon - birinçi uçraş tartibida
				x, y := a.totals[s.Field], b.totals[s.Field]
				if s.Field == a.node.Level {
					x, y = a.node.Key, b.node.Key
				} else if _, ok := a.totals[s.Field]; !ok {
					continue
				}
				f, _ := rep.Field(s.Field)
				c, err := compareReportValues(f, x, y)
				if err != nil && cmpErr == nil {
					cmpErr = err
				}
				if s.Desc {
					c = -c
				}
				if c != 0 {
					return c
				}
			}
			return 0
		})
		if cmpErr != nil {
			return cmpErr
		}
		for i, k := range g.kids {
			k.node.First = i // içida yo guruhlar, yo qatorlar bor: aralaşmaydi, tartib yetarli
			g.node.Children = append(g.node.Children, k.node)
		}
		if len(g.kids) == 0 {
			for _, ri := range g.idx {
				vals := make([]any, len(cols))
				for i, c := range cols {
					vals[i] = rows[ri][c]
				}
				g.node.Rows, g.node.RowIdx = append(g.node.Rows, vals), append(g.node.RowIdx, ri)
			}
		}
		return nil
	}
	if err := fill(root); err != nil {
		return nil, err
	}

	groups := make([]metadata.FieldDef, len(levels))
	for i, l := range levels {
		groups[i], _ = rep.Field(l)
		if rep.GroupBucket[l] != "" {
			groups[i].Type = metadata.TypeString
		}
	}
	return &placedTotals{TotalsResult: tr, Fields: fieldsJSON(fields), Groups: fieldsJSON(groups)}, nil
}

// reportTotals - qatorlar töplamining jamisi (umumiy yoki bitta guruhniki): yiğindi, qoldiqlar - çetki davrlardan, hisoblanadigan
// körsatkiçlar - şu yiğindilardan.
func reportTotals(rep *metadata.ReportDef, rows []map[string]any, recs []storage.Record, dims []string) (map[string]any, error) {
	totals, err := sumReport(rep, rows)
	if err != nil {
		return nil, err
	}
	if err := overrideEdgeTotals(rep, recs, dims, totals); err != nil {
		return nil, err
	}
	if len(rep.Calculated) > 0 {
		applyReportCalcs(rep, totals)
	}
	return totals, nil
}

// reportGroupKey - yozuv yoki tayyor qator qaysi guruhniki.
func reportGroupKey(rep *metadata.ReportDef, fields map[string]any) string {
	var b strings.Builder
	for _, g := range rep.GroupBy {
		fmt.Fprintf(&b, "%v\x00", groupValue(rep, g, fields[g]))
	}
	return b.String()
}

// reportPlanColumn - daraxt ustuni: sörovli hisobotniki kabi turi bilan.
func reportPlanColumn(rep *metadata.ReportDef, f metadata.FieldDef) storage.PlanColumn {
	out := storage.PlanColumn{Name: f.Name, Type: storage.ColType{Kind: storage.ValString}}
	if rep.GroupBucket[f.Name] != "" {
		return out // davr matni: "2026-09"
	}
	switch f.Type {
	case metadata.TypeInt64:
		out.Type.Kind = storage.ValInt
	case metadata.TypeDecimal:
		out.Type = storage.ColType{Kind: storage.ValDecimal, Precision: f.Precision, Scale: f.Scale}
	case metadata.TypeBool:
		out.Type.Kind = storage.ValBool
	case metadata.TypeTimestamp:
		out.Type.Kind = storage.ValTimestamp
	case metadata.TypeRef, metadata.TypeUUID:
		out.Type.Kind, out.Ref = storage.ValUUID, f.RefTarget
	}
	return out
}

// edgeTotals - jamlanadigan qoldiq ustuni bormi (bölmasa manba qatorlari daraja sayin qayta köçirilmaydi).
func edgeTotals(rep *metadata.ReportDef) bool {
	return rep.SourceKind == "register_turnover" && rep.Balances && slices.ContainsFunc(rep.Totals, func(n string) bool {
		return strings.HasSuffix(n, "_opening") || strings.HasSuffix(n, "_closing")
	})
}

// overrideEdgeTotals - `<res>_opening` va `<res>_closing` jamisi davrlar yiğindisi EMAS: har ölçov birikmasi (dims) uçun boşlanğiç
// qoldiq uning birinçi davridan, oxirgisi sönggi davridan olinadi, keyin birikmalar qöşiladi. Umumiy birinçi davr yetmaydi:
// harakati keyinroq boşlangan tovarning boşlanğiç qoldiği tuşib qolardi, guruh jamilari esa umumiyga teng çiqmasdi.
func overrideEdgeTotals(rep *metadata.ReportDef, recs []storage.Record, dims []string, totals map[string]any) error {
	if !edgeTotals(rep) || len(recs) == 0 {
		return nil
	}
	first, last := map[string]storage.Record{}, map[string]storage.Record{}
	period := func(r storage.Record) string { p, _ := r.Fields["period"].(string); return p }
	for _, r := range recs {
		var b strings.Builder
		for _, d := range dims {
			fmt.Fprintf(&b, "%v\x00", r.Fields[d])
		}
		k := b.String()
		if f, ok := first[k]; !ok || period(r) < period(f) {
			first[k] = r
		}
		if l, ok := last[k]; !ok || period(r) > period(l) {
			last[k] = r
		}
	}
	for _, name := range rep.Totals {
		edge := first
		switch {
		case strings.HasSuffix(name, "_opening"):
		case strings.HasSuffix(name, "_closing"):
			edge = last
		default:
			continue
		}
		f, _ := rep.Field(name)
		sum := decimal.Zero
		for _, r := range edge {
			d, err := toDecimal(r.Fields[name])
			if err != nil {
				return fmt.Errorf("report %q: %q: %w", rep.Name, name, err)
			}
			sum = sum.Add(d)
		}
		if f.Type == metadata.TypeInt64 {
			totals[name] = sum.IntPart()
		} else {
			totals[name] = sum.StringFixed(int32(f.Scale))
		}
	}
	return nil
}
