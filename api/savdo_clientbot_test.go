package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Savdo 1.4: xaridorlar Telegram boti (configs/savdo/processors/client_bot.yaml) soxta Bot API bilan - bog'lanmagan
// chatga mahsulot va narx, telefon bilan özi bog'laniş (yangi xaridor), buyurtma beriş, "Buyurtmalarim" va navbat.

func tgCallback(chat int64, data string) map[string]any {
	return map[string]any{"callback_query": map[string]any{"id": "cb" + data, "from": map[string]any{"id": chat},
		"data": data, "message": map[string]any{"chat": map[string]any{"id": chat}}}}
}

func TestSQLite_SavdoClientBot(t *testing.T) {
	fake := newTGFake(t)
	var srv *Server
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { s.TelegramAPI = fake.srv.URL; srv = s })
	base := ts.URL + "/api/v1"
	mk := func(cat string, body map[string]any) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, base+"/catalogs/"+cat, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, resp.StatusCode, got)
		}
		return got["id"].(string)
	}
	kg := mk("Units", map[string]any{"title": "kg"})
	item := mk("Items", map[string]any{"title": "Olma", "sku": "O-1", "unit": kg})
	wh := mk("Warehouses", map[string]any{"title": "Asosiy ombor"})
	_ = wh // 0.35.1: asosiy ombor konstantasi qöyilmagan - omborlar bitta bo'lsa bot şuni oladi
	if resp, b := doJSON(t, http.MethodPost, base+"/info-registers/Prices", map[string]any{"item": item, "price": "12000.00", "period": "2026-01-01T00:00:00Z"}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("narx: %v", b)
	}
	if resp, b := doJSON(t, http.MethodPut, base+"/telegram/bots/clients", map[string]any{"token": "CLIENTS"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("token: %v", b)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv.StartTelegram(ctx)

	// Bog'lanmagan: salom, telefon tugmasi, menyuda faqat mahsulotlar.
	fake.push("CLIENTS", tgMsg(601, "/start"))
	fake.waitSent(t, "601", "Ассалому алайкум")
	if m := fake.waitSent(t, "601", "телефон рақамингизни"); !strings.Contains(fmt.Sprint(m["reply_markup"]), "request_contact:true") {
		t.Fatalf("telefon tugmasi: %v", m["reply_markup"])
	}
	if m := fake.waitSent(t, "601", "Танланг"); strings.Contains(fmt.Sprint(m["reply_markup"]), "order") {
		t.Fatalf("bog'lanmaganga buyurtma tugmasi: %v", m["reply_markup"])
	}
	fake.push("CLIENTS", tgCallback(601, "products"))
	fake.waitSent(t, "601", "Olma: 12000 сўм / kg")
	// Bog'lanmagan chat buyurtmalarni ko'rmaydi.
	fake.push("CLIENTS", tgCallback(601, "my"))
	// Telefon (öz raqami) - yangi xaridor, chat bog'lanadi.
	fake.push("CLIENTS", tgContactMsg(601, 601, "998901234567"))
	fake.waitSent(t, "601", "Рўйхатдан ўтдингиз")
	_, cps := doJSONArray(t, http.MethodGet, base+"/catalogs/Counterparties", nil)
	if len(cps) != 1 || cps[0]["phone"] != "+998901234567" || cps[0]["title"] != "Vali" {
		t.Fatalf("xaridor: %v", cps)
	}
	// Buyurtma: mahsulot -> miqdor.
	fake.push("CLIENTS", tgCallback(601, "order"))
	if m := fake.waitSent(t, "601", "Маҳсулотни танланг"); !strings.Contains(fmt.Sprint(m["reply_markup"]), "o:"+item) {
		t.Fatalf("mahsulot tugmasi: %v", m["reply_markup"])
	}
	fake.push("CLIENTS", tgCallback(601, "qb:"+item))
	fake.waitSent(t, "601", "Буюртма қабул қилинди: 2 x 12000 сўм = 24000 сўм")
	_, orders := doJSONArray(t, http.MethodGet, base+"/documents/CustomerOrder", nil)
	if len(orders) != 1 || orders[0]["customer"] != cps[0]["id"] || orders[0]["posted"] == true || orders[0]["warehouse"] != wh {
		t.Fatalf("buyurtma: %v", orders)
	}
	// Buyurtmalarim: holati va navbatdagi örni.
	fake.push("CLIENTS", tgCallback(601, "my"))
	fake.waitSent(t, "601", "навбатдаги ўрни: 1")
	// Boşqa chat: boşqaning kontakti bilan bog'lanmaydi.
	fake.push("CLIENTS", tgContactMsg(602, 777, "998901234567"))
	fake.waitSent(t, "602", "ЎЗ рақамингизни")
	if _, links := doJSONArray(t, http.MethodGet, base+"/telegram/links?bot=clients", nil); len(links) != 1 {
		t.Fatalf("bog'lanişlar: %v", links)
	}
}

// 0.35.1: Telegram boti ishlovçisi menyuda yo'q (/metadata processors) va qöl bilan işga tuşirilmaydi.
func TestSQLite_SavdoClientBot_NotRunnableByHand(t *testing.T) {
	ts := testServerSQLiteSavdo(t)
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	for _, p := range meta["processors"].([]any) {
		if p.(map[string]any)["name"] == "ClientBot" {
			t.Fatal("bot ishlovçisi /metadata processors da")
		}
	}
	resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/processors/ClientBot/run", map[string]any{})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(fmt.Sprint(b["error"]), "Telegram") {
		t.Fatalf("qöl bilan işga tuşiriş: %d %v", resp.StatusCode, b)
	}
}
