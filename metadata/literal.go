package metadata

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// YAML'da matn bölib yoziladigan özgarmas qiymat maydon turiga mosligi (0.60.3). Avval xato qiymat yuklaşdan ötib,
// faqat işlatilganda çiqardi: hisobot `format` qoidasi har oçilişda, `choice_filter` esa tanlov oynasida yiqitardi.

// decimalProblem - son bölmasa sababi, aks holda "".
func decimalProblem(v string) string {
	if err := DecimalTextOK(v); err != nil {
		return err.Error()
	}
	if _, err := decimal.NewFromString(v); err != nil {
		return fmt.Sprintf("%q son emas", v)
	}
	return ""
}

func enumProblem(f FieldDef, v string) string {
	if len(f.Values) > 0 && !containsString(f.Values, v) {
		return fmt.Sprintf("%q enum qiymatlarida yo'q (%s)", v, strings.Join(f.Values, ", "))
	}
	return ""
}

// formatValueProblem - hisobot `format` qoidasining qiymati (api/reports.go ruleMatches bilan bir xil öqiladi: son
// ustunlari son kabi, qolganlari matn kabi soliştiriladi). Sana ustuni tekşirilmaydi.
func formatValueProblem(f FieldDef, v string) string {
	switch {
	case f.Type.IsNumeric():
		return decimalProblem(v)
	case f.Type == TypeBool && v != "true" && v != "false":
		return fmt.Sprintf("%q - bool ustun, qiymat true yoki false", v)
	case f.Type == TypeEnum:
		return enumProblem(f, v)
	}
	return ""
}

// choiceValueProblem - `choice_filter` dagi `value`: tanlov uni röyxat API'siga filtr qilib yuboradi (api/query.go
// parseQueryValue). Havola qiymati (element ID'si) tekşirilmaydi.
func choiceValueProblem(f FieldDef, v string) string {
	switch f.Type {
	case TypeDecimal:
		return decimalProblem(v)
	case TypeInt64:
		if _, err := strconv.ParseInt(v, 10, 64); err != nil {
			return fmt.Sprintf("%q butun son emas", v)
		}
	case TypeBool:
		if !strings.EqualFold(v, "true") && !strings.EqualFold(v, "false") {
			return fmt.Sprintf("%q - bool rekvizit, qiymat true yoki false", v)
		}
	case TypeTimestamp:
		if _, err := time.Parse(time.RFC3339, v); err != nil {
			return fmt.Sprintf("%q sana emas (masalan 2026-01-31T00:00:00Z)", v)
		}
	case TypeEnum:
		return enumProblem(f, v)
	}
	return ""
}
