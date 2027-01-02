package businesslogic

import (
	"context"
	"fmt"

	"github.com/d5/tengo/v2"
	"github.com/d5/tengo/v2/stdlib"

	"github.com/Debetuz/irmoqdev/metadata"
)

// MigrationCallbacks — P9 konfiguratsiya ma'lumot migratsiyasi (1C "обработчики обновления")
// uchun saqlash qatlami taqdim etadigan amallar. Hammasi bitta tranzaksiya ichida ishlaydi.
type MigrationCallbacks struct {
	// FillNull — faqat `column IS NULL` bo'lgan qatorlarga `value` yozadi (boshqa UPDATE taqiqlangan).
	FillNull func(target, column string, value interface{}) (int64, error)
	// EnsureCatalog — ma'lumotnomada `matchField = matchVal` bo'lgan yozuvni topadi yoki yaratib UUID qaytaradi.
	EnsureCatalog func(catalog, matchField string, matchVal interface{}, attrs map[string]interface{}) (string, error)
	// EnsureConstant - konstantaning amaldagi qiymati; böş bölsa va value berilgan bölsa yozadi (nil - faqat öqiş).
	EnsureConstant func(name string, value interface{}) (interface{}, error)
	// Lang - dastur standart tili (-lang; böş - "ru"): boşlanğiç yozuvlar nomi uçun (migrate.lang).
	Lang string
}

// newMigrationScript - migratsiya muhiti: standart modullar bor, umumiy yordamçilar va sxema modullari yöq (bajariş va
// `irmoq check` uçun bitta).
func newMigrationScript(src string) *script {
	s := &script{Script: tengo.NewScript([]byte(src))}
	mm := tengo.NewModuleMap()
	addTengoModules(mm, stdlib.AllModuleNames()...)
	mm.AddBuiltinModule(safeModule, safeModuleAttrs)
	s.SetImports(mm)
	return s
}

// RunMigration — `app.yaml` dagi `migrations:` skriptini Tengo VM'da ishga tushiradi.
func RunMigration(ctx context.Context, reg *metadata.SchemaRegistry, source string, cb MigrationCallbacks) error {
	script := newMigrationScript(safeSource(source))

	var rejectedErr error
	_ = script.Add("decimal", &tengo.UserFunction{
		Name: "decimal",
		Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, tengo.ErrWrongNumArguments
			}
			v, ok, err := decimalOperand(args[0])
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, tengo.ErrInvalidArgumentType{Name: "value", Expected: "string/int/decimal", Found: args[0].TypeName()}
			}
			return &Decimal{Value: v}, nil
		},
	})
	_ = script.Add("reject", &tengo.UserFunction{
		Name: "reject",
		Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, tengo.ErrWrongNumArguments
			}
			s, langs, err := messageText("reject", args[0])
			if err != nil {
				return nil, err
			}
			rejectedErr = &RejectError{Message: s, langs: langs}
			return nil, rejectedErr
		},
	})

	lang := cb.Lang
	if lang == "" {
		lang = "ru"
	}
	migMap := &tengo.ImmutableMap{
		Value: map[string]tengo.Object{
			"lang": &tengo.String{Value: lang},
			"fill_null": &tengo.UserFunction{
				Name: "fill_null",
				Value: func(args ...tengo.Object) (tengo.Object, error) {
					if len(args) != 3 {
						return nil, tengo.ErrWrongNumArguments
					}
					if cb.FillNull == nil {
						return nil, fmt.Errorf("migrate.fill_null callback berilmagan")
					}
					target, ok := tengo.ToString(args[0])
					if !ok {
						return nil, tengo.ErrInvalidArgumentType{Name: "target", Expected: "string", Found: args[0].TypeName()}
					}
					col, ok := tengo.ToString(args[1])
					if !ok {
						return nil, tengo.ErrInvalidArgumentType{Name: "column", Expected: "string", Found: args[1].TypeName()}
					}
					val := tengo.ToInterface(args[2])
					n, err := cb.FillNull(target, col, val)
					if err != nil {
						return nil, err
					}
					return &tengo.Int{Value: n}, nil
				},
			},
			// ensure_constant(nom[, qiymat]) - qiymati; böş bölsa berilgan qiymat yoziladi. Hali ham böş - undefined.
			"ensure_constant": &tengo.UserFunction{
				Name: "ensure_constant",
				Value: func(args ...tengo.Object) (tengo.Object, error) {
					if len(args) < 1 || len(args) > 2 {
						return nil, tengo.ErrWrongNumArguments
					}
					if cb.EnsureConstant == nil {
						return nil, fmt.Errorf("migrate.ensure_constant callback berilmagan")
					}
					name, ok := tengo.ToString(args[0])
					if !ok {
						return nil, tengo.ErrInvalidArgumentType{Name: "name", Expected: "string", Found: args[0].TypeName()}
					}
					var val interface{}
					if len(args) == 2 {
						val = tengo.ToInterface(args[1])
					}
					got, err := cb.EnsureConstant(name, val)
					if err != nil {
						return nil, err
					}
					if got == nil {
						return tengo.UndefinedValue, nil
					}
					return &tengo.String{Value: fmt.Sprint(got)}, nil
				},
			},
			"ensure_catalog": &tengo.UserFunction{
				Name: "ensure_catalog",
				Value: func(args ...tengo.Object) (tengo.Object, error) {
					if len(args) < 3 || len(args) > 4 {
						return nil, tengo.ErrWrongNumArguments
					}
					if cb.EnsureCatalog == nil {
						return nil, fmt.Errorf("migrate.ensure_catalog callback berilmagan")
					}
					cat, ok := tengo.ToString(args[0])
					if !ok {
						return nil, tengo.ErrInvalidArgumentType{Name: "catalog", Expected: "string", Found: args[0].TypeName()}
					}
					mf, ok := tengo.ToString(args[1])
					if !ok {
						return nil, tengo.ErrInvalidArgumentType{Name: "match_field", Expected: "string", Found: args[1].TypeName()}
					}
					mv := tengo.ToInterface(args[2])
					var attrs map[string]interface{}
					if len(args) == 4 {
						raw := tengo.ToInterface(args[3])
						if m, ok := raw.(map[string]interface{}); ok {
							attrs = m
						}
					}
					id, err := cb.EnsureCatalog(cat, mf, mv, attrs)
					if err != nil {
						return nil, err
					}
					return &tengo.String{Value: id}, nil
				},
			},
		},
	}
	_ = script.Add("migrate", migMap)
	_ = reg // kelajakda query/sxema tekshiruvi uchun

	compiled, err := compileScript(script.Script, source)
	if err != nil {
		err = originalColumns(err, safeEdits(source, nil))
		return fmt.Errorf("businesslogic: migratsiya skripti kompilyatsiya xatosi: %w", err)
	}
	if err := compiled.RunContext(ctx); err != nil {
		if rejectedErr != nil {
			return rejectedErr
		}
		return fmt.Errorf("businesslogic: migratsiya skripti ijrosida xato: %w", ExplainScriptError(originalColumns(err, safeEdits(source, nil)), source, nil))
	}
	return nil
}
