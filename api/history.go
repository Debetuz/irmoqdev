package api

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Obyekt tarixi (2026-12-01; 1C "История изменений"): hujjat va ma'lumotnoma elementi ustidagi muvaffaqiyatli
// amallar `irmoq_events`ga yoziladi (kim, qachon, nima). Hodisa obyektni özgartirgan tranzaksiyada yoziladi (2027-01-02,
// storage.LogAction): yozilmasa amal ham bekor. Obyekt qatoriga tegmaydigan amallar (fayl, kelişuv, taşqi tizim) hodisasi
// avvalgidek amaldan keyin (appendEventQuiet), xatosi faqat jurnalga.
//
//	GET /api/v1/history/{kind}/{name}/{id}   kind: catalog | document — obyektni o'qish ruxsati bilan, har hodisa esa
//	öz paytidagi qator doirasi bilan (visibleEvents)

// historyRecorder — javob kodini va (livePub: yaratishda id uchun) tanasini ushlaydi.
type historyRecorder struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (h *historyRecorder) WriteHeader(code int) {
	h.status = code
	h.ResponseWriter.WriteHeader(code)
}

func (h *historyRecorder) Unwrap() http.ResponseWriter { return h.ResponseWriter }

func (h *historyRecorder) Write(b []byte) (int, error) {
	if h.status == 0 {
		h.status = http.StatusOK
	}
	if h.body.Len() < 64<<10 {
		h.body.Write(b)
	}
	return h.ResponseWriter.Write(b)
}

// trackEvent - qaytgan kontekst bilan bajarilgan amal ev ni öz tranzaksiyasida yozadi (storage.WithEvent). Hudud yozilgan
// qatordan olinadi: amaldan keyin bazadan öqilsa, orada boşqa hududga ötgan yozuvning hodisasi begona hududga tuşardi (O15).
func (s *Server) trackEvent(ctx context.Context, ev storage.ObjectEvent) (context.Context, *storage.TrackedEvent, error) {
	if err := s.prepareEvents(ctx); err != nil {
		return ctx, nil, err
	}
	group := eventGroup(ev.Kind)
	object := s.canonicalName(group, ev.Object)
	te := &storage.TrackedEvent{ObjectEvent: ev, ScopeOf: func(row map[string]any) map[string]any { return s.scopeOf(group, object, row) }}
	return storage.WithEvent(ctx, te), te, nil
}

// prepareEvents - tarix jadvali tranzaksiyadan oldin.
func (s *Server) prepareEvents(ctx context.Context) error {
	if p, ok := s.Store.(storage.EventPreparer); ok {
		if err := p.EnsureEvents(ctx); err != nil {
			return fmt.Errorf("obyekt tarixi: %w", err)
		}
	}
	return nil
}

// eventInTx - hodisani obyektni özi yozayotgan kod tranzaksiyasida yozadi; prepareEvents oldinroq çaqirilgan.
func eventInTx(ctx context.Context, tx storage.Tx, ev storage.ObjectEvent) error {
	et, ok := tx.(storage.EventTx)
	if !ok {
		return nil
	}
	if err := et.AppendEvent(ctx, ev); err != nil {
		return fmt.Errorf("obyekt tarixi yozilmadi: %w", err)
	}
	return nil
}

// logged — handler amali tarixga yoziladi va muvaffaqiyatli (2xx) tugasa jonli hodisa yuboriladi. action: create | update | post
// | unpost | mark | state (yoki state_off - marshrutdan tashqari o'tish, B71). Obyekt özgarmagan bölsa hodisa yöq.
func (s *Server) logged(kind, action string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ev := storage.ObjectEvent{Kind: kind, Object: r.PathValue("name"), ObjectID: r.PathValue("id"), Action: action, User: storage.AuditUser(r.Context())}
		ctx, te, err := s.trackEvent(r.Context(), ev)
		if err != nil {
			writeError(w, err)
			return
		}
		r = r.WithContext(ctx)
		rec := &historyRecorder{ResponseWriter: w}
		next(rec, r)
		if rec.status <= 299 && te.Logged != nil && w.Header().Get(idemReplayHeader) == "" { // takror: hodisa bekor bölgan tranzaksiyada qolgan
			s.publishLogged(r, kind, te.Logged.Action, te.Logged.ObjectID)
		}
	}
}

// GET /api/v1/history/{kind}/{name}/{id}
func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	el, ok := s.Store.(storage.EventLog)
	if !ok {
		writeJSON(w, http.StatusOK, []storage.ObjectEvent{})
		return
	}
	kind := r.PathValue("kind")
	if kind != "catalog" && kind != "document" {
		writeError(w, errBadKind(kind))
		return
	}
	evs, err := el.ListEvents(r.Context(), kind, r.PathValue("name"), r.PathValue("id"), 200)
	if err != nil {
		writeError(w, err)
		return
	}
	evs = principalOf(r).visibleEvents(evs, eventGroup(kind), s.canonicalName(eventGroup(kind), r.PathValue("name")))
	if doc, ok := s.reg().Document(r.PathValue("name")); ok && kind == "document" && doc.PostExternal != nil {
		hidden := s.hiddenFor(r, metadata.PermDocuments, doc.Name)
		if slices.ContainsFunc(doc.PostExternal.ResultFields, func(f string) bool { return hidden[f] }) {
			for i := range evs {
				if strings.HasPrefix(evs[i].Action, "external") { // tafsilot - natija maydonlari qiymati (externalDetail)
					evs[i].Detail = ""
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, evs)
}

// visibleEvents - hodisalar öz paytidagi qator doirasi böyiça (0.61): begona doiradagisi berilmaydi, doirasi nomaʼlum
// eskisi tafsilotsiz beriladi. Joriy yozuv ruxsati (withAuth) yetarli emas: yozuv ilgari boşqa doirada bölgan bölişi yoki
// butunlay öçirilgan bölişi mumkin.
func (p *principal) visibleEvents(evs []storage.ObjectEvent, group, object string) []storage.ObjectEvent {
	sc := p.scope(group, object, metadata.ActionRead)
	out := make([]storage.ObjectEvent, 0, len(evs))
	for _, ev := range evs {
		if !sc.matches(ev.Scope) {
			if sc.decidable(ev.Scope) {
				continue
			}
			ev.Detail = ""
		}
		out = append(out, ev)
	}
	return out
}

func eventGroup(kind string) string {
	if kind == "catalog" {
		return metadata.PermCatalogs
	}
	return metadata.PermDocuments
}

// appendEventQuiet - hodisani tarixga yozadi; xatosi asosiy amalni buzmaydi. Scope'ni amalning özi beradi (scopeOf); berilmagan bölsa joriy yozuvdan olinadi.
func (s *Server) appendEventQuiet(ctx context.Context, el storage.EventLog, ev storage.ObjectEvent) {
	if ev.Scope == nil {
		ev.Scope = s.eventScope(ctx, ev)
	}
	if err := el.AppendEvent(ctx, ev); err != nil {
		slog.Warn("tarixga yozib bo'lmadi", "object", ev.Object, "id", ev.ObjectID, "err", err)
	}
}

// eventScope - yozuvning rollardagi qator qoidalari işlatadigan maydonlari. Qoida yöq obyektda sörov ham yöq.
func (s *Server) eventScope(ctx context.Context, ev storage.ObjectEvent) map[string]any {
	if ev.Kind != "catalog" && ev.Kind != "document" {
		return nil
	}
	group := eventGroup(ev.Kind)
	object := s.canonicalName(group, ev.Object)
	if len(s.rowRuleFields(group, object)) == 0 {
		return nil
	}
	return s.scopeOf(group, object, s.existingFields(ctx, group, object, ev.ObjectID))
}

// scopeOf - fields'dan faqat qator qoidalari maydonlari; nil - yozuv yoki qoida yöq.
func (s *Server) scopeOf(group, object string, fields map[string]any) map[string]any {
	if fields == nil {
		return nil
	}
	var out map[string]any
	for _, f := range s.rowRuleFields(group, object) {
		if out == nil {
			out = map[string]any{}
		}
		out[f], _ = rowField(fields, f)
	}
	return out
}

// rowRuleFields - obyekt uçun hamma rollarning qator qoidalaridagi maydonlar.
func (s *Server) rowRuleFields(group, object string) []string {
	var out []string
	for _, role := range s.reg().Roles {
		for _, rl := range role.RowRules(group, object) {
			if !containsStr(out, rl.Field) {
				out = append(out, rl.Field)
			}
		}
	}
	return out
}

type badKindError string

func (e badKindError) Error() string { return "tarix faqat catalog va document uchun: " + string(e) }

func errBadKind(k string) error { return badKindError(k) }

// publishLogged — B72: muvaffaqiyatli forma amali haqida jonli hodisa (o'tkazish/bekor qilishda registrlar ham).
func (s *Server) publishLogged(r *http.Request, kind, action, id string) {
	client := clientOf(r)
	s.publishChange(kind, r.PathValue("name"), id, action, client)
	if kind == "document" && (action == "post" || action == "unpost") {
		if doc, ok := s.reg().Document(r.PathValue("name")); ok {
			s.publishPosting(doc, client)
		}
	}
}
