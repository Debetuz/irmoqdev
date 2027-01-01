package storage

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Obyekt tarixi (2026-12-01; 1C "История изменений"): kim, qachon hujjat yoki ma'lumotnoma elementini
// yaratdi, tahrirladi, o'tkazdi, bekor qildi, o'chirishga belgiladi. `irmoq_events` jadvalida (kerak
// bo'lganda yaratiladi, sxema DDL'iga kirmaydi). Faqat qo'shiladi — o'zgartirilmaydi va o'chirilmaydi.
// Ixtiyoriy interfeys: haqiqiy backend'lar tatbiq qiladi.

// ObjectEvent — tarixdagi bitta yozuv.
type ObjectEvent struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`   // catalog | document
	Object   string    `json:"object"` // obyekt turi nomi (masalan Sale)
	ObjectID string    `json:"object_id"`
	Action   string    `json:"action"` // create | update | post | unpost | mark | unmark | state | state_off | file_add | file_delete | ...
	User     string    `json:"user"`
	At       time.Time `json:"at"`
	Detail   string    `json:"detail,omitempty"`
	// Scope (0.61) - hodisa paytida yozuvning qator doirasi (row_access) maydonlari: tarix şu böyiça körsatiladi, joriy yozuv
	// böyiça emas. nil - nomaʼlum (eski hodisa yoki obyektga qator qoidasi yöq). API javobiga çiqmaydi.
	Scope map[string]any `json:"-"`
}

// ScopeText - Scope bazadagi körinişi; nomaʼlum bölsa "".
func (ev ObjectEvent) ScopeText() string {
	if ev.Scope == nil {
		return ""
	}
	b, err := json.Marshal(ev.Scope)
	if err != nil {
		return ""
	}
	return string(b)
}

// SetScopeText - bazadagi matndan; öqib bölmasa nomaʼlum bölib qoladi (tafsilot yopiladi).
func (ev *ObjectEvent) SetScopeText(s string) {
	ev.Scope = nil
	if s != "" && json.Unmarshal([]byte(s), &ev.Scope) != nil {
		ev.Scope = nil
	}
}

// EventLog — obyekt tarixi ombori.
type EventLog interface {
	AppendEvent(ctx context.Context, ev ObjectEvent) error
	// ListEvents — bitta obyekt tarixi, eng yangisi birinchi (limit <= 0 — 200).
	ListEvents(ctx context.Context, kind, object, objectID string, limit int) ([]ObjectEvent, error)
}

// EventPreparer - jadval oçiq tranzaksiyadan OLDIN yaratiladi (AGENTS 86).
type EventPreparer interface {
	EnsureEvents(ctx context.Context) error
}

// EventTx - storage.Tx tomoni: hodisa obyektni özgartirgan tranzaksiyaning özida yoziladi, şunda yo ikkalasi bor, yo heç biri.
// Avval u amaldan keyin, alohida tranzaksiyada yozilardi: xatosi jurnalda bitta ogohlantiriş bölib, hodisa yöqolardi.
type EventTx interface {
	AppendEvent(ctx context.Context, ev ObjectEvent) error
}

// ObjectAction - obyekt ustida bajarilgan amal: uni yozayotgan kod Commit'dan oldin LogAction ga beradi.
type ObjectAction struct {
	Kind, Object, ID string
	Action, Detail   string
	Row              map[string]any // maydonlarning amaldan keyingi holati (hodisa hududi)
}

// TrackedEvent - çaqiruvçi kutayotgan hodisa: kim, qaysi obyekt ustida, qaysi amal. Yozadigan kod uni WithEvent orqali oladi.
// Amal nomi aniqlaşadi: "mark" kutilganda "unmark", "state" kutilganda "state_off" ham şu hodisa.
type TrackedEvent struct {
	ObjectEvent                                         // ObjectID böş - hali yaratilmagan
	ScopeOf     func(row map[string]any) map[string]any // qator -> hodisa hududi (ObjectEvent.Scope)
	Logged      *ObjectEvent                            // oxirgi yozilgani; nil - obyekt özgarmagan
}

type trackedEventKey struct{}

// WithEvent - ctx bilan bajarilgan amal ev ni öz tranzaksiyasida yozadi.
func WithEvent(ctx context.Context, ev *TrackedEvent) context.Context {
	return context.WithValue(ctx, trackedEventKey{}, ev)
}

func (e *TrackedEvent) matches(a ObjectAction) bool {
	if e.Kind != a.Kind || e.ObjectID != "" && !strings.EqualFold(e.ObjectID, a.ID) || e.ObjectID == "" && !strings.EqualFold(e.Object, a.Object) {
		return false
	}
	return a.Action == e.Action || e.Action == "mark" && a.Action == "unmark" || e.Action == "state" && a.Action == "state_off"
}

// LogAction - kutilgan hodisani (WithEvent) tx da yozadi; kutilmagan yoki boşqa amal bölsa heç narsa qilmaydi: masalan
// ötkazişdan oldin taşqi tizim natijasini yozgan tahrir "post" hodisasi emas. Amal qaytadan boşlansa hodisa ham qayta
// yoziladi - oldingisi bekor qilingan tranzaksiyada qolgan.
func LogAction(ctx context.Context, tx Tx, a ObjectAction) error {
	want, ok := ctx.Value(trackedEventKey{}).(*TrackedEvent)
	if !ok || !want.matches(a) {
		return nil
	}
	ev := want.ObjectEvent
	ev.ObjectID, ev.Action = cmp.Or(ev.ObjectID, a.ID), a.Action
	ev.Detail = cmp.Or(ev.Detail, a.Detail)
	if ev.Scope == nil && want.ScopeOf != nil {
		ev.Scope = want.ScopeOf(a.Row)
	}
	if et, ok := tx.(EventTx); ok { // test soxtalarida tarix yöq
		if err := et.AppendEvent(ctx, ev); err != nil {
			return fmt.Errorf("obyekt tarixi yozilmadi: %w", err)
		}
	}
	want.Logged = &ev
	return nil
}

// EventsLister — barcha tarix yozuvlari (transfer: SQLite -> PostgreSQL ko'chirishda).
type EventsLister interface {
	AllEvents(ctx context.Context) ([]ObjectEvent, error)
}

// StateMark — hujjatning oxirgi bosqich o'zgarishi (B71): qachon va marshrutdan tashqarimi.
type StateMark struct {
	At       time.Time
	OffRoute bool
}

// StateMarksReader — hujjat turi bo'yicha har hujjatning oxirgi bosqich o'zgarishi ("qayerda qotib qoldi" hisoboti).
type StateMarksReader interface {
	LatestStateMarks(ctx context.Context, object string) (map[string]StateMark, error)
}
