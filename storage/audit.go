package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

// Audit izi (InformationRegister `audit_trail: true`, noperiodik registr, 2026-10-02; GoBD/SOX): har UPSERT shu
// tranzaksiyada `sys_audit_log` jadvaliga yoziladi — yangi qator (INSERT: barcha maydonlar) yoki o'zgargan ustunlar
// (UPDATE: {ustun: {"old": .., "new": ..}}); o'zgarishsiz UPSERT yozilmaydi. Jadval Append-Only (`sys_` prefiksi —
// Update/DeleteWhere rad etiladi). Foydalanuvchi nomi kontekstdan (WithAuditUser). Oylik partition/BRIN va sovuq arxiv
// (S3/Parquet) QURILMAGAN — hajm oshganda alohida qaror. Trigger o'rniga ilova darajasida yozuv: ikkala backend'da
// bir xil ishlashi va foydalanuvchi nomini bilishi uchun.

// AuditTable — audit jadvali nomi.
const AuditTable = "sys_audit_log"

type auditUserKey struct{}

// WithAuditUser — audit yozuvlariga yoziladigan foydalanuvchi nomini kontekstga qo'shadi.
func WithAuditUser(ctx context.Context, user string) context.Context {
	return context.WithValue(ctx, auditUserKey{}, user)
}

// AuditUser — kontekstdagi foydalanuvchi nomi ("" — noma'lum/ochiq rejim).
func AuditUser(ctx context.Context) string {
	u, _ := ctx.Value(auditUserKey{}).(string)
	return u
}

// AuditEntry — audit jurnalidagi bitta yozuv.
type AuditEntry struct {
	ID        string
	Table     string
	PK        map[string]any
	Action    string // INSERT | UPDATE
	Diff      map[string]any
	User      string
	CreatedAt time.Time
}

// AuditQuery — jurnalni o'qish so'rovi (eng yangisi birinchi).
type AuditQuery struct {
	Table         string // bo'sh — hammasi
	Limit, Offset int
}

// AuditReader — jurnalni o'qiy oladigan Engine (ixtiyoriy interfeys; ikkala backend implement qiladi).
type AuditReader interface {
	ListAudit(ctx context.Context, q AuditQuery) ([]AuditEntry, error)
}

// AuditDiff — eski va yangi qator maydonlarini solishtiradi. old == nil — yangi qator (INSERT: {ustun: {"new": ..}}).
// skip — solishtirilmaydigan xizmat ustunlari (updated_at...). Hech narsa o'zgarmagan bo'lsa nil.
func AuditDiff(old, cur map[string]any, skip map[string]bool) map[string]any {
	keys := make([]string, 0, len(cur))
	for k := range cur {
		if !skip[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	out := map[string]any{}
	for _, k := range keys {
		nv := cur[k]
		if old == nil {
			out[k] = map[string]any{"new": nv}
			continue
		}
		if ov := old[k]; fmt.Sprint(ov) != fmt.Sprint(nv) {
			out[k] = map[string]any{"old": ov, "new": nv}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// MarshalAudit — JSON matn (kalitlar tartiblangan); time.Time RFC3339 bo'ladi.
func MarshalAudit(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}
