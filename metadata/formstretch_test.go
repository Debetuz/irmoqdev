package metadata

import (
	"strings"
	"testing"
)

// stretch (2026-12-20, forma dizayni 2-bosqiç; 1C "Растягивать по горизонтали"): faqat gorizontal guruh içidagi maydonda.
func TestFormLayout_Stretch(t *testing.T) {
	reg, err := LoadFS(viewFS(`  layout:
    - group: head
      direction: horizontal
      items:
        - {field: kind}
        - {field: client, stretch: true}
    - {field: amount}
`), ".")
	if err != nil {
		t.Fatal(err)
	}
	head := reg.Documents["Pay"].Form.Layout[0]
	if head.Items[0].Stretch || !head.Items[1].Stretch {
		t.Fatalf("stretch: %+v", head.Items)
	}
	cases := map[string]string{
		"  layout:\n    - {field: client, stretch: true}\n":                                                                                                          "stretch faqat gorizontal guruh",
		"  layout:\n    - group: g\n      items:\n        - {field: client, stretch: true}\n":                                                                        "stretch faqat gorizontal guruh",
		"  layout:\n    - group: g\n      direction: horizontal\n      stretch: true\n      items: []\n":                                                             "faqat field'da",
		"  layout:\n    - group: h\n      direction: horizontal\n      items:\n        - group: v\n          items:\n            - {field: client, stretch: true}\n": "stretch faqat gorizontal guruh",
	}
	for form, want := range cases {
		if _, err := LoadFS(viewFS(form), "."); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q kutilgan:\n%s\nolingan: %v", want, form, err)
		}
	}
}
