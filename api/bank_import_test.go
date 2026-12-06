package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestSQLite_BankImport_P6(t *testing.T) {
	ts := testServerSQLiteKorxona(t)
	body := `1CClientBankExchange
ВерсияФормата=1.03
РасчСчет=20208000987654321000
СекцияДокумент=Платежное поручение
Номер=77
Дата=02.12.2026
Сумма=950000.00
ПлательщикИНН=123456789
Плательщик=Mijoz MChJ
ПолучательИНН=987654321
Получатель=Korxona MChJ
НазначениеПлатежа=Hisob-faktura bo'yicha to'lov
КонецДокумента
КонецФайла`

	resp, err := http.Post(ts.URL+"/api/v1/import/bank-statement", "text/plain", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var got struct {
		Documents []struct {
			Number   string `json:"number"`
			Amount   string `json:"amount"`
			PayerTIN string `json:"payer_tin"`
		} `json:"documents"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(got.Documents) != 1 || got.Documents[0].Number != "77" || got.Documents[0].Amount != "950000" {
		t.Fatalf("unexpected documents: %+v", got.Documents)
	}
}
