package businesslogic

import (
	"strings"
	"testing"
)

// 0.34: register: contact - reply {contact_button | remove_keyboard} va telegram.link_chat faqat mijoz öz telefonini
// yuborganda (BotMessage.CanLink).

func TestRunProcessor_TelegramContact(t *testing.T) {
	reg, p := processorDocSchema(t, `if message.contact == undefined {
  reply({text: "Telefon", contact_button: "Yuborish"})
} else {
  telegram.link_chat("E1")
  reply({text: "OK", remove_keyboard: true})
}`)
	res, err := RunProcessor(reg, ProcessorContext{Processor: p, Bot: &BotMessage{Bot: "b", ChatID: "7", Fields: map[string]interface{}{"text": "/start"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Telegram) != 1 || res.Telegram[0].ContactButton != "Yuborish" || res.Telegram[0].To != "chat:7" {
		t.Fatalf("contact_button: %+v", res.Telegram)
	}
	bm := &BotMessage{Bot: "b", ChatID: "7", CanLink: true, Fields: map[string]interface{}{"contact": map[string]interface{}{"phone": "+998901112233", "own": true}}}
	res, err = RunProcessor(reg, ProcessorContext{Processor: p, Bot: bm})
	if err != nil {
		t.Fatal(err)
	}
	if bm.LinkTo != "E1" || !res.Telegram[0].RemoveKeyboard {
		t.Fatalf("link_chat: %q, %+v", bm.LinkTo, res.Telegram)
	}
	// CanLink yo'q (boşqaning kontakti yoki register yo'q) - xato.
	bm = &BotMessage{Bot: "b", ChatID: "7", Fields: map[string]interface{}{"contact": map[string]interface{}{"phone": "+1", "own": false}}}
	if _, err := RunProcessor(reg, ProcessorContext{Processor: p, Bot: bm}); err == nil || !strings.Contains(err.Error(), "link_chat") {
		t.Fatalf("CanLink'siz link_chat rad etilishi kerak: %v", err)
	}
	// Ishlovdan taşqarida (bot yo'q).
	reg2, p2 := processorDocSchema(t, `telegram.link_chat("E1")`)
	if _, err := RunProcessor(reg2, ProcessorContext{Processor: p2}); err == nil {
		t.Fatal("bot kontekstisiz link_chat rad etilishi kerak")
	}
	// contact_button bilan buttons birga - xato.
	reg3, p3 := processorDocSchema(t, `reply({text: "x", contact_button: "T", buttons: [["A", "a"]]})`)
	if _, err := RunProcessor(reg3, ProcessorContext{Processor: p3, Bot: &BotMessage{Bot: "b", ChatID: "7", Fields: map[string]interface{}{}}}); err == nil {
		t.Fatal("contact_button + buttons rad etilishi kerak")
	}
}
