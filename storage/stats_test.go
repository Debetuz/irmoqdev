package storage

import "testing"

func TestAssess(t *testing.T) {
	cases := []struct {
		name string
		in   StorageStats
		want string
	}{
		{"kichik sqlite", StorageStats{Backend: "sqlite", SizeBytes: 50 << 20, MovementRows: 10_000}, AdviceOK},
		{"chegaradan past (qator)", StorageStats{Backend: "sqlite", MovementRows: SQLiteNoticeRows - 1}, AdviceOK},
		{"eslatma (qator)", StorageStats{Backend: "sqlite", MovementRows: SQLiteNoticeRows}, AdviceNotice},
		{"eslatma (hajm)", StorageStats{Backend: "sqlite", SizeBytes: SQLiteNoticeBytes}, AdviceNotice},
		{"o'tish (qator)", StorageStats{Backend: "sqlite", MovementRows: SQLiteMoveRows}, AdviceMove},
		{"o'tish (hajm)", StorageStats{Backend: "sqlite", SizeBytes: SQLiteMoveBytes}, AdviceMove},
		{"ikkalasi — kattasi", StorageStats{Backend: "sqlite", SizeBytes: SQLiteNoticeBytes, MovementRows: SQLiteMoveRows}, AdviceMove},
		{"postgres hech qachon", StorageStats{Backend: "postgres", SizeBytes: 900 << 30, MovementRows: 900_000_000}, AdviceOK},
	}
	for _, c := range cases {
		if got := Assess(c.in).Level; got != c.want {
			t.Errorf("%s: %s, %s kutilgandi", c.name, got, c.want)
		}
	}
}
