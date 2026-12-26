package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	"github.com/Debetuz/irmoqdev/storage"
)

// Obyekt tarixi (2026-12-01; 1C "История изменений"): hujjat va ma'lumotnoma elementi ustidagi muvaffaqiyatli
// amallar `irmoq_events`ga yoziladi (kim, qachon, nima). Yozish xatosi asosiy amalni buzmaydi (logga).
//
//	GET /api/v1/history/{kind}/{name}/{id}   kind: catalog | document — obyektni o'qish ruxsati bilan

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

// logged — handler muvaffaqiyatli (2xx) tugasa tarixga yozadi. action: create | update | post | unpost | mark | state
// (yoki state_off - marshrutdan tashqari o'tish, B71).
func (s *Server) logged(kind, action string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		el, ok := s.Store.(storage.EventLog)
		if !ok {
			rec := &historyRecorder{ResponseWriter: w}
			next(rec, r)
			if rec.status >= 200 && rec.status <= 299 && r.PathValue("id") != "" {
				s.publishLogged(r, kind, action, r.PathValue("id"))
			}
			return
		}
		var reqBody []byte
		if r.Body != nil && (action == "mark" || action == "state" || action == "post") {
			reqBody, _ = io.ReadAll(io.LimitReader(r.Body, 1<<20))
			r.Body = io.NopCloser(bytes.NewReader(reqBody))
		}
		rec := &historyRecorder{ResponseWriter: w}
		next(rec, r)
		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		if rec.status < 200 || rec.status > 299 {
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
		if err := el.AppendEvent(r.Context(), ev); err != nil {
			slog.Warn("tarixga yozib bo'lmadi", "object", ev.Object, "id", ev.ObjectID, "err", err)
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
	if evs == nil {
		evs = []storage.ObjectEvent{}
	}
	writeJSON(w, http.StatusOK, evs)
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
