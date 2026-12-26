package storage

import (
	"testing"
	"time"
)

func TestLockRule_Until(t *testing.T) {
	at := func(s string) time.Time {
		d, err := time.Parse("2006-01-02 15:04", s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	for _, c := range []struct {
		rule LockRule
		now  string
		want string
	}{
		{LockRule{Kind: LockByDate, Date: "2026-02-10"}, "2026-03-20 00:00", "2026-02-10"},
		{LockRule{Kind: LockByDays, N: 1}, "2026-03-20 23:59", "2026-03-19"},
		{LockRule{Kind: LockByDays, N: 1}, "2026-03-01 00:00", "2026-02-28"},
		{LockRule{Kind: LockByDays, N: 5}, "2026-01-03 12:00", "2025-12-29"},
		{LockRule{Kind: LockByMonth}, "2026-03-01 00:00", "2026-02-28"},
		{LockRule{Kind: LockByMonth}, "2026-03-31 12:00", "2026-02-28"},
		{LockRule{Kind: LockByMonth, N: 5}, "2026-03-05 23:59", "2026-01-31"}, // muhlatning oxirgi kuni
		{LockRule{Kind: LockByMonth, N: 5}, "2026-03-06 00:00", "2026-02-28"},
		{LockRule{Kind: LockByMonth, N: 5}, "2026-01-02 12:00", "2025-11-30"},
	} {
		if err := c.rule.Validate(); err != nil {
			t.Errorf("%+v: %v", c.rule, err)
		}
		got, err := c.rule.Until(at(c.now))
		if err != nil || got.Format("2006-01-02") != c.want || got.Location() != time.UTC {
			t.Errorf("%+v, %s: %v %v, kutilgan %s", c.rule, c.now, got, err, c.want)
		}
	}
	for _, bad := range []LockRule{{}, {Kind: "week"}, {Kind: LockByDate}, {Kind: LockByDate, Date: "10.02.2026"}, {Kind: LockByDate, Date: "2026-02-10", N: 1},
		{Kind: LockByDays}, {Kind: LockByDays, N: -1}, {Kind: LockByDays, N: 367}, {Kind: LockByDays, N: 1, Date: "2026-02-10"}, {Kind: LockByMonth, N: -1}, {Kind: LockByMonth, N: 29}} {
		if bad.Validate() == nil {
			t.Errorf("%+v qabul qilindi", bad)
		}
	}
}
