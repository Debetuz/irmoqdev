package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
)

// PostedStamp - şartga mos qatorlarning (id, versiya) juftlari izi: soni va juftlar xeşlarining yiğindisi (tartib ahamiyatsiz).
// Son va versiyalar yiğindisi yetmaydi: bitta hujjat bekor qilinib örniga boşqasi ötsa ikkalasi ham özgarmaydi.
type PostedStamp struct {
	Count int64
	Pairs [2]uint64
}

// Add - bitta qator.
func (s *PostedStamp) Add(id string, version int64) {
	h := sha256.Sum256(binary.BigEndian.AppendUint64([]byte(id), uint64(version)))
	s.Count++
	s.Pairs[0] += binary.BigEndian.Uint64(h[:8])
	s.Pairs[1] += binary.BigEndian.Uint64(h[8:16])
}

// StampRows - (id, version) qatorlarini oxirigaça öqiydi va yopadi.
func StampRows(rows *sql.Rows) (st PostedStamp, err error) {
	defer rows.Close()
	for rows.Next() {
		var id string
		var version int64
		if err := rows.Scan(&id, &version); err != nil {
			return PostedStamp{}, err
		}
		st.Add(id, version)
	}
	return st, rows.Err()
}

// PostedStamper - Engine va Tx tomoni (`version` ustuni bor jadval uçun).
type PostedStamper interface {
	PostedStamp(ctx context.Context, q Query) (PostedStamp, error)
}

// CommitChecker - sozlamalar qulfi amal tugagandan keyin olinadigan tranzaksiya (TxEngine): tekşiruv öşa qulf ostida, Commit
// oldidan bajariladi. ErrTxRestart - hammasi boşidan.
type CommitChecker interface {
	BeforeCommit(check func(ctx context.Context, tx Tx) error)
}
