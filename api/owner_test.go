package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// B70: bo'ysunuvchi ma'lumotnoma (`owner:`).

func ownerFS(extra string) fstest.MapFS {
	return fstest.MapFS{
		"catalogs/parties.yaml":   &fstest.MapFile{Data: []byte("kind: catalog\nname: Parties\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"catalogs/contracts.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Contracts\nowner: Parties\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"documents/order.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Order\nheader:\n  - {name: customer, type: ref, ref: Catalog.Parties}\n" +
			"  - {name: contract, type: ref, ref: Catalog.Contracts, optional: true}\n" + extra)},
	}
}

func TestOwnerMetadata(t *testing.T) {
	reg, err := metadata.LoadFS(ownerFS(""), ".")
	if err != nil {
		t.Fatal(err)
	}
	c := reg.Catalogs["Contracts"]
	if c.Owner != "Parties" || c.Attributes[0].Name != "owner" || c.Attributes[0].RefTarget != "Catalog.Parties" || c.Attributes[0].Optional {
		t.Fatalf("egasi rekviziti: %+v", c.Attributes[0])
	}
	cf := reg.Documents["Order"].HeaderFields[1].ChoiceFilter
	if len(cf) != 1 || cf[0].Field != "owner" || cf[0].EqualsField != "customer" || !cf[0].Required {
		t.Fatalf("avtomatik tanlov sharti: %+v", cf)
	}
	// Egasiga ikki havola - avtomatik shart qo'yilmaydi.
	reg, err = metadata.LoadFS(ownerFS("  - {name: payer, type: ref, ref: Catalog.Parties}\n"), ".")
	if err != nil {
		t.Fatal(err)
	}
	if cf := reg.Documents["Order"].HeaderFields[1].ChoiceFilter; len(cf) != 0 {
		t.Fatalf("ikki manba - shart bo'lmasligi kerak: %+v", cf)
	}
	for yml, want := range map[string]string{
		"kind: catalog\nname: Self\nowner: Self\nattributes:\n  - {name: title, type: string, length: 9}\n":   "o'ziga",
		"kind: catalog\nname: Bad\nowner: Parties\nattributes:\n  - {name: owner, type: string, length: 9}\n": "band",
		"kind: catalog\nname: Lost\nowner: Nope\nattributes:\n  - {name: title, type: string, length: 9}\n":   "Nope",
	} {
		fs := ownerFS("")
		fs["catalogs/x.yaml"] = &fstest.MapFile{Data: []byte(yml)}
		if _, err := metadata.LoadFS(fs, "."); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", want, err)
		}
	}
}

func TestSQLite_OwnerCatalog(t *testing.T) {
	reg, err := metadata.LoadFS(ownerFS(""), ".")
	if err != nil {
		t.Fatal(err)
	}
	runOwnerCatalog(t, testServerSQLiteReg(t, reg, nil, nil))
}

func TestIntegration_OwnerCatalog(t *testing.T) {
	reg, err := metadata.LoadFS(ownerFS(""), ".")
	if err != nil {
		t.Fatal(err)
	}
	runOwnerCatalog(t, testServerPostgresReg(t, reg, nil, nil))
}

func runOwnerCatalog(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/catalogs/"
	mk := func(cat string, body map[string]any) string {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, base+cat, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, resp.StatusCode, b)
		}
		return b["id"].(string)
	}
	a, b := mk("Parties", map[string]any{"title": "A"}), mk("Parties", map[string]any{"title": "B"})
	mk("Contracts", map[string]any{"owner": a, "title": "A-1"})
	mk("Contracts", map[string]any{"owner": a, "title": "A-2"})
	mk("Contracts", map[string]any{"owner": b, "title": "B-1"})
	if resp, body := doJSON(t, http.MethodPost, base+"Contracts", map[string]any{"title": "egasiz"}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("egasiz shartnoma: %d %v", resp.StatusCode, body)
	}
	if resp, body := doJSON(t, http.MethodPost, base+"Contracts", map[string]any{"owner": "01a23190-0000-7000-8000-000000000099", "title": "x"}); resp.StatusCode != http.StatusBadRequest || body["code"] != "bad_reference" {
		t.Fatalf("yo'q ega: %d %v", resp.StatusCode, body)
	}
	_, list := doJSONArray(t, http.MethodGet, base+"Contracts?owner="+a, nil)
	if len(list) != 2 {
		t.Fatalf("A shartnomalari: %v", list)
	}
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if !strings.Contains(jsonText(meta["catalogs"]), "Parties") {
		t.Fatal("metadata")
	}
	found := false
	for _, c := range meta["catalogs"].([]any) {
		if m := c.(map[string]any); m["name"] == "Contracts" && m["owner"] == "Parties" {
			found = true
		}
	}
	if !found {
		t.Fatal("/metadata da owner yo'q")
	}
}
