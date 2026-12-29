package storage

import "context"

// PostedStamp - şartga mos qatorlar soni va versiyalari yiğindisi. Ötkazilgan hujjatlar uçun: ötkaziş, bekor qiliş va tahrir
// uni doim özgartiradi, çünki versiya faqat osadi.
type PostedStamp struct{ Count, Versions int64 }

// PostedStamper - Engine va Tx tomoni (`version` ustuni bor jadval uçun).
type PostedStamper interface {
	PostedStamp(ctx context.Context, q Query) (PostedStamp, error)
}

// CommitChecker - sozlamalar qulfi amal tugagandan keyin olinadigan tranzaksiya (TxEngine): tekşiruv öşa qulf ostida, Commit
// oldidan bajariladi. ErrTxRestart - hammasi boşidan.
type CommitChecker interface {
	BeforeCommit(check func(ctx context.Context, tx Tx) error)
}
