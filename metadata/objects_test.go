package metadata

import (
	"reflect"
	"testing"
)

// SchemaRegistry'dagi har obyekt turi ObjectGroups'da bor: yangi tur qöşilsa `irmoq check` va `irmoq mcp` ham köradi.
func TestObjectGroups_Complete(t *testing.T) {
	typ := reflect.TypeOf(SchemaRegistry{})
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if f.Name == "Help" || !(f.Type.Kind() == reflect.Map || f.Name == "Constants") {
			continue
		}
		reg := &SchemaRegistry{}
		v := reflect.ValueOf(reg).Elem().Field(i)
		if f.Type.Kind() == reflect.Map {
			v.Set(reflect.MakeMap(f.Type))
			v.SetMapIndex(reflect.ValueOf("Zz"), reflect.Zero(f.Type.Elem()))
		} else {
			reg.Constants = []ConstantDef{{Field: FieldDef{Name: "Zz"}}}
		}
		g := reg.ObjectGroups()
		if len(g) != 1 || len(g[0].Names) != 1 || g[0].Names[0] != "Zz" || g[0].Kind == "" || g[0].Prefix == "" {
			t.Errorf("SchemaRegistry.%s ObjectGroups'da yöq: %+v", f.Name, g)
		}
	}
	seen := map[string]bool{}
	for _, g := range objectGroupDefs {
		if seen[g.kind] || seen[g.prefix] {
			t.Errorf("takroriy nom: %s %s", g.kind, g.prefix)
		}
		seen[g.kind], seen[g.prefix] = true, true
	}
}
