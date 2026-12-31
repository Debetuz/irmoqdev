package posting

import (
	"context"
	"fmt"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// DebugRun - o'tkazish skriptini veb-otladchik bilan "quruq" bajaradi (B53, 2026-12-01).
//
// Skript Post bilan BIR XIL kontekstda ishlaydi (qoldiqlar, provodka hisoblari, konstantalar,
// so'rov tili), lekin tranzaksiya ochilmaydi, qulf olinmaydi va natija bazaga YOZILMAYDI:
// harakatlar faqat ko'rsatish uchun qaytariladi. Hujjat holati (o'tkazilgan/o'tkazilmagan)
// tekshirilmaydi - o'tkazilgan hujjat skriptini ham tekshirish mumkin. Kengaytmalar (B40)
// asos skriptdan keyin, şu sessiyaning özida bajariladi (fayl nomi - businesslogic.DebugExtensionPrefix bilan).
func DebugRun(ctx context.Context, reg *metadata.SchemaRegistry, store storage.Engine, in Input, d businesslogic.Debugger) (*businesslogic.RunResult, error) {
	if in.Document == nil || in.Document.TengoScript == "" {
		return nil, fmt.Errorf("posting: hujjatda o'tkazish skripti yo'q")
	}
	sctx, _, _, err := scriptContext(ctx, reg, store, in, map[string]interface{}{}, nil)
	if err != nil {
		return nil, err
	}
	eng := businesslogic.NewTengoEngine()
	dctx := sctx
	dctx.Debug = d
	res, err := eng.Run(reg, in.Document.TengoScript, dctx)
	if err != nil {
		return nil, err
	}
	for _, ext := range in.Document.Extensions {
		xctx := dctx
		xctx.Prior, xctx.DebugFile = res, businesslogic.DebugExtensionPrefix+ext.Name
		xres, err := eng.Run(reg, ext.TengoScript, xctx)
		if err != nil {
			return nil, fmt.Errorf("kengaytma %s: %w", ext.Name, err)
		}
		res.Movements = append(res.Movements, xres.Movements...)
		res.Entries = append(res.Entries, xres.Entries...)
		res.Records = append(res.Records, xres.Records...)
		res.Calcs = append(res.Calcs, xres.Calcs...)
	}
	return res, nil
}
