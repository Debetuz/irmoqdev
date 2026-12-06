package bankimport

import (
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

func TestParse1CClientBankExchange_P6(t *testing.T) {
	sample := `1CClientBankExchange
ВерсияФормата=1.03
РасчСчет=20208000987654321000
ДатаНачала=01.12.2026
ДатаКонца=02.12.2026
СекцияДокумент=Платежное поручение
Номер=45
Дата=02.12.2026
Сумма=1500000.50
ПлательщикСчет=20208000111111111111
ПлательщикИНН=123456789
Плательщик=ООО Xaridor
ПолучательСчет=20208000987654321000
ПолучательИНН=987654321
Получатель=ООО Korxona
НазначениеПлатежа=Shartnoma 12 bo'yicha to'lov
КонецДокумента
КонецФайла`

	st, err := Parse1CClientBankExchange(strings.NewReader(sample))
	if err != nil {
		t.Fatalf("Parse1CClientBankExchange: %v", err)
	}
	if st.FormatVersion != "1.03" || len(st.Documents) != 1 {
		t.Fatalf("unexpected statement: %+v", st)
	}
	doc := st.Documents[0]
	if doc.Number != "45" || doc.PayerTIN != "123456789" || !doc.Amount.Equal(decimal.RequireFromString("1500000.50")) {
		t.Fatalf("unexpected doc: %+v", doc)
	}
}

// Windows-1251 dagi fayl (1C standarti) ham o'qiladi (2026-12-06).
func TestParse1CClientBankExchange_CP1251(t *testing.T) {
	utf := "1CClientBankExchange\nКодировка=Windows\nСекцияДокумент=Платежное поручение\nНомер=7\nСумма=10.50\n" +
		"Плательщик=ООО Ёлка ўзбек\nКонецДокумента\nКонецФайла\n"
	var enc []byte
	for _, r := range utf {
		switch {
		case r < 0x80:
			enc = append(enc, byte(r))
		case r >= 0x0410 && r <= 0x044F:
			enc = append(enc, byte(r-0x0410+0xC0))
		default:
			for i, x := range cp1251High {
				if x == r {
					enc = append(enc, byte(0x80+i))
				}
			}
		}
	}
	st, err := Parse1CClientBankExchange(strings.NewReader(string(enc)))
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Documents) != 1 || st.Documents[0].PayerName != "ООО Ёлка ўзбек" || st.Documents[0].DocType != "Платежное поручение" {
		t.Fatalf("1251: %+v", st.Documents)
	}
}
