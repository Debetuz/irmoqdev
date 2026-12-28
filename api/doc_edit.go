package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Ötkazilgan hujjat tahriri bitta tranzaksiyada (0.63, storage.TxEngine): versiyani tekşiriş, eski harakatlarni öçiriş, yangi
// mazmun, skript, yangi harakatlar, "ötkazilgan" belgisi va ketma-ketlik belgisi birga yoziladi. Boşqalar yo eski, yo yangi
// ötkazilgan holatni köradi, xato bölsa bazada iz yöq - qaytariladigan narsa ham yöq.
//
// Oçiq tranzaksiya içida taşqi tizimga sörov yuborilmaydi va foydalanuvçi kutilmaydi: savol (post_question), kelişuv va
// ruxsatlar undan oldin, bildirişnoma va xabar yuboriş undan keyin.

// editTuning - faqat test uçun: muddatlar, amallar orasidagi xato, COMMIT javobining yöqolişi va qaytadan boşlaşlar.
type editTuning struct {
	limits    storage.TxLimits
	fault     func() error
	commit    func(ctx context.Context, tx storage.Tx) error
	status    time.Duration
	restarted func()
}

// editError - tahrir yozilmagan yoki yozilgan-yozilmagani nomaʼlum va sababi hujjatning mazmunida emas. text -
// foydalanuvçiga: hujjat qanday holatda va nima qiliş kerak.
type editError struct {
	text   string
	commit string // errorInfo.Commit
	advice string // errorInfo.Edit
	err    error
}

func (e *editError) Error() string { return e.text + ": " + e.err.Error() }
func (e *editError) Unwrap() error { return e.err }

const (
	commitRolledBack = "rolled_back" // COMMIT xato berdi, lekin aniq: yozilmagan
	commitUnknown    = "unknown"

	adviceRetryOrUnpost = "retry_or_unpost" // muddat yoki urinişlar tugadi: takrorlansa bekor qiliş, özgartiriş, qayta ötkaziş
	adviceUnpostFirst   = "unpost_first"    // taşqi tizim tasdig'i yöq: u faqat oddiy ötkazişda olinadi
)

// editPosted - ötkazilgan hujjatni yangi mazmun bilan qayta ötkazadi. old - çaqiruvçi tekşirgan holat: hujjat undan keyin
// özgargan bölsa heç narsa yozilmaydi (ErrStaleState). Natija - harakatlar sanasi.
func (s *Server) editPosted(ctx context.Context, user string, doc *metadata.DocumentDef, id string, old storage.Record, header map[string]any, sections map[string][]map[string]any) (time.Time, error) {
	if err := s.editTables(ctx); err != nil {
		return time.Time{}, s.editFailure(id, old, err)
	}
	if err := ctx.Err(); err != nil {
		return time.Time{}, err
	}
	ctx = context.WithoutCancel(ctx) // sahifa yopilsa ham COMMIT natijasi aniq bölsin; muddatni TxLimits çeklaydi
	plan := &storage.TxPlan{Limits: s.editTest.limits, TestFault: s.editTest.fault, TestCommit: s.editTest.commit}
	for {
		res, period, err := s.editOnce(ctx, plan, doc, id, old, header, sections)
		if storage.TxRestartable(err) && !plan.Expired() {
			if s.editTest.restarted != nil {
				s.editTest.restarted()
			}
			continue
		}
		if err != nil {
			return time.Time{}, s.editFailure(id, old, err)
		}
		s.unsureEdits.Delete(id)
		if past := pastCheckOf(ctx); past != nil {
			*past = append(*past, res.PastShortages...)
		}
		s.publishNotifications(res.Notifications, user)
		if res.Outbox > 0 {
			s.wakeOutbox()
		}
		return period, nil
	}
}

// editTables - xizmat jadvallari oçiq tranzaksiyadan oldin yaratiladi (AGENTS 86): SQLite'da yaratiş öz yozuvçimizni kutib
// qolardi, PostgreSQL'da ikki tahrir bir vaqtda yaratardi.
func (s *Server) editTables(ctx context.Context) error {
	if ob, ok := s.Store.(storage.OutboxStore); ok && len(s.reg().OutboxEndpoints()) > 0 {
		if err := ob.EnsureOutbox(ctx); err != nil {
			return err
		}
	}
	if ls, ok := s.Store.(storage.UnpostLogStore); ok {
		if err := ls.EnsureUnpostLog(ctx); err != nil {
			return err
		}
	}
	if ss, ok := s.Store.(storage.SettingsStore); ok {
		if _, _, err := ss.Setting(ctx, storage.SettingLockDate); err != nil {
			return err
		}
	}
	return nil
}

// editFailure - tranzaksiyaning öziga tegişli xatolarga foydalanuvçi uçun matn; qolgani (qoldiq, reject, versiya) özgarişsiz.
func (s *Server) editFailure(id string, old storage.Record, err error) error {
	var te *storage.TxTimeoutError
	switch {
	case errors.Is(err, errCommitUnknown):
		s.unsureEdits.Store(id, recordVersion(old))
		return &editError{commit: commitUnknown, err: err,
			text: "baza javob bermadi, tahrir yozilgan-yozilmagani nomaʼlum - hujjatni qayta oçib tekşiring, saqlaşni darhol takrorlamang"}
	case errors.As(err, new(*storage.CommitError)):
		return &editError{commit: commitRolledBack, err: fmt.Errorf("%w: %w", storage.ErrBusy, err),
			text: "tahrir yozilmadi, hujjat avvalgi holatida - qayta urining"}
	case errors.As(err, &te) && te.Waiting:
		return &editError{err: err, text: fmt.Sprintf("tahrir yozilmadi: hujjatdagi qoldiqlar bilan %s davomida boşqa amal işladi - birozdan keyin qayta urining", te.Limit)}
	case errors.As(err, &te):
		return &editError{advice: adviceRetryOrUnpost, err: err, text: fmt.Sprintf("tahrir yozilmadi: %s içida tugamadi, boşqalar kutib qolmasligi uçun töxtatildi. Takrorlansa hujjatni ötkazişdan çiqaring, özgartiring va qayta ötkazing", te.Limit)}
	case storage.TxRestartable(err):
		if !errors.Is(err, storage.ErrBusy) {
			err = fmt.Errorf("%w: %w", storage.ErrBusy, err)
		}
		return &editError{advice: adviceRetryOrUnpost, err: err, text: "tahrir yozilmadi: hujjatdagi qoldiqlarni boşqalar uzluksiz özgartirmoqda. Birozdan keyin qayta urining yoki hujjatni ötkazişdan çiqarib, özgartirib, qayta ötkazing"}
	case errors.Is(err, storage.ErrBusy): // SQLite: yozuvçi örni boşamadi (busy_timeout)
		return &editError{err: err, text: "tahrir yozilmadi: baza boşqa amal bilan band - birozdan keyin qayta urining"}
	}
	return err
}

// editLanded - versiyasiz takror sörov: oldingisining COMMIT javobi yöqolgan edi va hujjat şundan beri özgargan - tahrir
// ikkinçi marta qöllanmasin. Versiyali sörovni versiyaning özi töxtatadi.
func (s *Server) editLanded(id string, now storage.Record) bool {
	was, ok := s.unsureEdits.Load(id)
	if !ok || was == recordVersion(now) {
		return false // baza hali bajarayotgan bölsa versiya tranzaksiya içida tutiladi (sameVersion)
	}
	s.unsureEdits.Delete(id) // mijozga aytildi: keyingi sörov ongli
	return true
}

func (s *Server) editOnce(ctx context.Context, plan *storage.TxPlan, doc *metadata.DocumentDef, id string, old storage.Record, header map[string]any, sections map[string][]map[string]any) (*posting.Result, time.Time, error) {
	eng, err := storage.BeginEngine(ctx, s.Store, plan)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer eng.Close()
	// Update formulalarni şu xaritalarga yozadi, keyingi uriniş esa asl qiymatlardan boşlanadi.
	rows := make(map[string][]map[string]any, len(sections))
	for sec, list := range sections {
		rows[sec] = make([]map[string]any, len(list))
		for i, row := range list {
			rows[sec][i] = mergeFields(row, nil)
		}
	}
	res, period, err := s.editIn(eng.Context(ctx), eng, doc, id, old, mergeFields(header, nil), rows)
	if err != nil {
		return nil, time.Time{}, eng.Why(err)
	}
	err = eng.Commit(ctx)
	if ce := (*storage.CommitError)(nil); errors.As(err, &ce) {
		err = s.commitOutcome(ctx, ce, func(ctx context.Context) (bool, error) {
			now, err := s.fetchHeader(ctx, doc, id)
			return err == nil && recordVersion(now) == recordVersion(old), err
		})
	}
	return res, period, err
}

const commitStatusWait = 5 * time.Second

// commitOutcome - COMMIT javobi kelmadi yoki xato: yakuni tranzaksiya raqami böyiça söraladi. nil - yozilgan, ce -
// yozilmagan, errCommitUnknown - bilib bölmadi. untouched - raqami yöq ombor (SQLite) uçun: hujjat avvalgi versiyasidami;
// bu faqat COMMIT xato bilan qaytgan bölsa dalil, hali ketayotgani esa keyin ham yozilişi mumkin.
func (s *Server) commitOutcome(ctx context.Context, ce *storage.CommitError, untouched func(context.Context) (bool, error)) error {
	wait := commitStatusWait
	if s.editTest.status > 0 {
		wait = s.editTest.status
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	unknown := fmt.Errorf("%w: %w", errCommitUnknown, ce)
	st, ok := s.Store.(storage.TxStatuser)
	byID := ok && ce.TxID != ""
	if !byID && ce.Pending {
		return unknown
	}
	outcome := make(chan error, 1)
	go func() { // alohida: aloqa uzilgan bölsa drayver muddatga ham qaramaydi
		for {
			if !byID {
				if same, err := untouched(ctx); err == nil {
					if same {
						outcome <- ce
					} else {
						outcome <- unknown
					}
					return
				}
			} else if committed, running, known, err := st.TxStatus(ctx, ce.TxID); err == nil && !running {
				switch {
				case committed:
					slog.Warn("COMMIT javobi yöqoldi, tranzaksiya yozilgan", "txid", ce.TxID, "err", ce.Err)
					outcome <- nil
				case known:
					outcome <- ce
				default:
					outcome <- unknown
				}
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
	}()
	select {
	case err := <-outcome:
		return err
	case <-ctx.Done():
		return unknown
	}
}

// editIn - tahrirning hamma qadami eng ustida; ctx - uning konteksti (eng.Context).
func (s *Server) editIn(ctx context.Context, eng *storage.TxEngine, doc *metadata.DocumentDef, id string, old storage.Record, header map[string]any, sections map[string][]map[string]any) (*posting.Result, time.Time, error) {
	fail := func(err error) (*posting.Result, time.Time, error) { return nil, time.Time{}, err }
	// Eski harakatlar (non_negative registrlar): bekor qiliş ularni tekşiruvsiz öçiradi, yakuniy ötkaziş esa yangi minus eski
	// taʼsirni tekşiradi (posting.WithReplaced).
	replaced := map[string][]storage.Record{}
	for _, rd := range doc.PostRegisterDefs() {
		if len(rd.NonNegativeRules()) == 0 {
			continue
		}
		recs, err := eng.Find(ctx, storage.Query{Table: postgres.RegisterTable(rd.Name), Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}})
		if err != nil {
			return fail(err)
		}
		if len(recs) > 0 {
			replaced[rd.Name] = recs
		}
	}
	sameVersion := func(fields map[string]any) error { // orada özgargan bölsa - uning işi yöqolmasin
		if v, _ := fields["version"].(int64); v != recordVersion(old) {
			return storage.ErrStaleState
		}
		return nil
	}
	uctx := document.WithRowCheck(document.WithLaterAsSequence(document.WithoutBalanceCheck(ctx)), sameVersion)
	if err := document.Unpost(uctx, eng, doc, id); err != nil {
		return fail(err)
	}
	if s.editPause != nil {
		s.editPause()
	}
	if err := document.Update(ctx, eng, doc, id, header, sections); err != nil {
		return fail(err)
	}
	if s.editWritten != nil {
		s.editWritten()
	}
	rec, err := fetchHeaderFrom(ctx, eng, doc, id)
	if err != nil {
		return fail(err)
	}
	rows, err := fetchSectionsFrom(ctx, eng, doc, id)
	if err != nil {
		return fail(err)
	}
	if err := checkComplete(ctx, doc, rec.Fields, rows); err != nil {
		return fail(err)
	}
	period, _ := rec.Fields[metadata.DocumentDateColumn].(time.Time)
	if period.IsZero() {
		return fail(fmt.Errorf("hujjat sanasi yo'q"))
	}
	if externalMissing(doc, rec.Fields) {
		return fail(externalEditError(doc))
	}
	approved, err := approvalCheck(ctx, doc, id, rec.Fields, rows, period)
	if err != nil {
		return fail(err)
	}
	in := posting.Input{Document: doc, DocumentID: id, Period: period, Operative: isOperative(period, s.now()),
		Header: rec.Fields, Sections: rows, ExpectVersion: recordVersion(rec)}
	in.CheckPast = pastCheckOf(ctx) != nil && !in.Operative
	if approved != nil {
		in.Check = func(ctx context.Context, tx storage.Tx) error {
			return approvalPostedError(doc, checkInTx(ctx, tx, approved))
		}
	}
	res, err := posting.PostDocument(posting.WithReplaced(ctx, replaced), s.reg(), eng, in)
	if err != nil {
		return fail(err)
	}
	document.MarkSequence(ctx, eng, doc, id)
	return res, period, nil
}
