package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Ketma-ketlik belgisi (0.59): sana (SettingSequenceFrom) va buzilgan guruhlar (SettingSequenceKeys). Guruh - registr va uning
// `sequence_by` ölçovlari qiymati, masalan bitta ombor. Sana hamişa birinçi: oy yopiş faqat unga qaraydi. Guruhlar nomaʼlum
// bölsa (eski belgi, ikkala yozuv bir-biriga mos emas) butun baza buzilgan deb olinadi - ortiqça qayta ötkaziş faqat vaqt
// oladi, tuşib qolgan guruh esa eskirgan tannarx bilan jimgina qolardi.

// SettingSequenceKeys - buzilgan guruhlar, JSON sequenceKeys. Faqat SettingSequenceFrom bilan birga yoziladi.
const SettingSequenceKeys = "sequence_keys"

// SequenceKey - ketma-ketlikning bitta guruhi: From dan boşlab eskirgan.
type SequenceKey struct {
	// Register - registr nomi ("InfoRegister.X" - maʼlumot registri); böş - hamma narsa.
	Register string `json:"register"`
	// Dims - `sequence_by` ölçovi -> qiymati matn körinişida (nil - böş); Dims nil - registrning hammasi.
	Dims map[string]any `json:"dims,omitempty"`
	From time.Time      `json:"from"`
}

// ID - guruhning sanasiz kaliti.
func (k SequenceKey) ID() string {
	names := make([]string, 0, len(k.Dims))
	for n := range k.Dims {
		names = append(names, n)
	}
	slices.Sort(names)
	var b strings.Builder
	b.WriteString(k.Register)
	for _, n := range names {
		if v := k.Dims[n]; v == nil {
			fmt.Fprintf(&b, "\x1f%s", n)
		} else {
			fmt.Fprintf(&b, "\x1f%s=%v", n, v)
		}
	}
	return b.String()
}

// SequenceMark - belgi. From nol - ketma-ketlik buzilmagan; Keys böş (From bor) - butun baza.
type SequenceMark struct {
	From time.Time
	Keys []SequenceKey
}

type sequenceKeys struct {
	From time.Time     `json:"from"` // SettingSequenceFrom bilan teng bölişi şart
	Keys []SequenceKey `json:"keys"`
}

// ReadSequence - joriy belgi.
func ReadSequence(ctx context.Context, ss SettingsStore) (SequenceMark, error) {
	v, _, err := ss.Setting(ctx, SettingSequenceFrom)
	if err != nil || v == "" {
		return SequenceMark{}, err
	}
	from, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		return SequenceMark{}, fmt.Errorf("ketma-ketlik belgisi noto'g'ri saqlangan (%q): %w", v, err)
	}
	m := SequenceMark{From: from}
	if v, _, err = ss.Setting(ctx, SettingSequenceKeys); err != nil {
		return SequenceMark{}, err
	}
	var k sequenceKeys
	if v == "" || json.Unmarshal([]byte(v), &k) != nil || !k.From.Equal(from) {
		return m, nil
	}
	m.Keys = k.Keys
	return m, nil
}

// SetSequence - belgini almaştiradi (From nol - olib taşlaydi): sana va guruhlar öz tranzaksiyasida, yolg'iz qulf ostida.
func SetSequence(ctx context.Context, store any, m SequenceMark) error {
	if e, ok := store.(interface {
		BeginTx(ctx context.Context) (Tx, error)
	}); ok {
		tx, err := e.BeginTx(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if ts, ok := tx.(SettingsStore); ok {
			if err := GuardSettings(ctx, tx, true); err != nil {
				return err
			}
			if err := writeSequence(ctx, ts, m); err != nil {
				return err
			}
			return tx.Commit(ctx)
		}
	}
	ss, ok := store.(SettingsStore)
	if !ok {
		return nil
	}
	return writeSequence(ctx, ss, m)
}

// LockSettings - Commit oldidagi sozlamalar qulfi (AGENTS 86) va ketma-ketlik belgisi amalning öz tranzaksiyasida: avval belgi
// amaldan keyin, alohida tranzaksiyada yozilardi va xatosi jimgina yöqolardi - oy eskirgan tannarx bilan yopilişi mumkin edi.
//
// keys - şu amaldan keyin eskirgan guruhlar. Belgi özgarmasa qulf umumiy: odatdagi hujjatlar bir-birini kutmaydi. exclusive -
// yolg'iz qulf kerakligi, urinişlar orasida saqlanadi. mark hamma tekşiruvdan keyin, Commit oldidan çaqiriladi; ErrTxRestart -
// belgi umumiy qulfni kutgunça özgargan (qulfni kötariş mumkin emas: ikki şunday amal bir-birini kutib qoladi), *exclusive
// endi true va amal boşidan boşlanadi.
func LockSettings(ctx context.Context, tx Tx, keys []SequenceKey, exclusive *bool) (mark func() error, err error) {
	if p, ok := tx.(*partTx); ok { // belgi ham, qulf ham umumiy tranzaksiyaning oxirida (TxEngine.finish)
		p.e.DeferSequence(keys)
		return func() error { return nil }, nil
	}
	ss, ok := tx.(SettingsStore)
	if !ok {
		return func() error { return nil }, nil
	}
	if len(keys) > 0 && !*exclusive {
		if _, *exclusive, err = nextSequence(ctx, ss, keys); err != nil {
			return nil, err
		}
	}
	if err := GuardSettings(ctx, tx, *exclusive); err != nil {
		return nil, err
	}
	return func() error {
		if len(keys) == 0 {
			return nil
		}
		m, changed, err := nextSequence(ctx, ss, keys)
		if err != nil || !changed {
			return err
		}
		if !*exclusive {
			*exclusive = true
			return fmt.Errorf("%w: ketma-ketlik belgisi özgardi", ErrTxRestart)
		}
		return writeSequence(ctx, ss, m)
	}, nil
}

// nextSequence - keys qöşilgandan keyingi belgi va u joriysidan farq qiladimi.
func nextSequence(ctx context.Context, ss SettingsStore, keys []SequenceKey) (SequenceMark, bool, error) {
	cur, err := ReadSequence(ctx, ss)
	if err != nil {
		if ctx.Err() != nil {
			return cur, false, err
		}
		// Belgi öqilmadi (yozuv buzilgan): yangisi butun baza uçun qöyiladi.
		return SequenceMark{From: earliest(keys)}, true, nil
	}
	m := SequenceMark{From: cur.From, Keys: MergeSequenceKeys(cur.Keys, keys)}
	if from := earliest(keys); cur.From.IsZero() || from.Before(cur.From) {
		m.From = from
	}
	if !cur.From.IsZero() && len(cur.Keys) == 0 { // guruhlari nomaʼlum: butun baza bölib qoladi
		m.Keys = nil
	}
	same := m.From.Equal(cur.From) && slices.EqualFunc(m.Keys, cur.Keys, func(a, b SequenceKey) bool { return a.ID() == b.ID() && a.From.Equal(b.From) })
	return m, !same, nil
}

// writeSequence - belgini yozadi; çaqiruvçi yolg'iz qulfni olgan.
func writeSequence(ctx context.Context, ss SettingsStore, m SequenceMark) error {
	from, keys := "", ""
	if !m.From.IsZero() {
		from = m.From.UTC().Format(time.RFC3339Nano)
		if len(m.Keys) > 0 {
			b, err := json.Marshal(sequenceKeys{From: m.From.UTC(), Keys: m.Keys})
			if err != nil {
				return err
			}
			keys = string(b)
		}
	}
	if err := ss.SetSetting(ctx, SettingSequenceKeys, keys); err != nil {
		return err
	}
	return ss.SetSetting(ctx, SettingSequenceFrom, from)
}

// MergeSequenceKeys - ikki röyxat birga, har guruh bir marta, eng erta sanasi bilan.
func MergeSequenceKeys(a, b []SequenceKey) []SequenceKey {
	out := make([]SequenceKey, 0, len(a)+len(b))
	at := map[string]int{}
	for _, k := range slices.Concat(a, b) {
		id := k.ID()
		if i, ok := at[id]; !ok {
			at[id] = len(out)
			out = append(out, k)
		} else if k.From.Before(out[i].From) {
			out[i].From = k.From
		}
	}
	return out
}

func earliest(keys []SequenceKey) time.Time {
	from := keys[0].From
	for _, k := range keys {
		if k.From.Before(from) {
			from = k.From
		}
	}
	return from
}
