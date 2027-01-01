package storage

import (
	"context"

	"github.com/Debetuz/irmoqdev/metadata"
)

// SnapshotStore — BI nusxa jadvallari (0.30, BI-1; docs/bi.md): dataset maʼlumotining nusxasi `bi_<nom>` jadvalida.
// ReplaceSnapshot BITTA tranzaksiyada eski jadvalni öçiradi, e'lon qilingan maydonlar böyiça yangisini yaratadi
// (maydonlar özgargan bo'lsa ham) va qatorlarni yozadi: o'qiyotgan so'rov yo eski, yo yangi nusxani ko'radi.
// Ustunlar NULL qabul qiladi, taşqi kalit yo'q (nusxa maʼlumotnoma elementini öçirişga to'sqinlik qilmaydi).
//
// Tranzaksiyaning özi ham (Tx) şu interfeysni bajaradi: nusxa u bilan birga saqlanadi yoki birga bekor böladi.
type SnapshotStore interface {
	ReplaceSnapshot(ctx context.Context, table string, fields []metadata.FieldDef, rows []map[string]any) error
}

// SnapshotField — nusxa ustuni: havola uuid sifatida saqlanadi, hammasi ixtiyoriy.
func SnapshotField(f metadata.FieldDef) metadata.FieldDef {
	out := metadata.FieldDef{Name: f.Name, Type: f.Type, Length: f.Length, Precision: f.Precision, Scale: f.Scale, Values: f.Values, Optional: true}
	if out.Type == metadata.TypeRef {
		out.Type = metadata.TypeUUID
	}
	return out
}
