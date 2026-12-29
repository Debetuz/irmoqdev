package posting

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
)

// So'rov tili skriptda (2026-09-23, docs/query_language.md 7-bosqich):
// `query.run(src, args)` chaqiruvi shu yerda haqiqiy so'rovga ulanadi.
//
// MUHIM, ATAYLAB shunday: so'rov TRANZAKSIYADAN OLDIN (2-qadam, skript ijrosi
// paytida) bajariladi va uning kalitlari QULFLANMAYDI — natija "suratga
// olingan holat". Qoldiqni nazorat qilish uchun bu YETARLI EMAS:
// `balances.<Registr>.get(...)` ishlatiladi (u o'qigan kalitlar 4-qadamda
// qulflanadi va 5-qadamda qayta tekshiriladi — farq bo'lsa Smart Retry). Til
// faqat O'QIYDI, shuning uchun skript so'rov orqali hech narsa o'zgartira
// olmaydi. Istisno - davr yopuvçi hujjat: u öqigan davr Commit oldidan
// qayta tekşiriladi (closecheck.go).
//
// scriptQueryMaxRows — bitta chaqiruv qaytara oladigan eng ko'p qator. Skript
// o'tkazish oqimi ichida ishlaydi: minglab qator olib kelish bu yerda deyarli
// har doim xato belgisi, shuning uchun API'dagi (100 000) emas, ancha tor
// chegara — oshsa storage.ErrResultTooLarge (aniq xato, jim qirqish EMAS).
const scriptQueryMaxRows = 10000

func newScriptQuery(ctx context.Context, reg *metadata.SchemaRegistry, store storage.Engine, closing *closingReads) businesslogic.QueryRunner {
	return func(src string, args map[string]interface{}) ([]businesslogic.QueryRow, error) {
		if err := closing.first(ctx, store); err != nil {
			return nil, err
		}
		res, err := query.Run(ctx, store, reg, src, args, storage.QueryOptions{MaxRows: scriptQueryMaxRows})
		if err != nil {
			return nil, err
		}
		rows := make([]businesslogic.QueryRow, len(res.Rows))
		for i, vals := range res.Rows {
			row := make(businesslogic.QueryRow, len(res.Columns))
			for j, c := range res.Columns {
				if j >= len(vals) {
					break
				}
				v := vals[j]
				// Decimal ustun — kanonik MATN (storage/sqlgen.Decode): skriptda
				// tabiiy operatorlar ishlashi uchun Decimal'ga aylantiriladi
				// (float64 HECH QACHON, AGENTS.md qoida 1).
				if c.Type.Kind == storage.ValDecimal {
					if s, ok := v.(string); ok {
						d, derr := decimal.NewFromString(s)
						if derr != nil {
							return nil, fmt.Errorf("%q ustuni: decimal tahlil qilinmadi (%q)", c.Name, s)
						}
						v = d
					}
				}
				row[c.Name] = v
			}
			rows[i] = row
		}
		return rows, nil
	}
}
