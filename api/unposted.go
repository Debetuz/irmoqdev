package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Vaqtinça bekor qilingan hujjat (0.62). Ötkazilgan hujjatni tahrirlaş uç tranzaksiya: bekor qiliş, yoziş, ötkaziş. Orada
// aloqa uzilsa yoki dastur öçirilsa hujjat jimgina qoralama bölib qolardi. Şuning uçun bekor qiliş tranzaksiyasining
// özida hujjatning ötkazilgan mazmuni sozlamalarga yoziladi (`unposted/<Hujjat>/<id>`), ötkaziş tranzaksiyasi esa yozuvni
// öçiradi: bazada yozuv bor - hujjat ötkazilişi şart, lekin hali ötkazilmagan.
//
// Bazalar almaşuvi ham şunday (0.62, exchange.go): Origin - mazmun kelgan tugun; xabar yozilgaç yozuv Accepted bilan
// almaşadi - yangi mazmun bazada turibdi, faqat ötkaziş qolgan.
//
// Yozuvning yakuni uçta, hammasida hujjat ötkazilgan yoki körinib turadi:
//   - amal oxirigaça bordi - yozuv öçirilgan;
//   - ötkazilgan mazmun qaytarildi (restoreUnposted): amalning özida, keyingi işga tuşişda (RestoreUnposted, sörovlar qabul
//     qilinişidan oldin) yoki baza vaqtinça javob bermagan bölsa u qaytgaç (restoreLater);
//   - qaytarib bölmadi (masalan qoldiqni boşqa hujjat işlatgan) - hujjat qayta ötkaziş navbatida, sababi bilan (queueUnposted).

const unpostedPrefix = "unposted/"

type unpostedDoc struct {
	exObject           // ötkazilgan mazmuni: sarlavha maydonlari, sana va tabel qismlari
	Version  int64     `json:"version"` // bekor qilingandan keyingi versiya: hujjatda ham şu bölsa mazmunga tegilmagan
	Print    string    `json:"print,omitempty"`
	User     string    `json:"user,omitempty"`
	At       time.Time `json:"at"`
	Origin   string    `json:"origin,omitempty"`   // almaşuv: tiklaş şu tugunga özgariş bölib qaytmaydi
	Accepted bool      `json:"accepted,omitempty"` // almaşuv xabari yozilgan: hozirgi mazmun ötkaziladi, Fields'da faqat sana
}

// newUnposted - ötkazilgan hujjatning yozuvi; bazaga save bilan tuşadi. header, sections - fetchDocument natijasi.
func newUnposted(doc *metadata.DocumentDef, header storage.Record, sections map[string][]map[string]any, user string) (*unpostedDoc, error) {
	u := &unpostedDoc{exObject: exObject{Kind: "document", Object: doc.Name, ID: header.ID, Fields: map[string]any{}, Sections: map[string][]map[string]any{}},
		Version: recordVersion(header) + 1, User: user, At: time.Now().UTC()}
	names := []string{metadata.DocumentDateColumn}
	for _, f := range doc.HeaderFields {
		names = append(names, f.Name)
	}
	for _, n := range names {
		v, ok := header.Fields[n]
		if !ok {
			n = strings.ToLower(n) // ustun nomi
			v, ok = header.Fields[n]
		}
		if ok {
			u.Fields[n] = exportValue(v)
		}
	}
	for _, sec := range doc.TabularOrder {
		rows := make([]map[string]any, 0, len(sections[sec]))
		for i, row := range sections[sec] {
			out := map[string]any{"line_no": int64(i + 1)}
			for k, v := range row {
				out[k] = exportValue(v)
			}
			rows = append(rows, out)
		}
		u.Sections[sec] = rows
	}
	if doc.Approval != nil && doc.Approval.RequireForPost { // navbatga tuşsa: şu mazmun kelişuvsiz qaytadi, özgargani - yöq
		var err error
		if u.Print, err = approvalPrint(doc, header.Fields, sections); err != nil {
			return nil, err
		}
	}
	return u, nil
}

func (u *unpostedDoc) key() string { return unpostedPrefix + u.Object + "/" + u.ID }

// save - bekor qiliş tranzaksiyasi içida (document.WithUnpostTx).
func (u *unpostedDoc) save(ctx context.Context, tx storage.Tx) error {
	ts, ok := tx.(storage.SettingsStore)
	if !ok {
		return nil
	}
	b, err := json.Marshal(u)
	if err != nil {
		return err
	}
	return ts.SetSetting(ctx, u.key(), string(b))
}

// drop - hujjat ötkazildi (ötkaziş tranzaksiyasi içida, withPostTx) yoki navbatga tuşdi.
func (u *unpostedDoc) drop(ctx context.Context, tx storage.Tx) error {
	if _, ok := tx.(storage.SettingsStore); !ok {
		return nil
	}
	return storage.DropSetting(ctx, tx, u.key())
}

type postTxKey struct{}

// withPostTx - fn postStoredCtx ötkazadigan hujjatning tranzaksiyasi içida, Commit'dan oldin bajariladi.
func withPostTx(ctx context.Context, fn func(context.Context, storage.Tx) error) context.Context {
	return context.WithValue(ctx, postTxKey{}, fn)
}

// postTxCheck - approvalGate tekşiruvi va withPostTx amali birga (posting.Input.Check).
func postTxCheck(ctx context.Context, approved func(context.Context, storage.Tx) error) func(context.Context, storage.Tx) error {
	fn, _ := ctx.Value(postTxKey{}).(func(context.Context, storage.Tx) error)
	if fn == nil {
		return approved
	}
	return func(ctx context.Context, tx storage.Tx) error {
		if approved != nil {
			if err := approved(ctx, tx); err != nil {
				return err
			}
		}
		return fn(ctx, tx)
	}
}

// putSections - hujjatning hamma tabel qismini berilgan qatorlar bilan almaştiradi, tekşiruvsiz: qatorlar bazadan olingan.
func putSections(ctx context.Context, tx storage.Tx, doc *metadata.DocumentDef, id string, sections map[string][]map[string]any) error {
	for _, sec := range doc.TabularOrder {
		table := postgres.DocumentSectionTable(doc.Name, sec)
		if _, err := tx.DeleteWhere(ctx, table, []storage.Condition{{Column: "doc_id", Op: storage.OpEq, Value: id}}); err != nil {
			return err
		}
		rows := sections[sec]
		if len(rows) == 0 {
			continue
		}
		recs := make([]storage.Record, 0, len(rows))
		for _, row := range rows {
			f := exchangeFields(row, "doc_id")
			f["doc_id"] = id
			recs = append(recs, storage.Record{Table: table, Fields: f})
		}
		if err := tx.BulkInsert(ctx, table, recs); err != nil {
			return fmt.Errorf("Document.%s %s, %s: %w", doc.Name, id, sec, err)
		}
	}
	return nil
}

// current - hujjatning hozirgi qatori; nil - yozuv eskirgan (hujjat ötkazilgan, belgilangan yoki öçirilgan).
func (s *Server) currentUnposted(ctx context.Context, doc *metadata.DocumentDef, u *unpostedDoc) (*storage.Record, error) {
	recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.DocumentTable(doc.Name), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: u.ID}}})
	if err != nil {
		return nil, err
	}
	if len(recs) == 0 || recs[0].Fields["posted"] == true || recs[0].Fields["deleted"] == true {
		return nil, s.inTx(ctx, func(tx storage.Tx) error { return u.drop(ctx, tx) })
	}
	return &recs[0], nil
}

// restoreUnposted - hujjatning ötkazilgan mazmunini qaytarib, uni ötkazadi. Kelişuv va töliqlik söralmaydi: şu mazmun
// ötkazilgan edi (withPostedBefore).
func (s *Server) restoreUnposted(ctx context.Context, doc *metadata.DocumentDef, u *unpostedDoc) error {
	cur, err := s.currentUnposted(ctx, doc, u)
	if err != nil || cur == nil {
		return err
	}
	ctx = storage.WithAuditUser(ctx, u.User)
	if u.Origin != "" {
		ctx = storage.WithChangeOrigin(ctx, u.Origin)
	}
	if v := recordVersion(*cur); !u.Accepted && v != u.Version {
		err := s.inTx(ctx, func(tx storage.Tx) error {
			if err := tx.Update(ctx, postgres.DocumentTable(doc.Name), u.ID, exchangeFields(u.Fields), v); err != nil {
				return fmt.Errorf("Document.%s %s: %w", doc.Name, u.ID, err)
			}
			return putSections(ctx, tx, doc, u.ID, u.Sections)
		})
		if err != nil {
			return err
		}
	}
	_, err = s.postStoredCtx(withPostTx(withPostedBefore(ctx), u.drop), u.User, doc, u.ID)
	if errors.Is(err, posting.ErrAlreadyPosted) {
		return nil
	}
	return err
}

// queueUnposted - ötkazilgan mazmunini qaytarib bölmagan hujjat qayta ötkaziş navbatiga tuşadi: ogohlantiriş, sahifa va
// «Davom etiş» uni körsatadi va sababi tuzatilgaç ötkazadi.
func (s *Server) queueUnposted(ctx context.Context, doc *metadata.DocumentDef, u *unpostedDoc, cause error) error {
	cur, err := s.currentUnposted(ctx, doc, u)
	if err != nil || cur == nil {
		return err
	}
	day := docDateOf(cur.Fields)
	it := repostItem{Doc: doc.Name, ID: u.ID, Period: day, Date: day, Print: u.Print}
	if u.Accepted && doc.Approval != nil && doc.Approval.RequireForPost { // manbada kelişilgan
		header, sections, err := s.fetchDocument(ctx, doc, u.ID)
		if err != nil {
			return err
		}
		if it.Print, err = approvalPrint(doc, header.Fields, sections); err != nil {
			return err
		}
	}
	failure := s.repostFailure(ctx, it, cur.Fields["number"], cause)
	err = s.inTx(ctx, func(tx storage.Tx) error {
		ts, ok := tx.(storage.SettingsStore)
		if !ok {
			return nil
		}
		q, err := lockRepostQueue(ctx, ts)
		if err != nil {
			return err
		}
		var rep *repostReport
		if q == nil {
			mark, err := storage.ReadSequence(ctx, ts)
			if err != nil {
				return err
			}
			q = &repostQueue{From: day, Keys: s.scopedKeys(mark)}
		} else if rep, err = readRepostReport(ctx, ts); err != nil {
			return err
		}
		q.Items = append(slices.DeleteFunc(q.Items, func(x repostItem) bool { return x.ID == it.ID }), it)
		sortRepost(q.Items)
		if err := writeSetting(ctx, ts, settingRepostQueue, q); err != nil {
			return err
		}
		if rep == nil {
			rep = &repostReport{At: time.Now().UTC(), Late: []map[string]any{}}
		}
		rep.Done = false
		rep.Failed = append(slices.DeleteFunc(rep.Failed, func(f map[string]any) bool { return f["id"] == u.ID }), failure)
		if err := writeSetting(ctx, ts, settingRepostLast, rep); err != nil {
			return err
		}
		return u.drop(ctx, tx)
	})
	if err == nil {
		s.publishRepost(false) // ogohlantiriş hamma oçiq sahifada
	}
	return err
}

func writeSetting(ctx context.Context, ss storage.SettingsStore, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return ss.SetSetting(ctx, key, string(b))
}

// unpostedItem - tiklanayotgan hujjat; err - oxirgi urinişda nima uçun ötmagani.
type unpostedItem struct {
	doc *metadata.DocumentDef
	u   *unpostedDoc
	err error
}

// restoreAll - hujjatlarni tiklaydi; ötmagani qolganlaridan keyin yana sinaladi (çiqim kirimdan oldin turgan bölişi mumkin).
// Natija - ötmaganlari.
func (s *Server) restoreAll(ctx context.Context, list []unpostedItem, done func(unpostedItem)) []unpostedItem {
	restore := func(x unpostedItem) (err error) {
		defer func() { // bitta hujjatdagi dastur xatosi qolganlarini va işga tuşişni töxtatmasin
			if p := recover(); p != nil {
				slog.Error("hujjatni ötkazişda dastur xatosi", "object", x.doc.Name, "id", x.u.ID, "error", p, "stack", string(debug.Stack()))
				err = fmt.Errorf("%w: %v", errInternal, p)
			}
		}()
		return s.restoreUnposted(ctx, x.doc, x.u)
	}
	for len(list) > 0 {
		var left []unpostedItem
		for _, x := range list {
			if x.err = restore(x); x.err != nil {
				left = append(left, x)
				continue
			}
			done(x)
		}
		if len(left) == len(list) {
			return left
		}
		list = left
	}
	return nil
}

// restoreInBackground - baza javob bermagan hujjat: qulflarni olib, restoreLater ni boşlaydi. Ololmasa yozuv keyingi işga
// tuşişgaça qoladi.
func (s *Server) restoreInBackground(ctx context.Context, x unpostedItem) {
	held, release, err := s.gate.enter(noGateWait(ctx))
	if err != nil {
		return
	}
	free, err := s.docs.edit(x.u.ID)
	if err != nil {
		release()
		return
	}
	go s.restoreLater(held, x.doc, x.u, func() { free(); release() })
}

// restoreLater - baza javob bermadi: yozuv bazada, hujjat esa tahrir ketayotgandek band (done - postgate.go va docgate.go
// qulflarini boşatadi). Baza qaytgaç hujjat tiklanadi yoki navbatga tuşadi.
func (s *Server) restoreLater(ctx context.Context, doc *metadata.DocumentDef, u *unpostedDoc, done func()) {
	defer done()
	for wait := time.Second; ; wait = min(2*wait, 30*time.Second) {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return
		}
		err := s.restoreUnposted(ctx, doc, u)
		if err == nil {
			slog.Info("vaqtinça bekor qilingan hujjat qayta ötkazildi", "object", doc.Name, "id", u.ID)
			return
		}
		if qerr := s.queueUnposted(ctx, doc, u, err); qerr == nil {
			slog.Warn("vaqtinça bekor qilingan hujjat ötmadi, qayta ötkaziş navbatida", "object", doc.Name, "id", u.ID, "err", err)
			return
		}
	}
}

// RestoreUnposted - işga tuşişda: oldingi safar yarmida uzilgan amallarning hujjatlari ötkazilgan mazmuniga qaytadi, tekşirilmay
// qolgan qayta ötkaziş tekşiriladi. Sörovlar qabul qilinişidan va reglament işlaridan OLDIN çaqiriladi.
func (s *Server) RestoreUnposted(ctx context.Context, logf func(string, ...any)) {
	s.restoreInterrupted(ctx, logf)
	if err := s.recheckStopped(ctx, logf); err != nil {
		logf("DIQQAT: yarmida uzilgan qayta ötkaziş tekşirilmadi: %v", err)
	}
}

func (s *Server) restoreInterrupted(ctx context.Context, logf func(string, ...any)) {
	sl, ok := s.Store.(storage.SettingsLister)
	if !ok {
		return
	}
	all, err := sl.AllSettings(ctx)
	if err != nil {
		logf("DIQQAT: yarmida uzilgan amallar tekşirilmadi: %v", err)
		return
	}
	var list []unpostedItem
	for k, v := range all {
		if !strings.HasPrefix(k, unpostedPrefix) || v == "" {
			continue
		}
		u, dec := &unpostedDoc{}, json.NewDecoder(strings.NewReader(v))
		dec.UseNumber()
		if err := dec.Decode(u); err != nil {
			logf("DIQQAT: %s öqilmadi, hujjatni tekşiring: %v", k, err)
			continue
		}
		doc := s.reg().Documents[u.Object]
		if doc == nil { // qatlam yuklanmagan bölişi mumkin: yozuv keyingi işga tuşişgaça qoladi
			logf("DIQQAT: %s ötkazilmagan holda qolgan, bu hujjat turi sxemada yöq", k)
			continue
		}
		list = append(list, unpostedItem{doc: doc, u: u})
	}
	day := func(u *unpostedDoc) string { return fmt.Sprint(u.Fields[metadata.DocumentDateColumn]) }
	slices.SortFunc(list, func(a, b unpostedItem) int {
		return cmp.Or(cmp.Compare(day(a.u), day(b.u)), cmp.Compare(a.u.ID, b.u.ID))
	})
	left := s.restoreAll(ctx, list, func(x unpostedItem) {
		logf("yarmida uzilgan amal: Document.%s %s ötkazildi", x.doc.Name, x.u.ID)
	})
	for _, x := range left {
		if err := s.queueUnposted(ctx, x.doc, x.u, x.err); err == nil {
			logf("DIQQAT: yarmida uzilgan amal: Document.%s %s qayta ötmadi, u qayta ötkaziş navbatida: %v", x.doc.Name, x.u.ID, x.err)
			continue
		}
		logf("DIQQAT: yarmida uzilgan amal: Document.%s %s hali qaytarilmadi, urinişlar davom etadi: %v", x.doc.Name, x.u.ID, x.err)
		s.restoreInBackground(ctx, x)
	}
}
