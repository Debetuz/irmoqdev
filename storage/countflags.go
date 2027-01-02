package storage

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// FlagCounter - bitta sörovda bir neça sanoq (O173): har tuzilma bool ustunlarning kerakli qiymatlari. Alohida Count'lar har safar
// butun jadvalni qaytadan öqirdi, ular orasida yozilgan hujjat esa ikki marta sanalişi yoki tuşib qolişi mumkin edi.
type FlagCounter interface {
	// CountFlags - q.Where şartiga mos qatorlardan sets[i] ga mos kelganlari soni. Limit/Offset/OrderBy eʼtiborga olinmaydi.
	CountFlags(ctx context.Context, q Query, sets ...map[string]bool) ([]int64, error)
}

var flagColumn = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// CountFlagsSQL - SELECT röyxati: "COUNT(*) FILTER (WHERE deleted = 0 AND posted = 1), ...". yes va no - dialektdagi qiymat matni.
func CountFlagsSQL(yes, no string, sets []map[string]bool) (string, error) {
	out := make([]string, len(sets))
	for i, set := range sets {
		var conds []string
		for _, col := range slices.Sorted(maps.Keys(set)) {
			if !flagColumn.MatchString(col) {
				return "", fmt.Errorf("CountFlags: ustun nomi notöğri: %q", col)
			}
			v := no
			if set[col] {
				v = yes
			}
			conds = append(conds, col+" = "+v)
		}
		if len(conds) == 0 {
			return "", fmt.Errorf("CountFlags: %d-tuzilma böş", i+1)
		}
		out[i] = "COUNT(*) FILTER (WHERE " + strings.Join(conds, " AND ") + ")"
	}
	if len(out) == 0 {
		return "", fmt.Errorf("CountFlags: tuzilma berilmagan")
	}
	return strings.Join(out, ", "), nil
}
