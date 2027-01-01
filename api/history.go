package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Obyekt tarixi (2026-12-01; 1C "История изменений"): hujjat va ma'lumotnoma elementi ustidagi muvaffaqiyatli
// amallar `irmoq_events`ga yoziladi (kim, qachon, nima). Yozish xatosi asosiy amalni buzmaydi (logga).
//
//	GET /api/v1/history/{kind}/{name}/{id}   kind: catalog | document — obyektni o'qish ruxsati bilan, har hodisa esa
//	öz paytidagi qator doirasi bilan (visibleEvents)

// historyRecorder — status va (yaratishda id uchun) javob tanasini ushlaydi.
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

// replayed - saqlangan javob qaytdi (Idempotency-Key takrori): yangi amal bölmagan.
func replayed(w http.ResponseWriter) bool { return w.Header().Get(idemReplayHeader) != "" }

// logged — handler muvaffaqiyatli (2xx) tugasa tarixga yozadi. action: create | update | post | unpost | mark | state
// (yoki state_off - marshrutdan tashqari o'tish, B71).
func (s *Server) logged(kind, action string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		el, ok := s.Store.(storage.EventLog)
		if !ok {
			rec := &historyRecorder{ResponseWriter: w}
			next(rec, r)
			if rec.status >= 200 && rec.status <= 299 && r.PathValue("id") != "" && !replayed(w) {
				s.publishLogged(r, kind, action, r.PathValue("id"))
			}
			return
		}
		var reqBody []byte
		if r.Body != nil && (action == "mark" || action == "state" || action == "post") {
			reqBody, _ = io.ReadAll(io.LimitReader(r.Body, 1<<20))
			r.Body = io.NopCloser(bytes.NewReader(reqBody))
		}
		ctx, row := withActedRow(r.Context())
		r = r.WithContext(ctx)
		rec := &historyRecorder{ResponseWriter: w}
		next(rec, r)
		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		if rec.status < 200 || rec.status > 299 || replayed(w) {
			return
		}
		ev := storage.ObjectEvent{Kind: kind, Object: r.PathValue("name"), ObjectID: r.PathValue("id"), Action: action, User: storage.AuditUser(r.Context())}
		if ev.ObjectID == "" { // yaratish: id javobda
			var resp map[string]any
			if json.Unmarshal(rec.body.Bytes(), &resp) == nil {
				ev.ObjectID, _ = resp["id"].(string)
			}
		}
		var req map[string]any
		_ = json.Unmarshal(reqBody, &req)
		switch action {
		case "mark":
			if d, _ := req["deleted"].(bool); !d {
				ev.Action = "unmark"
			}
		case "state":
			// B71: javobdan - qaysi bosqichdan qaysiga; o'zgarishsiz chaqiruv yozilmaydi, marshrutdan tashqari o'tish
			// alohida amal (state_off) bo'lib qoladi ("qayerda qotib qoldi" hisobotida ko'rinadi).
			var resp struct {
				From     string `json:"from"`
				State    string `json:"state"`
				Changed  bool   `json:"changed"`
				OffRoute bool   `json:"off_route"`
			}
			if json.Unmarshal(rec.body.Bytes(), &resp) == nil && resp.State != "" {
				if !resp.Changed {
					return
				}
				ev.Detail = resp.From + " → " + resp.State
				if resp.OffRoute {
					ev.Action = "state_off"
				}
			} else {
				ev.Detail, _ = req["state"].(string)
			}
		case "post":
			ev.Detail, _ = req["period"].(string)
		}
		if ev.ObjectID == "" {
			return
		}
		s.publishLogged(r, kind, ev.Action, ev.ObjectID)
		ev.Scope = s.scopeOf(eventGroup(kind), s.canonicalName(eventGroup(kind), ev.Object), row.fields)
		s.appendEventQuiet(r.Context(), el, ev)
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

// actedRow - amal tasdiqlagan yozuv maydonlari, özgartirişdan keyingi holati (O15). Hodisaning hududi şundan olinadi:
// amal tugagandan keyin bazadan öqilsa, orada boşqa hududga ötgan yozuvning hodisasi begona hududga yozilardi.
type actedRow struct{ fields map[string]any }

type actedRowKey struct{}

func withActedRow(ctx context.Context) (context.Context, *actedRow) {
	row := &actedRow{}
	return context.WithValue(ctx, actedRowKey{}, row), row
}

// noteActedRow - oxirgi çaqiruv qoladi: tekşiruvdagi yozuvdan keyin yozilgan holati beriladi.
func noteActedRow(ctx context.Context, fields map[string]any) {
	if row, ok := ctx.Value(actedRowKey{}).(*actedRow); ok {
		row.fields = fields
	}
}

// appendEventQuiet - hodisani tarixga yozadi; xatosi asosiy amalni buzmaydi. Scope'ni amalning özi beradi (actedRow yoki
// scopeOf); berilmagan bölsa joriy yozuvdan olinadi.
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
