package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Ötkaziş huquqlari (0.59): `post` hammasini beradi, `post_only` - faqat ötkazişning özi.

func postRoleFS(docs string) fstest.MapFS {
	return fstest.MapFS{
		"documents/sale.yaml": {Data: []byte("kind: document\nname: Sale\nheader:\n  - {name: note, type: string, length: 20}\n")},
		"roles/r.yaml":        {Data: []byte("kind: role\nname: R\npermissions:\n  documents:\n" + docs)},
	}
}

func TestRole_PostActions(t *testing.T) {
	all := []string{ActionPost, ActionUnpost, ActionEditPosted, ActionBackdate}
	for docs, want := range map[string]string{
		"    Sale: [read, write, post]\n":                    "post unpost edit_posted backdate",
		"    Sale: [read, write, post_only]\n":               "post",
		"    Sale: [read, write, post_only, backdate]\n":     "post backdate",
		"    Sale: [read, unpost]\n":                         "unpost",
		"    Sale: [read, write]\n":                          "",
		"    \"*\": [read, post]\n":                          "post unpost edit_posted backdate",
		"    \"*\": [read, post_only]\n    Sale: [unpost]\n": "post unpost",
	} {
		reg, err := LoadFS(postRoleFS(docs), ".")
		if err != nil {
			t.Fatalf("%s: %v", docs, err)
		}
		var got []string
		for _, a := range all {
			if reg.Roles["R"].Can(PermDocuments, "Sale", a) {
				got = append(got, a)
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %v, kutilgan %q", docs, got, want)
		}
	}
}

// Hamma narsani beradigan `post` yonida ayrimini yoziş hech narsani çeklamaydi - jim qolmasdan aytiladi.
func TestRole_PostConflict(t *testing.T) {
	for docs, want := range map[string]string{
		"    Sale: [read, write, post, unpost]\n":                "post_only",
		"    Sale: [read, write, post, post_only]\n":             "post_only",
		"    Sale: [read, backdate, post]\n":                     "post_only",
		"    \"*\": [read, post]\n    Sale: [read, post_only]\n": `"*"`,
	} {
		_, err := LoadFS(postRoleFS(docs), ".")
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "Role.R") {
			t.Errorf("%s: %v", docs, err)
		}
	}
}

func TestRole_PostGrants(t *testing.T) {
	reg, err := LoadFS(postRoleFS("    Sale: [read, write, post]\n"), ".")
	if err != nil {
		t.Fatal(err)
	}
	g, _ := reg.Roles["R"].Grants()
	if got := strings.Join(g[PermDocuments]["Sale"], " "); got != "read write post" {
		t.Errorf("Konfigurator fayldagi amallarni körişi kerak: %q", got)
	}
}
