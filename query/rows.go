package query

import (
	"slices"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Qatorlar jadvali parametr sifatida (O101): `FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS r`. 1C'da jadval parametri
// avval `ПОМЕСТИТЬ` bilan vaqtinçalik jadvalga yoziladi, bu yerda u töğridan-töğri manba. Ustun turi sörov MATNIDA aytiladi:
// qiymatlarsiz tekşiriladi (irmoq check, muharrir), havola ustunidan nuqta bilan ötiladi, qiymat turi har qatorda solişturiladi.

// maxSQLName - PostgreSQL uzunroq nomni jim kesadi, ikki ustun bitta bölib qolişi mumkin. Sxemadagi nomlarni metadata çeklaydi.
const maxSQLName = 63

// addRows - jadval parametri manbasi.
func (r *resolver) addRows(x *RowsSource) (storage.PlanSource, *srcEntry, error) {
	cols := make([]column, len(x.Cols))
	pcols := make([]storage.PlanColumn, len(x.Cols))
	for i, c := range x.Cols {
		if len(c.Name) > maxSQLName {
			return nil, nil, errAt(c.Position(), "&%s: ustun nomi juda uzun (%d bayt, çegara %d)", x.Param, len(c.Name), maxSQLName)
		}
		for _, prev := range x.Cols[:i] {
			if strings.EqualFold(prev.Name, c.Name) {
				return nil, nil, errAt(c.Position(), "&%s: %q ustuni takrorlandi", x.Param, c.Name)
			}
		}
		t, err := r.rowsType(x.Param, c)
		if err != nil {
			return nil, nil, err
		}
		cols[i] = column{name: c.Name, t: t}
		pcols[i] = storage.PlanColumn{Name: c.Name, Type: t.ColType, Ref: refTargetOf(t)}
	}
	info := r.params[x.Param]
	switch {
	case info == nil:
		r.params[x.Param] = &paramInfo{t: storage.ColType{Kind: storage.ValRows}, known: true, pos: x.P, rows: pcols}
		r.paramOrder = append(r.paramOrder, x.Param)
	case info.rows == nil:
		return nil, nil, errAt(x.P, "&%s parametri şu sörovda bitta qiymat sifatida ham işlatilgan - jadvalga boşqa nom bering", x.Param)
	case !slices.EqualFunc(info.rows, pcols, func(a, b storage.PlanColumn) bool {
		return strings.EqualFold(a.Name, b.Name) && a.Type == b.Type && a.Ref == b.Ref
	}):
		return nil, nil, errAt(x.P, "&%s jadvali sörovda bir neçta joyda bölsa, ustunlari ham hamma joyda bir xil yoziladi", x.Param)
	}
	return &storage.PlanRows{Alias: x.Alias, Param: x.Param, Columns: pcols}, newEntry(x.Alias, "&"+x.Param, cols), nil
}

// rowsType - ustun turi: sxemadagi oddiy tur nomlari (metadata.ParseDataType) yoki obyekt yöli - unga havola.
func (r *resolver) rowsType(param string, c RowsCol) (typ, error) {
	what := "&" + param + ": " + c.Name
	bad := func() error {
		return errAt(c.Position(), "%s: %q turi yöq (bori: string, int, decimal(15,3), bool, timestamp, uuid yoki havola - Catalog.X, Document.X, Chart.X)", what, strings.Join(c.Type, "."))
	}
	if len(c.Type) == 1 {
		dt, _ := metadata.ParseDataType(c.Type[0])
		if dt == metadata.TypeDecimal {
			if !c.HasPrec {
				return typ{}, errAt(c.Position(), "%s: decimal aniqligi bilan yoziladi, masalan decimal(15,3)", what)
			}
			if err := checkPrec(c.Position(), what, c.P, c.S); err != nil {
				return typ{}, err
			}
			return decimalType(c.P, c.S), nil
		}
		switch dt {
		case metadata.TypeString, metadata.TypeInt64, metadata.TypeBool, metadata.TypeTimestamp, metadata.TypeUUID:
			return fieldTyp(metadata.FieldDef{Type: dt}), nil
		}
		return typ{}, bad()
	}
	if len(c.Type) != 2 {
		return typ{}, bad()
	}
	for _, k := range []struct {
		names []string
		kind  string
		known map[string]string
	}{
		{[]string{"catalog"}, "catalog", r.idx.catalogs},
		{[]string{"document"}, "document", r.idx.documents},
		{[]string{"chart", "chartofaccounts"}, "chart", r.idx.charts}, // sörov manbasi va YAML'dagi `ref:` yozuvi
	} {
		if !slices.Contains(k.names, strings.ToLower(c.Type[0])) {
			continue
		}
		name, ok := k.known[strings.ToLower(c.Type[1])]
		if !ok {
			return typ{}, errAt(c.Position(), "%s: %s topilmadi (mavjud: %s)", what, strings.Join(c.Type, "."), sortedValues(k.known))
		}
		return refTyp(k.kind, name), nil
	}
	return typ{}, bad()
}
