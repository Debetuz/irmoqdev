package posting

import (
	"context"

	"github.com/Debetuz/irmoqdev/storage"
)

type replacedKey struct{}

// WithReplaced - şu ötkaziş oldingi tranzaksiyada TEKŞIRUVSIZ öçirilgan harakatlarni almaştiradi (ötkazilgan hujjatni
// tahrirlab qayta ötkaziş, api/doc_repost.go): registr nomi -> eski harakatlar (o'lçovlar, movement_kind, resurslar).
// `non_negative` tekşiruvi yangi minus eski taʼsirni köradi - aks holda sotilgan tovarning kirimini kamaytiriş,
// boşqa omborga köçiriş yoki qatorini öçiriş qoldiqni manfiyga tuşirar edi (2026-12-27 sinovi).
func WithReplaced(ctx context.Context, recs map[string][]storage.Record) context.Context {
	if len(recs) == 0 {
		return ctx
	}
	return context.WithValue(ctx, replacedKey{}, recs)
}

func replacedOf(ctx context.Context) map[string][]storage.Record {
	v, _ := ctx.Value(replacedKey{}).(map[string][]storage.Record)
	return v
}
