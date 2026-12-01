package autobackup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRunner_NowRotateStart(t *testing.T) {
	dir := t.TempDir()
	n := 0
	r := &Runner{Dir: dir, Prefix: "app-", Ext: ".db", Every: 50 * time.Millisecond, KeepLast: 2,
		Do: func(ctx context.Context, d string, now time.Time) (string, error) {
			n++
			p := filepath.Join(d, "app-"+now.Format("150405.000000000")+".db")
			if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
				return "", err
			}
			// mtime farqli bo'lsin
			_ = os.Chtimes(p, now.Add(time.Duration(n)*time.Second), now.Add(time.Duration(n)*time.Second))
			return p, nil
		}}
	for i := 0; i < 3; i++ {
		if _, err := r.Now(context.Background()); err != nil {
			t.Fatalf("Now: %v", err)
		}
	}
	st, err := r.Status()
	if err != nil || len(st.Files) != 2 || st.LastError != "" || st.LastFile == "" {
		t.Fatalf("holat: %+v %v", st, err)
	}
	// Begona fayllarga tegilmaydi.
	_ = os.WriteFile(filepath.Join(dir, "other.txt"), []byte("y"), 0o644)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r.Start(ctx, 10*time.Millisecond) // eng yangi fayl kelajakda (mtime +3s) — kutadi
	time.Sleep(100 * time.Millisecond)
	if n != 3 {
		t.Errorf("muddati kelmagan zaxira bajarildi: %d", n)
	}
	if _, err := os.Stat(filepath.Join(dir, "other.txt")); err != nil {
		t.Errorf("begona fayl o'chdi")
	}
}
