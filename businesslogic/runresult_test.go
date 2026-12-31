package businesslogic

import (
	"reflect"
	"testing"
)

// Append RunResult'ning HAR maydonini qöşadi: yangi maydon unutilsa, kengaytma natijasi jimgina yöqoladi.
func TestRunResult_AppendTakesEveryField(t *testing.T) {
	var base, ext RunResult
	b, x := reflect.ValueOf(&base).Elem(), reflect.ValueOf(&ext).Elem()
	for i := range b.NumField() {
		b.Field(i).Set(reflect.MakeSlice(b.Field(i).Type(), 1, 1))
		x.Field(i).Set(reflect.MakeSlice(x.Field(i).Type(), 2, 2))
	}
	base.Append(&ext)
	for i := range b.NumField() {
		if n := b.Field(i).Len(); n != 3 {
			t.Errorf("%s: %d ta, kutilgan 3", b.Type().Field(i).Name, n)
		}
	}
}
