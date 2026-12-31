package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"fmt"
	"time"
)

// PostedStamp - şartga mos qatorlar izi: soni va kalitlari xeşlarining yiğindisi (tartib ahamiyatsiz). Hujjatda kalit - (id, versiya).
// Son va versiyalar yiğindisi yetmaydi: bitta hujjat bekor qilinib örniga boşqasi ötsa ikkalasi ham özgarmaydi.
type PostedStamp struct {
	Count int64
	Pairs [2]uint64
}

// Add - bitta qator.
func (s *PostedStamp) Add(id string, version int64) {
	s.add(binary.BigEndian.AppendUint64([]byte(id), uint64(version)))
}

func (s *PostedStamp) add(key []byte) {
	h := sha256.Sum256(key)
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

// StampKeyRows - versiyasi yöq jadval: kalit - tanlangan hamma ustun qiymati. Qiymatlar uzunligi bilan qöşiladi, aks holda
// ("ab", "c") va ("a", "bc") bir xil çiqardi.
func StampKeyRows(rows *sql.Rows) (st PostedStamp, err error) {
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return PostedStamp{}, err
	}
	vals, dest := make([]any, len(cols)), make([]any, len(cols))
	for i := range vals {
		dest[i] = &vals[i]
	}
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return PostedStamp{}, err
		}
		var key []byte
		for _, v := range vals {
			var s string
			switch x := v.(type) {
			case time.Time:
				s = x.UTC().Format(time.RFC3339Nano)
			case []byte:
				s = string(x)
			default:
				s = fmt.Sprint(x)
			}
			key = append(binary.BigEndian.AppendUint64(key, uint64(len(s))), s...)
		}
		st.add(key)
	}
	return st, rows.Err()
}

// PostedStamper - Engine va Tx tomoni. key berilmasa - id va versiya (`version` ustuni bor jadval).
type PostedStamper interface {
	PostedStamp(ctx context.Context, q Query, key ...string) (PostedStamp, error)
}

// CommitChecker - sozlamalar qulfi amal tugagandan keyin olinadigan tranzaksiya (TxEngine): tekşiruv öşa qulf ostida, Commit
// oldidan bajariladi. ErrTxRestart - hammasi boşidan.
type CommitChecker interface {
	BeforeCommit(check func(ctx context.Context, tx Tx) error)
}
