package metadata

import (
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Muddat maydoni (2026-12-17, OneBase "Поле-срок с подсветкой"): sana maydonida `deadline_warn`.
// Muddatgaça qolgan vaqt şu qiymatdan kam bo'lsa maydon (formada va ro'yxat katağida) sariq, muddat
// ötgan bo'lsa qizil; hisob brauzer soati böyiça, forma oçiq turganda özi yangilanadi. Faqat interfeys:
// saqlaşga va API tekşiruviga taʼsiri yöq. Bajarilgan topşiriq (`completed`) va öçirişga belgilangan yozuv
// belgilanmaydi.
//
//	deadline_warn: 30     # daqiqa (OneBase bilan bir xil)
//	deadline_warn: 2h     # soat
//	deadline_warn: 3d     # kun (tölov yoki yetkaziş muddati)

// maxDeadlineWarn — eng katta ogohlantiriş oralığı (daqiqa): bir yil.
const maxDeadlineWarn = 366 * 24 * 60

// rawDeadline — `deadline_warn` qiymati: butun son (daqiqa) yoki "30m" / "2h" / "3d".
type rawDeadline struct {
	Set bool
	Raw string
}

// UnmarshalYAML — yaml.Unmarshaler.
func (d *rawDeadline) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode {
		return fmt.Errorf("deadline_warn: son (daqiqa) yoki \"30m\", \"2h\", \"3d\" bo'lishi kerak")
	}
	d.Set, d.Raw = true, strings.TrimSpace(n.Value)
	return nil
}

// parseDeadlineWarn — daqiqalar soni (0 - yo'q).
func parseDeadlineWarn(el errorList, path string, f FieldDef, d rawDeadline) int {
	if !d.Set {
		return 0
	}
	if f.Type != TypeTimestamp {
		el.addf(path, "%q: deadline_warn faqat sana maydoni (type: timestamp) uçun", f.Name)
		return 0
	}
	s := strings.ToLower(d.Raw)
	mult := 1
	switch {
	case strings.HasSuffix(s, "m"):
		s = strings.TrimSuffix(s, "m")
	case strings.HasSuffix(s, "h"):
		s, mult = strings.TrimSuffix(s, "h"), 60
	case strings.HasSuffix(s, "d"):
		s, mult = strings.TrimSuffix(s, "d"), 24*60
	}
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 || n*mult > maxDeadlineWarn {
		el.addf(path, "%q: deadline_warn %q - musbat son (daqiqa) yoki \"30m\", \"2h\", \"3d\" (ko'pi bilan 366d)", f.Name, d.Raw)
		return 0
	}
	return n * mult
}
