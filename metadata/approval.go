package metadata

import (
	"fmt"
	"strings"
)

// Kelishuv (согласование, 2026-12-07): hujjat YAML'ida
//
//	approval:
//	  require_for_post: true            # kelishilmagan hujjat o'tkazilmaydi
//	  steps:
//	    - {name: head, role: Manager, synonyms: {ru: "Руководитель"}}
//	    - {name: finance, role: Accountant, when: [{field: total, gte: 1000000}]}
//
// Qadamlar KETMA-KET: joriy qadamni shu roldagi foydalanuvchi (yoki administrator) kelishadi yoki rad etadi.
// `when` - qadam qachon kerak (sarlavha maydonlari bo'yicha, forma shartlari bilan bir xil sintaksis); shart
// bajarilmasa qadam o'tkazib yuboriladi. Holat bazada (irmoq_settings, har hujjat uchun), tarix irmoq_events'da;
// kelişuv yuborilgan mazmunga beriladi: hujjat özgarsa bekor bo'ladi (qayta yuborish kerak). Qarang api/approval.go.

// ApprovalDef — hujjat kelishuvi.
type ApprovalDef struct {
	RequireForPost bool
	Steps          []ApprovalStep
}

// ApprovalStep — bitta qadam.
type ApprovalStep struct {
	Name     string
	Synonyms LocalizedString
	Role     string
	When     []FieldCondition
}

type rawApproval struct {
	RequireForPost bool              `yaml:"require_for_post"`
	Steps          []rawApprovalStep `yaml:"steps"`
}

type rawApprovalStep struct {
	Name     string              `yaml:"name"`
	Synonyms map[string]string   `yaml:"synonyms"`
	Role     string              `yaml:"role"`
	When     []rawFieldCondition `yaml:"when"`
}

func parseApproval(el errorList, doc string, ra *rawApproval) *ApprovalDef {
	if ra == nil {
		return nil
	}
	a := &ApprovalDef{RequireForPost: ra.RequireForPost}
	if len(ra.Steps) == 0 {
		el.addf("approval.steps", "Document.%s: approval: kamida bitta qadam kerak", doc)
	}
	seen := map[string]bool{}
	for i, rs := range ra.Steps {
		p := fmt.Sprintf("approval.steps[%d]", i)
		if !identRe.MatchString(rs.Name) || len(rs.Name) > maxIdentLen {
			el.addf(p+".name", "Document.%s: qadam nomi %q identifikator bo'lishi kerak", doc, rs.Name)
		}
		if seen[strings.ToLower(rs.Name)] {
			el.addf(p+".name", "Document.%s: qadam %q takrorlangan", doc, rs.Name)
		}
		seen[strings.ToLower(rs.Name)] = true
		if rs.Role == "" {
			el.addf(p+".role", "Document.%s: qadam %q uchun role majburiy", doc, rs.Name)
		}
		a.Steps = append(a.Steps, ApprovalStep{
			Name: rs.Name, Role: rs.Role,
			Synonyms: parseSynonyms(el, p+".synonyms", "approval "+rs.Name, rs.Synonyms),
			When:     parseConditions(el, p+".when", rs.When),
		})
	}
	return a
}

// linkApprovals — rollar sxemada bo'lishi, shart maydonlari sarlavhada bo'lishi.
func linkApprovals(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.Documents) {
		d := reg.Documents[name]
		if d.Approval == nil {
			continue
		}
		fel := el.withFile(fileOf["Document."+name])
		for i, st := range d.Approval.Steps {
			p := fmt.Sprintf("approval.steps[%d]", i)
			if st.Role != "" && !strings.EqualFold(st.Role, AdminRole) {
				if _, ok := reg.Roles[st.Role]; !ok {
					fel.addf(p+".role", "Document.%s: approval: %q roli sxemada yo'q", name, st.Role)
				}
			}
			for j, c := range st.When {
				var f *FieldDef
				for k := range d.HeaderFields {
					if strings.EqualFold(d.HeaderFields[k].Name, c.Field) {
						f = &d.HeaderFields[k]
					}
				}
				if f == nil {
					fel.addf(fmt.Sprintf("%s.when[%d].field", p, j), "Document.%s: approval: %q sarlavha maydoni emas", name, c.Field)
					continue
				}
				if msg := condFieldProblem(*f, c); msg != "" {
					fel.addf(fmt.Sprintf("%s.when[%d]", p, j), "Document.%s: approval: %s", name, msg)
				}
			}
		}
	}
}
