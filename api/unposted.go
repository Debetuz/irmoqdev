package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Vaqtinça bekor qilingan hujjat (0.62): bazalar almaşuvi (exchange.go) ötkazilgan hujjatni bekor qiladi, yozadi va ötkazadi -
// uç tranzaksiya. Orada aloqa uzilsa yoki dastur öçirilsa hujjat jimgina qoralama bölib qolardi. Şuning uçun bekor qiliş
// tranzaksiyasining özida hujjatning ötkazilgan mazmuni sozlamalarga yoziladi (`unposted/<Hujjat>/<id>`), ötkaziş
// tranzaksiyasi esa yozuvni öçiradi: bazada yozuv bor - hujjat ötkazilişi şart, lekin hali ötkazilmagan. Origin - mazmun kelgan
// tugun; xabar yozilgaç yozuv Accepted bilan almaşadi - yangi mazmun bazada turibdi, faqat ötkaziş qolgan.
//
// Foydalanuvçi tahriri 0.63 dan bitta tranzaksiyada (doc_edit.go) va bunday yozuv qoldirmaydi; 0.62 da yarmida uzilgan
// tahrirning yozuvi (Origin böş) yangi versiya birinçi işga tuşganda şu yerda tiklanadi.
//
// Tiklaş hujjatda keyin yozilganini heç qaçon almaştirmaydi (0.62): yozuv versiyalarga bog'langan, boşqa versiyadagi hujjat -
// demak uni ikkinçi serverdagi xodim, sörov tili yoki taşqi dastur özgartirgan (errRestoreChanged) - qanday bölsa şunday navbatga
// tuşadi. Yozuvni almaştirgan yoki öçirgan boşqa amal bölsa (Token) hujjatga umuman tegilmaydi: u bilan öşa amal şuğullanadi.
//
// Yozuvning yakuni uçta, hammasida hujjat ötkazilgan yoki körinib turadi:
//   - amal oxirigaça bordi - yozuv öçirilgan;
//   - ötkazilgan mazmun qaytarildi (restoreUnposted): amalning özida, keyingi işga tuşişda (RestoreUnposted, sörovlar qabul
//     qilinişidan oldin), baza vaqtinça javob bermagan bölsa u qaytgaç (restoreLater) yoki yozuvni qoldirgan server öçgan
//     bölsa öşa bazadagi boşqa serverda (sweepUnposted);
//   - qaytarib bölmadi (masalan qoldiqni boşqa hujjat işlatgan yoki uni kimdir özgartirgan) - hujjat qayta ötkaziş navbatida, sababi bilan (queueUnposted).

const unpostedPrefix = storage.SettingUnpostedPrefix

type unpostedDoc struct {
	exObject           // ötkazilgan mazmuni: sarlavha maydonlari, sana va tabel qismlari
	Token    string    `json:"token"`             // şu yozuv; öşa kalitda boşqasi tursa hujjat endi boşqa amalniki
	Version  int64     `json:"version"`           // ötkaziladigan mazmun versiyasi: bekor qilingandan (Accepted - xabar yozilgandan) keyingi
	Written  int64     `json:"written,omitempty"` // 0.62 tahriri yozgan, hali ötkazilmagan yangi mazmun versiyasi
	Print    string    `json:"print,omitempty"`
	User     string    `json:"user,omitempty"`
	At       time.Time `json:"at"`
	Origin   string    `json:"origin,omitempty"`   // almaşuv: tiklaş şu tugunga özgariş bölib qaytmaydi
	Accepted bool      `json:"accepted,omitempty"` // almaşuv xabari yozilgan: hozirgi mazmun ötkaziladi, Fields'da faqat sana
	First    bool      `json:"first,omitempty"`    // yangilaş işlovçisining hujjati hali heç qaçon ötmagan (oneTimeRun): oddiy ötkaziş, hamma tekşiruvi bilan

	unsure bool // yozuv saqlanayotgan tranzaksiyaning Commit javobi kelmagan: u bazada bölişi ham, bölmasligi ham mumkin
}

// noReply - baza kutilmagan xato berdi (aloqa uzildi): Commit bajarilgan bölişi mumkin.
func noReply(err error) bool {
	status, _ := classify(err)
	return status >= http.StatusInternalServerError
}

// newUnposted - ötkazilgan hujjatning yozuvi; bazaga save bilan tuşadi. header, sections - fetchDocument natijasi.
func newUnposted(doc *metadata.DocumentDef, header storage.Record, sections map[string][]map[string]any, user string) (*unpostedDoc, error) {
	u := &unpostedDoc{exObject: exObject{Kind: "document", Object: doc.Name, ID: header.ID, Fields: map[string]any{}, Sections: map[string][]map[string]any{}},
		Token: uuid.NewString(), Version: recordVersion(header) + 1, User: user, At: time.Now().UTC()}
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

func unpostedKey(doc, id string) string { return unpostedPrefix + doc + "/" + id }

func (u *unpostedDoc) key() string { return unpostedKey(u.Object, u.ID) }

// save - bekor qiliş tranzaksiyasi içida (document.WithUnpostTx). Tranzaksiya yakunini çaqiruvçi u.unsure ga yozadi.
func (u *unpostedDoc) save(ctx context.Context, tx storage.Tx) error {
	u.unsure = true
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

// errRestoreChanged - vaqtinça bekor qilingan hujjatni qaytariladigan mazmunidan keyin kimdir özgartirgan.
var errRestoreChanged = errors.New("hujjat vaqtinça bekor qilingan paytda özgartirilgan, şuning uçun özi qayta ötkazilmadi - tekşirib ötkazing")

func decodeUnposted(v string) (*unpostedDoc, error) {
	u, dec := &unpostedDoc{}, json.NewDecoder(strings.NewReader(v))
	dec.UseNumber()
	return u, dec.Decode(u)
}

// currentUnposted - yozuvning bazadagi holati va hujjatning hozirgi qatori; nil - hal bölgan: yozuv öçirilgan yoki boşqa
// amalniki, hujjat ötkazilgan, belgilangan yoki öçirilgan.
func (s *Server) currentUnposted(ctx context.Context, doc *metadata.DocumentDef, u *unpostedDoc) (*unpostedDoc, *storage.Record, error) {
	ss, err := s.settings()
	if err != nil {
		return nil, nil, err
	}
	v, _, err := ss.Setting(ctx, u.key())
	if err != nil || v == "" {
		return nil, nil, err
	}
	rec, err := decodeUnposted(v)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", u.key(), err)
	}
	if rec.Token != u.Token {
		return nil, nil, nil
	}
	recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.DocumentTable(doc.Name), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: u.ID}}})
	if err != nil {
		return nil, nil, err
	}
	if len(recs) == 0 || recs[0].Fields["posted"] == true || recs[0].Fields["deleted"] == true {
		return nil, nil, s.inTx(ctx, func(tx storage.Tx) error { return rec.drop(ctx, tx) })
	}
	return rec, &recs[0], nil
}

// openUnposted - hujjatni şu bazadagi amal (boşqa serverniki ham) vaqtinça bekor qilgan, yakuni hali nomaʼlum. Buzilgan yozuv
// hisobga olinmaydi: uni heç narsa yakunlamaydi (interrupted) va u kutilsa almaşuv butunlay töxtab qolardi.
func (s *Server) openUnposted(ctx context.Context, doc, id string, number any) (bool, error) {
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		return false, nil
	}
	v, _, err := ss.Setting(ctx, unpostedKey(doc, id))
	if err != nil || v == "" {
		return false, err
	}
	if _, err := decodeUnposted(v); err != nil {
		slog.Error("hujjatning tiklaş yozuvi buzilgan: u qoralama qoladi, özingiz ötkazing", "document", doc, "number", number, "id", id, "error", err)
		return false, nil
	}
	return true, nil
}

var errCommitUnknown = errors.New("baza tranzaksiya yakunini tasdiqlamadi")

// awaitRecord - Commit javobi yöqolgan (unsure): öşa tranzaksiya bazada hali bajarilayotgan bölişi mumkin. Şu kalitga yoziş
// uning tugaşini kutadi (özi bekor qilinadi); şundan keyin yozuv bazada bormi, yöqmi - aniq.
func (s *Server) awaitRecord(ctx context.Context, u *unpostedDoc) error {
	if !u.unsure {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	undo := errors.New("bekor")
	err := s.inTx(ctx, func(tx storage.Tx) error {
		if ts, ok := tx.(storage.SettingsStore); ok {
			if err := ts.SetSetting(ctx, u.key(), ""); err != nil {
				return err
			}
		}
		return undo
	})
	if err != undo {
		return fmt.Errorf("%w: %w", errCommitUnknown, err)
	}
	u.unsure = false
	return nil
}

type exactVersionKey struct{}

// withExactVersion - postStoredCtx hujjatni faqat şu versiyada ötkazadi, aks holda errRestoreChanged.
func withExactVersion(ctx context.Context, version int64) context.Context {
	return context.WithValue(ctx, exactVersionKey{}, version)
}

func checkExactVersion(ctx context.Context, header storage.Record) error {
	if v, ok := ctx.Value(exactVersionKey{}).(int64); ok && v != recordVersion(header) {
		return errRestoreChanged
	}
	return nil
}

// restoreUnposted - hujjatning ötkazilgan mazmunini qaytarib, uni ötkazadi. Kelişuv va töliqlik söralmaydi: şu mazmun
// ötkazilgan edi (withPostedBefore). Hujjat keyin özgargan bölsa unga tegilmaydi - errRestoreChanged. Oraliqdagi Commit javobi
// yöqolsa yoki hujjatni kimdir şu payt yozsa holat qaytadan öqiladi. u.First hujjati esa birinçi marta ötadi: unda hammasi söraladi.
func (s *Server) restoreUnposted(ctx context.Context, doc *metadata.DocumentDef, u *unpostedDoc) error {
	for try := 1; ; try++ {
		err := s.awaitRecord(ctx, u)
		if err == nil {
			err = s.restoreOnce(ctx, doc, u)
		}
		if err == nil || try == 3 || !noReply(err) && !errors.Is(err, storage.ErrStaleState) || errors.Is(err, errCommitUnknown) {
			return err
		}
	}
}

func (s *Server) restoreOnce(ctx context.Context, doc *metadata.DocumentDef, u *unpostedDoc) error {
	rec, cur, err := s.currentUnposted(ctx, doc, u)
	if err != nil || rec == nil {
		return err
	}
	ctx = storage.WithAuditUser(ctx, u.User)
	if u.Origin != "" {
		ctx = storage.WithChangeOrigin(ctx, u.Origin)
	}
	switch v := recordVersion(*cur); {
	case v == rec.Version:
	case v == rec.Written:
		rec.Version, rec.Written = v+1, 0
		err := s.inTx(ctx, func(tx storage.Tx) error {
			if err := tx.Update(ctx, postgres.DocumentTable(doc.Name), u.ID, exchangeFields(u.Fields), v); err != nil {
				return fmt.Errorf("Document.%s %s: %w", doc.Name, u.ID, err)
			}
			if err := putSections(ctx, tx, doc, u.ID, u.Sections); err != nil {
				return err
			}
			return rec.save(ctx, tx)
		})
		if err != nil {
			return err
		}
	default:
		return errRestoreChanged
	}
	if rec.First {
		if err := requirePostable(doc); err != nil {
			return err
		}
	} else {
		ctx = withPostedBefore(ctx)
	}
	_, err = s.postStoredCtx(withPostTx(withExactVersion(ctx, rec.Version), rec.drop), u.User, doc, u.ID)
	if errors.Is(err, posting.ErrAlreadyPosted) {
		return nil
	}
	return err
}

// leftAt - queueUnposted dan keyin hujjat qayerda qolgani.
func (u *unpostedDoc) leftAt() string {
	if u.First {
		return "u qoralama qoldi, tekşirib ötkazing"
	}
	return "u qayta ötkaziş navbatida"
}

// changedPrint - heç qaysi mazmunga mos kelmaydigan iz: kelişuv şart bölsa u şu bazada soraladi.
const changedPrint = "changed"

// queueUnposted - ötkazilgan mazmunini qaytarib bölmagan hujjat qayta ötkaziş navbatiga tuşadi: ogohlantiriş, sahifa va
// «Davom etiş» uni körsatadi va sababi tuzatilgaç ötkazadi.
func (s *Server) queueUnposted(ctx context.Context, doc *metadata.DocumentDef, u *unpostedDoc, cause error) error {
	if u.unsure { // hujjat bekor bölganmi, nomaʼlum
		return errCommitUnknown
	}
	rec, cur, err := s.currentUnposted(ctx, doc, u)
	if err != nil || rec == nil {
		return err
	}
	if rec.First { // ilgari ötmagan hujjat navbatga emas, qoralama qoladi - işlov rad javobini olgandagidek
		return s.inTx(ctx, func(tx storage.Tx) error { return rec.drop(ctx, tx) })
	}
	day := docDateOf(cur.Fields)
	it := repostItem{Doc: doc.Name, ID: u.ID, Period: day, Date: day, Print: rec.Print}
	if rec.Accepted && doc.Approval != nil && doc.Approval.RequireForPost { // manbada kelişilgan: şu mazmun kelişuvsiz ötadi, özgargani - yöq
		header, sections, err := s.fetchDocument(ctx, doc, u.ID)
		if err != nil {
			return err
		}
		if recordVersion(header) != rec.Version {
			it.Print = changedPrint
		} else if it.Print, err = approvalPrint(doc, header.Fields, sections); err != nil {
			return err
		}
	}
	failure, settled := s.repostFailure(ctx, it, cur.Fields["number"], cause), false
	err = s.inTx(ctx, func(tx storage.Tx) error {
		ts, ok := tx.(storage.SettingsStore)
		if !ok {
			return nil
		}
		q, err := lockRepostQueue(ctx, ts)
		if err != nil {
			return err
		}
		// Yozuv yöq: hujjatni şu orada boşqa server hal qildi (masalan öçirişga belgiladi, settleQueued), navbat kerak emas.
		if n, err := tx.DeleteWhere(ctx, storage.SettingsTable, []storage.Condition{{Column: "key", Op: storage.OpEq, Value: rec.key()}}); err != nil || n == 0 {
			settled = err == nil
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
		return writeSetting(ctx, ts, settingRepostLast, rep)
	})
	if err == nil && !settled {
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

// restoreInBackground - baza javob bermagan hujjat: qulflarni olib, restoreLater ni boşlaydi. Qulf band bölsa (qayta ötkaziş
// ketmoqda yoki çaqiruvçining özi hali boşatmagan) u boşaguniça fonda kutadi; şu orada hujjatni kimdir özgartirsa, tiklaş
// uning ustidan yozmaydi (versiya, currentUnposted).
func (s *Server) restoreInBackground(ctx context.Context, x unpostedItem) {
	ctx = outsideGate(ctx)
	start := func(ctx context.Context) (func(), error) {
		held, release, err := s.gate.enter(ctx)
		if err != nil {
			return nil, err
		}
		free, err := s.docs.edit(x.u.ID)
		if err != nil {
			release()
			return nil, err
		}
		return func() { s.restoreLater(held, x.doc, x.u, func() { free(); release() }) }, nil
	}
	restore, err := start(noGateWait(ctx)) // boş bölsa hujjat darhol band: oraliq qoralama körinmaydi
	go func() {
		for err != nil {
			s.docs.wait(ctx, x.u.ID)
			if ctx.Err() != nil {
				return
			}
			restore, err = start(ctx)
		}
		restore()
	}()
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
			slog.Warn("hujjat ötmadi, "+u.leftAt(), "object", doc.Name, "id", u.ID, "err", err)
			return
		}
	}
}

// RestoreUnposted - işga tuşişda: oldingi safar yarmida uzilgan amallarning hujjatlari ötkazilgan mazmuniga qaytadi, tekşirilmay
// qolgan qayta ötkaziş tekşiriladi. Sörovlar qabul qilinişidan va reglament işlaridan OLDIN çaqiriladi.
func (s *Server) RestoreUnposted(ctx context.Context, logf func(string, ...any)) {
	s.restoreInterrupted(ctx, s.interrupted(ctx, logf), logf)
	if err := s.recheckStopped(ctx, logf); err != nil {
		logf("DIQQAT: yarmida uzilgan qayta ötkaziş tekşirilmadi: %v", err)
	}
	go s.watchUnposted(ctx, logf)
}

// unpostedStale - yozuv şundan eski bölsa uni qoldirgan amal tugamagan: öşa bazadagi boşqa server öçgan. Tirik serverning
// amali (katta almaşuv xabari ham) bunga yetmaydi; yetsa ham maʼlumot buzilmaydi, uning özi eskirgan versiya bilan rad etiladi.
const unpostedStale = 10 * time.Minute

// watchUnposted - bitta PostgreSQL bazada bir neçta server işlaganda biri tahrir ortasida öçsa, hujjat u qayta işga
// tuşguniça qolganlarida qoralama bölib turmasin.
func (s *Server) watchUnposted(ctx context.Context, logf func(string, ...any)) {
	t := time.NewTicker(unpostedStale / 2)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.sweepUnposted(ctx, unpostedStale, logf)
		}
	}
}

func (s *Server) sweepUnposted(ctx context.Context, stale time.Duration, logf func(string, ...any)) {
	ctx, release, err := s.gate.enter(noGateWait(ctx)) // qayta ötkaziş ketmoqda - keyingi safar
	if err != nil {
		return
	}
	defer release()
	var list []unpostedItem
	for _, x := range s.interrupted(ctx, logf) {
		if time.Since(x.u.At) < stale {
			continue
		}
		free, err := s.docs.edit(x.u.ID)
		if err != nil { // şu serverning özi bajarmoqda
			continue
		}
		defer free()
		list = append(list, x)
	}
	s.restoreInterrupted(ctx, list, logf)
}

// interrupted - bazadagi hamma tiklaş yozuvlari, hujjat sanasi tartibida.
func (s *Server) interrupted(ctx context.Context, logf func(string, ...any)) []unpostedItem {
	sl, ok := s.Store.(storage.SettingsLister)
	if !ok {
		return nil
	}
	all, err := sl.AllSettings(ctx)
	if err != nil {
		logf("DIQQAT: yarmida uzilgan amallar tekşirilmadi: %v", err)
		return nil
	}
	var list []unpostedItem
	for k, v := range all {
		if !strings.HasPrefix(k, unpostedPrefix) || v == "" {
			continue
		}
		u, err := decodeUnposted(v)
		if err != nil {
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
	return list
}

func (s *Server) restoreInterrupted(ctx context.Context, list []unpostedItem, logf func(string, ...any)) {
	left := s.restoreAll(ctx, list, func(x unpostedItem) {
		logf("yarmida uzilgan amal: Document.%s %s ötkazildi", x.doc.Name, x.u.ID)
	})
	for _, x := range left {
		if err := s.queueUnposted(ctx, x.doc, x.u, x.err); err == nil {
			logf("DIQQAT: yarmida uzilgan amal: Document.%s %s ötmadi, %s: %v", x.doc.Name, x.u.ID, x.u.leftAt(), x.err)
			continue
		}
		logf("DIQQAT: yarmida uzilgan amal: Document.%s %s hali qaytarilmadi, urinişlar davom etadi: %v", x.doc.Name, x.u.ID, x.err)
		s.restoreInBackground(ctx, x)
	}
}
