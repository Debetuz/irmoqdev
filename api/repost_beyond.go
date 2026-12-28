package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Töxtagan sanagaça navbatni davom ettiriş (0.62). Sanagaça tiklaşda qoldiq faqat çegaragaça öqiladi (posting/upto.go):
// keyingi hujjatlar joyida turadi va navbat özgarmagan bölsa jami qoldiq avvalgisiga qaytadi. Navbat turganda esa hujjatlar
// özgaradi, şuning uçun davom ettirişda ikki narsa qöşiladi:
//   - çegaradan keyinga köçirilgan hujjat ötkazilmaydi, navbatda qoladi (repostBeyondError): administrator davrni uzaytiradi;
//   - oxirida jami qoldiq keyingi hujjatlar bilan birga tekşiriladi (recheckRepost), manfiyga tuşirgani navbatga qaytadi.

// repostBeyondError - hujjat sanasi navbat çegarasidan keyin.
type repostBeyondError struct{ To, Date time.Time }

func (e *repostBeyondError) Error() string {
	return fmt.Sprintf("hujjat sanasi (%s) qayta ötkaziş çegarasidan (%s) keyin - davrni uzaytiring", e.Date.Format("02.01.2006"), e.To.Format("02.01.2006"))
}

// extend - davom ettirişda berilgan çegara: faqat uzaytiriladi, böş matn - oxirigaça.
func (q *repostQueue) extend(v string) error {
	to, err := parseRepostTo(v, q.From)
	if err != nil {
		return err
	}
	if to != nil && (q.To == nil || to.Before(*q.To)) {
		until := "oxirigaça"
		if q.To != nil {
			until = q.To.Format("02.01.2006") + " gaça"
		}
		return fmt.Errorf("\"to\" (%s): töxtagan qayta ötkaziş %s boşlangan, davom ettirişda davr faqat uzaytiriladi", to.Format("02.01.2006"), until)
	}
	q.To = to
	return nil
}

// first - tartib qaysi paytdan tiklanmagan: birinçi hujjat, u çegaradan keyin bölsa - çegaradan keyingi payt (oradagi hujjatlar
// ham eski natijada qolgan).
func (q *repostQueue) first() time.Time {
	at := q.Items[0].Period
	if q.To != nil && at.After(*q.To) {
		return q.To.Add(time.Microsecond)
	}
	return at
}

// dateQueue - hujjat sanalarini navbatga yozadi, bekor qilişdan OLDIN: navbat turganda surilgan sana şu bilan bilinadi.
func (s *Server) dateQueue(ctx context.Context, q *repostQueue) (changed bool, err error) {
	byDoc := map[string][]string{}
	for _, it := range q.Items {
		if it.Date.IsZero() {
			byDoc[it.Doc] = append(byDoc[it.Doc], it.ID)
		}
	}
	dates := map[string]time.Time{}
	for name, ids := range byDoc {
		if s.reg().Documents[name] == nil {
			return false, fmt.Errorf("navbatdagi hujjat turi %q sxemada yo'q", name)
		}
		for chunk := range slices.Chunk(ids, 500) {
			recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.DocumentTable(name),
				Where: []storage.Condition{{Column: "id", Op: storage.OpIn, Value: chunk}}})
			if err != nil {
				return false, err
			}
			for _, r := range recs {
				dates[r.ID] = docDateOf(r.Fields)
			}
		}
	}
	for i := range q.Items {
		if it := &q.Items[i]; it.Date.IsZero() && !dates[it.ID].IsZero() {
			it.Date, changed = dates[it.ID], true
		}
	}
	return changed, nil
}

// saveRecheck - davom ettirilgan navbat hujjatlari, bekor qilişdan oldin: jami qoldiq tekşirilmaguncha bazada turadi
// (settingRepostCheck). Oldingisi tekşirilmay qolgan bölsa uniki ham qöşiladi.
func (s *Server) saveRecheck(ctx context.Context, q *repostQueue) error {
	ss, err := s.settings()
	if err != nil {
		return err
	}
	old, err := readRecheck(ctx, ss)
	if err != nil {
		return err
	}
	items, have := slices.Clone(q.Items), map[string]bool{}
	for _, it := range items {
		have[it.ID] = true
	}
	for _, it := range old {
		if !have[it.ID] {
			items = append(items, it)
		}
	}
	sortRepost(items)
	return writeSetting(ctx, ss, settingRepostCheck, items)
}

func readRecheck(ctx context.Context, ss storage.SettingsStore) ([]repostItem, error) {
	v, ok, err := ss.Setting(ctx, settingRepostCheck)
	if err != nil || !ok || v == "" {
		return nil, err
	}
	var items []repostItem
	if err := json.Unmarshal([]byte(v), &items); err != nil {
		return nil, fmt.Errorf("%s buzilgan: %w", settingRepostCheck, err)
	}
	return items, nil
}

// recheckRepost - davom ettirilgan sanagaça navbat ötkazgan hujjatlardan jami qoldiqni manfiyga tuşirganlarini bekor qilib,
// navbatga qaytaradi (oxirgisidan boşlab, qoldiq yetguniça). Avval çiqimlar; ularsiz ham manfiy bölsa kirim kamaytirilgan -
// öşa kirim qaytadi. Natija: qaytarilganlar va sababi (hujjat id'si böyiça).
func (s *Server) recheckRepost(ctx context.Context, q *repostQueue) (map[string]map[string]any, error) {
	ss, err := s.settings()
	if err != nil {
		return nil, err
	}
	items, err := readRecheck(ctx, ss)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	failed, seen := map[string]map[string]any{}, map[string]bool{}
	for _, sign := range []int{1, -1} {
		for _, it := range slices.Backward(items) {
			doc := s.reg().Documents[it.Doc]
			if doc == nil || failed[it.ID] != nil {
				continue
			}
			short, err := s.totalShortages(ctx, doc, it.ID, sign)
			if err != nil {
				return failed, err
			}
			if sign < 0 { // har kalit uçun bitta kirim: qolganlarini qaytariş foyda bermaydi
				short = slices.DeleteFunc(short, func(e *storage.ShortageError) bool {
					k := fmt.Sprint(e.Register, e.Dims, e.Resource)
					was := seen[k]
					seen[k] = true
					return was
				})
			}
			if len(short) == 0 {
				continue
			}
			number := any(nil)
			if h, _, err := s.fetchDocument(ctx, doc, it.ID); err == nil {
				number = h.Fields["number"]
			}
			cause := s.repostFailure(ctx, it, number, fmt.Errorf("keyingi davr hujjatlari bilan birga: %w", storage.Shortages(short)))
			// Avval navbat, keyin bekor qiliş: orada uzilsa hujjat yöqolmaydi, tekşiruv esa takrorlanadi.
			q.Items = append(slices.DeleteFunc(q.Items, func(x repostItem) bool { return x.ID == it.ID }), it)
			sortRepost(q.Items)
			if err := s.saveRepostQueue(ctx, q); err != nil {
				return failed, err
			}
			if err := document.Unpost(document.WithSchema(document.WithLaterAsSequence(document.WithoutBalanceCheck(ctx)), s.reg()), s.Store, doc, it.ID); err != nil && !errors.Is(err, document.ErrNotPosted) {
				return failed, err
			}
			failed[it.ID] = cause
		}
	}
	return failed, ss.SetSetting(ctx, settingRepostCheck, "")
}

// totalShortages - hujjat harakat yozgan kalitlardan hozir (sana çegarasisiz) manfiylari. sign: 1 - hujjat kamaytirganlari,
// -1 - oşirganlari.
func (s *Server) totalShortages(ctx context.Context, doc *metadata.DocumentDef, id string, sign int) (out []*storage.ShortageError, err error) {
	for _, rd := range doc.PostRegisterDefs() {
		nn, err := storage.ActiveNonNegative(ctx, s.Store, rd.NonNegativeRules())
		if err != nil {
			return nil, err
		}
		if len(nn) == 0 {
			continue
		}
		recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.RegisterTable(rd.Name), Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}})
		if err != nil {
			return nil, err
		}
		if len(recs) == 0 {
			continue
		}
		err = s.inTx(ctx, func(tx storage.Tx) error {
			found, err := storage.CheckNonNegative(ctx, tx, storage.KeysOf(s.Store), rd, nn, recs, sign, nil)
			out = append(out, found...)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// recheckStopped - işga tuşişda: dastur navbatning oxirgi hujjati ötgaç, jami qoldiq tekşirilişidan oldin öçirilgan.
// Ötkazilmagan hujjati bor navbatga tegilmaydi: uni administrator davom ettiradi va tekşiruv öşanda böladi.
func (s *Server) recheckStopped(ctx context.Context, logf func(string, ...any)) error {
	ss, err := s.settings()
	if err != nil {
		return nil
	}
	items, err := readRecheck(ctx, ss)
	if err != nil || len(items) == 0 {
		return err
	}
	q, err := s.loadRepostQueue(ctx)
	if err != nil {
		return err
	}
	if q == nil {
		q = &repostQueue{From: items[0].Period}
	}
	if left, err := s.unpostedItems(ctx, q); err != nil || len(left) > 0 {
		return err
	}
	q.Items = nil
	failed, err := s.recheckRepost(ctx, q)
	if len(failed) > 0 {
		var res repostResult
		for _, it := range q.Items {
			logf("DIQQAT: Document.%s %s jami qoldiqni manfiyga tuşirgan edi, u qayta ötkaziş navbatida", it.Doc, it.ID)
			res.failed = append(res.failed, failed[it.ID])
		}
		err = errors.Join(err, s.advanceRepost(ctx, q), s.saveRepostReport(ctx, ss, res, q.To))
	}
	return err
}
