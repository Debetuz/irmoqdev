package bankimport

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shopspring/decimal"
)

// BankDocument — P6 (2026-12-02): `1CClientBankExchange` ko'chirmasidan o'qilgan bitta to'lov hujjati.
type BankDocument struct {
	DocType         string          `json:"doc_type"`
	Number          string          `json:"number"`
	Date            time.Time       `json:"date"`
	Amount          decimal.Decimal `json:"amount"`
	PayerAccount    string          `json:"payer_account"`
	PayerTIN        string          `json:"payer_tin"`
	PayerName       string          `json:"payer_name"`
	ReceiverAccount string          `json:"receiver_account"`
	ReceiverTIN     string          `json:"receiver_tin"`
	ReceiverName    string          `json:"receiver_name"`
	Purpose         string          `json:"purpose"`
}

// Statement — bank ko'chirmasi (sarlavha + to'lov hujjatlari).
type Statement struct {
	FormatVersion string         `json:"format_version"`
	Account       string         `json:"account"`
	DateStart     string         `json:"date_start"`
	DateEnd       string         `json:"date_end"`
	Documents     []BankDocument `json:"documents"`
}

// Parse1CClientBankExchange — 1C standart `1CClientBankExchange` matnli bank ko'chirmasini o'qiydi.
// Fayl UTF-8 yoki Windows-1251 (1C standarti "Кодировка=Windows") bo'lishi mumkin: UTF-8 bo'lmasa 1251 deb
// o'qiladi (2026-12-06, ko'rib chiqishda: bank fayllari odatda 1251 da keladi).
func Parse1CClientBankExchange(r io.Reader) (*Statement, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("bankimport: o'qishda xato: %w", err)
	}
	if !utf8.Valid(data) {
		data = decodeCP1251(data)
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	st := &Statement{}
	var cur *BankDocument
	headerSeen := false

	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\xef\xbb\xbf"))
		if line == "" {
			continue
		}
		if line == "1CClientBankExchange" {
			headerSeen = true
			continue
		}
		if line == "КонецФайла" {
			break
		}
		if line == "КонецДокумента" {
			if cur != nil {
				st.Documents = append(st.Documents, *cur)
				cur = nil
			}
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)

		if k == "СекцияДокумент" {
			cur = &BankDocument{DocType: v}
			continue
		}
		if cur == nil {
			switch k {
			case "ВерсияФормата":
				st.FormatVersion = v
			case "РасчСчет":
				st.Account = v
			case "ДатаНачала":
				st.DateStart = v
			case "ДатаКонца":
				st.DateEnd = v
			}
			continue
		}

		switch k {
		case "Номер":
			cur.Number = v
		case "Дата":
			if t, err := time.Parse("02.01.2006", v); err == nil {
				cur.Date = t.UTC()
			}
		case "Сумма":
			if d, err := decimal.NewFromString(strings.ReplaceAll(v, ",", ".")); err == nil {
				cur.Amount = d
			} else {
				return nil, fmt.Errorf("bankimport: noto'g'ri summa %q: %w", v, err)
			}
		case "ПлательщикСчет":
			cur.PayerAccount = v
		case "ПлательщикИНН":
			cur.PayerTIN = v
		case "Плательщик", "Плательщик1":
			if cur.PayerName == "" {
				cur.PayerName = v
			}
		case "ПолучательСчет":
			cur.ReceiverAccount = v
		case "ПолучательИНН":
			cur.ReceiverTIN = v
		case "Получатель", "Получатель1":
			if cur.ReceiverName == "" {
				cur.ReceiverName = v
			}
		case "НазначениеПлатежа":
			cur.Purpose = v
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("bankimport: o'qishda xato: %w", err)
	}
	if !headerSeen {
		return nil, fmt.Errorf("bankimport: 1CClientBankExchange sarlavhasi topilmadi")
	}
	return st, nil
}

// cp1251High - Windows-1251 ning 0x80..0xBF baytlari (0xC0..0xFF - U+0410..U+044F, ketma-ket).
var cp1251High = [64]rune{
	0x0402, 0x0403, 0x201A, 0x0453, 0x201E, 0x2026, 0x2020, 0x2021, 0x20AC, 0x2030, 0x0409, 0x2039, 0x040A, 0x040C, 0x040B, 0x040F,
	0x0452, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, 0xFFFD, 0x2122, 0x0459, 0x203A, 0x045A, 0x045C, 0x045B, 0x045F,
	0x00A0, 0x040E, 0x045E, 0x0408, 0x00A4, 0x0490, 0x00A6, 0x00A7, 0x0401, 0x00A9, 0x0404, 0x00AB, 0x00AC, 0x00AD, 0x00AE, 0x0407,
	0x00B0, 0x00B1, 0x0406, 0x0456, 0x0491, 0x00B5, 0x00B6, 0x00B7, 0x0451, 0x2116, 0x0454, 0x00BB, 0x0458, 0x0405, 0x0455, 0x0457,
}

func decodeCP1251(b []byte) []byte {
	var out bytes.Buffer
	out.Grow(len(b) * 2)
	for _, c := range b {
		switch {
		case c < 0x80:
			out.WriteByte(c)
		case c < 0xC0:
			out.WriteRune(cp1251High[c-0x80])
		default:
			out.WriteRune(rune(0x0410 + int(c) - 0xC0))
		}
	}
	return out.Bytes()
}
