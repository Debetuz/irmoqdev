package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func helpObjectKeys(body map[string]any) map[string]bool {
	out := map[string]bool{}
	list, _ := body["objects"].([]any)
	for _, it := range list {
		out[it.(map[string]any)["key"].(string)] = true
	}
	return out
}

// TestHelp_Savdo - Savdo konfiguratsiyasidagi qo'llanma: ro'yxat, til tanlash, rol bo'yicha filtr.
func TestHelp_Savdo(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { s.AuthPath = authPath })
	base := ts.URL + "/api/v1"

	// Ochiq rejim - hamma narsa ko'rinadi (ogohlantirishlar ham).
	code, list := rbacCall(t, "GET", base+"/help", "", nil)
	if code != http.StatusOK {
		t.Fatalf("help: %d %v", code, list)
	}
	if langs, _ := list["index"].([]any); len(langs) != 4 {
		t.Errorf("index tillari: %v", list["index"])
	}
	keys := helpObjectKeys(list)
	for _, k := range []string{"catalogs/Items", "documents/Purchase", "documents/Sale"} {
		if !keys[k] {
			t.Errorf("%s ro'yxatda yo'q: %v", k, keys)
		}
	}
	if w, ok := list["warnings"].([]any); !ok || len(w) != 0 {
		t.Errorf("Savdo yordamida ogohlantirish bo'lmasligi kerak: %v", list["warnings"])
	}

	code, idx := rbacCall(t, "GET", base+"/help/index?lang=uz-Latn", "", nil)
	if code != http.StatusOK || idx["lang"] != "uz-Latn" || !strings.Contains(idx["text"].(string), "qöllanma") {
		t.Fatalf("index uz-Latn: %d %v", code, idx)
	}
	if _, idx := rbacCall(t, "GET", base+"/help/index?lang=de", "", nil); idx["lang"] != "en" {
		t.Errorf("noma'lum til en ga tushishi kerak: %v", idx["lang"])
	}
	code, sale := rbacCall(t, "GET", base+"/help/documents/sale?lang=ru", "", nil)
	if code != http.StatusOK || sale["key"] != "documents/Sale" || !strings.Contains(sale["text"].(string), "FIFO") {
		t.Fatalf("documents/sale: %d %v", code, sale)
	}
	for _, p := range []string{"/help/documents/Nope", "/help/widgets/Sale", "/help/documents/Transfer"} {
		if code, b := rbacCall(t, "GET", base+p, "", nil); code != http.StatusNotFound || b["code"] != "not_found" {
			t.Errorf("%s: 404 kutilgan, olingan %d %v", p, code, b)
		}
	}

	// Rollar: omborchi faqat o'zi ko'radigan obyektlar yordamini oladi.
	const pw = "correct-horse-1"
	if code, b := rbacCall(t, "POST", base+"/users", "", map[string]any{"name": "boss", "password": pw}); code != http.StatusCreated {
		t.Fatalf("admin: %d %v", code, b)
	}
	admin := rbacLogin(t, ts.URL, "boss", pw)
	if code, b := rbacCall(t, "POST", base+"/users", admin, map[string]any{"name": "keeper", "password": pw, "roles": []string{"Storekeeper"}}); code != http.StatusCreated {
		t.Fatalf("keeper: %d %v", code, b)
	}
	keeper := rbacLogin(t, ts.URL, "keeper", pw)
	if code, _ := rbacCall(t, "GET", base+"/help", "", nil); code != http.StatusUnauthorized {
		t.Errorf("auth yoqilgach tokensiz: %d", code)
	}
	_, list = rbacCall(t, "GET", base+"/help", keeper, nil)
	keys = helpObjectKeys(list)
	if !keys["catalogs/Items"] || !keys["documents/Purchase"] || keys["documents/Sale"] {
		t.Errorf("omborchi ro'yxati: %v", keys)
	}
	if _, ok := list["warnings"]; ok {
		t.Errorf("ogohlantirishlar faqat administratorga: %v", list["warnings"])
	}
	if code, _ := rbacCall(t, "GET", base+"/help/documents/Sale", keeper, nil); code != http.StatusNotFound {
		t.Errorf("ruxsatsiz obyekt yordami: %d", code)
	}
	if code, _ := rbacCall(t, "GET", base+"/help/index", keeper, nil); code != http.StatusOK {
		t.Errorf("umumiy qo'llanma hammaga ochiq: %d", code)
	}
	_, meta := rbacCall(t, "GET", base+"/metadata", keeper, nil)
	if meta["help_index"] != true {
		t.Errorf("metadata help_index: %v", meta["help_index"])
	}
	mk := map[string]bool{}
	for _, k := range meta["help"].([]any) {
		mk[k.(string)] = true
	}
	if !mk["documents/Purchase"] || mk["documents/Sale"] {
		t.Errorf("metadata help: %v", mk)
	}
	if _, list := rbacCall(t, "GET", base+"/help", admin, nil); !helpObjectKeys(list)["documents/Sale"] {
		t.Errorf("admin hammasini ko'radi")
	}
}

// TestConfigurator_Help - yordam matnlarini Konfiguratorda yozish, o'chirish va ▶ dan keyin ko'rish.
func TestConfigurator_Help(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	base := ts.URL + "/api/v1"

	code, got := rbacCall(t, "GET", base+"/configurator/help?key=documents/sale", "", nil)
	if code != http.StatusOK || got["key"] != "documents/Sale" || len(got["texts"].(map[string]any)) != 0 {
		t.Fatalf("GET: %d %v", code, got)
	}
	code, put := rbacCall(t, "PUT", base+"/configurator/help?key=documents/Sale", "", map[string]any{
		"texts": map[string]string{"ru": "# Продажа", "en": "", "uz-Latn": "# Sotuv\n"},
	})
	if code != http.StatusOK {
		t.Fatalf("PUT: %d %v", code, put)
	}
	data, err := os.ReadFile(filepath.Join(dir, "help", "documents", "Sale.ru.md"))
	if err != nil || string(data) != "# Продажа\n" {
		t.Fatalf("fayl: %q %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "help", "documents", "Sale.en.md")); !os.IsNotExist(err) {
		t.Errorf("bo'sh matn fayl yaratmasligi kerak: %v", err)
	}
	_, got = rbacCall(t, "GET", base+"/configurator/help?key=documents/Sale", "", nil)
	if texts := got["texts"].(map[string]any); texts["ru"] != "# Продажа\n" || texts["uz-Latn"] != "# Sotuv\n" {
		t.Errorf("GET keyin: %v", texts)
	}
	if code, b := rbacCall(t, "PUT", base+"/configurator/help?key=index", "", map[string]any{"texts": map[string]string{"en": "# Guide"}}); code != http.StatusOK {
		t.Fatalf("index PUT: %d %v", code, b)
	}

	// ▶ dan keyin dasturda ko'rinadi.
	if code, b := rbacCall(t, "POST", base+"/configurator/reload", "", map[string]any{}); code != http.StatusOK {
		t.Fatalf("reload: %d %v", code, b)
	}
	if code, b := rbacCall(t, "GET", base+"/help/documents/Sale?lang=ru", "", nil); code != http.StatusOK || b["text"] != "# Продажа\n" {
		t.Fatalf("reload keyin: %d %v", code, b)
	}
	if code, b := rbacCall(t, "GET", base+"/help/index", "", nil); code != http.StatusOK || b["lang"] != "en" {
		t.Fatalf("index reload keyin: %d %v", code, b)
	}

	// Bo'sh matn faylni o'chiradi.
	if code, b := rbacCall(t, "PUT", base+"/configurator/help?key=documents/Sale", "", map[string]any{"texts": map[string]string{"ru": " "}}); code != http.StatusOK {
		t.Fatalf("o'chirish: %d %v", code, b)
	}
	if _, err := os.Stat(filepath.Join(dir, "help", "documents", "Sale.ru.md")); !os.IsNotExist(err) {
		t.Errorf("fayl o'chirilishi kerak: %v", err)
	}

	for _, c := range []struct {
		key  string
		body map[string]any
	}{
		{"documents/Nope", map[string]any{"texts": map[string]string{"ru": "x"}}},
		{"widgets/Sale", map[string]any{"texts": map[string]string{"ru": "x"}}},
		{"Sale", map[string]any{"texts": map[string]string{"ru": "x"}}},
		{"documents/Sale", map[string]any{"texts": map[string]string{"../x": "x"}}},
		{"documents/Sale", map[string]any{"texts": map[string]string{"ru": strings.Repeat("a", 256<<10+1)}}},
	} {
		if code, b := rbacCall(t, "PUT", base+"/configurator/help?key="+c.key, "", c.body); code != http.StatusBadRequest {
			t.Errorf("%s %v: 400 kutilgan, olingan %d %v", c.key, c.body["texts"], code, b)
		}
	}
}
