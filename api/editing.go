package api

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Kim tahrirlayapti (2026-12-26, 0.59, soliştirmadagi D6). Ikki kişi bitta hujjatni oçib özgartirsa, ikkinçisi buni faqat
// saqlaşda "yozuv boşqa tomonidan özgartirilgan" xatosidan bilardi va kiritgani bekor ketardi. Endi forma oçilganda va
// oçiq turganda "hozir falonçi tahrirlamoqda" deyiladi.
//
//	POST /api/v1/documents/{name}/{id}/editing  {"state": "open" | "edit" | "leave"} -> {editors, rev}
//
// Bu blokirovka EMAS: saqlaşga xalaqit bermaydi, himoya avvalgidek versiya tekşiruvida (ErrStaleState). Şuning uçun
// brauzeri yopilib qolgan odam hujjatni hamma uçun qulflab qöymaydi.
//
// Röyxat jarayon xotirasida (live.go kabi, bitta server), bazaga yozilmaydi. Yozuv brauzer yorlig'iga tegişli: bitta
// yorliqda bitta forma. Yorliqning jonli oqimi uzilsa yozuv editGrace dan keyin özi ketadi.

const (
	editGrace    = 15 * time.Second
	maxEditing   = 1000
	maxDocIDLen  = 64
	editingEvent = "editing"
)

// tabKey - brauzer yorlig'i. Foydalanuvçi nomi kalitda: begona yorliq belgisini yuborib uning yozuvini özgartirib bölmasin.
type tabKey struct{ user, client string }

type tabForm struct {
	doc, id string
	since   time.Time // özgartira boşlagan payti; nol - şunçaki oçiq
	lost    time.Time // oqim uzilgan payti; nol - ulangan
}

type editorInfo struct {
	User  string    `json:"user,omitempty"` // boş - kirişsiz (oçiq) rejim
	Self  bool      `json:"self,omitempty"` // şu foydalanuvçining özi, boşqa oynada
	Since time.Time `json:"since"`
}

func keyOf(p *principal, client string) tabKey {
	if p == nil {
		return tabKey{client: client}
	}
	return tabKey{user: p.Name, client: client}
}

// editors - hujjatni özgartirayotgan boşqa yorliqlar (me dan taşqari), boşlagan payti böyiça. Çaqiruvçi h.mu ni uşlab turadi.
func (h *liveHub) editors(doc, id string, me tabKey) []editorInfo {
	out := []editorInfo{}
	for k, f := range h.forms {
		if k != me && f.doc == doc && f.id == id && !f.since.IsZero() {
			out = append(out, editorInfo{User: k.user, Self: k.user != "" && k.user == me.user, Since: f.since})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Since.Equal(out[j].Since) {
			return out[i].Since.Before(out[j].Since)
		}
		return out[i].User < out[j].User
	})
	return out
}

// tellEditors - şu hujjat formasi oçiq yorliqlarga yangi röyxat (öziga ham emas, begonaga ham emas). h.mu uşlangan.
func (h *liveHub) tellEditors(doc, id string, except tabKey) {
	h.editRev++
	for s := range h.subs {
		f := h.forms[s.key]
		if s.key == except || s.key.client == "" || f == nil || f.doc != doc || f.id != id {
			continue
		}
		b, err := json.Marshal(map[string]any{"document": doc, "id": id, "editors": h.editors(doc, id, s.key), "rev": h.editRev})
		if err != nil {
			continue
		}
		var allowed func() bool
		if h.rowGuard != nil {
			allowed = h.rowGuard(s.p, doc, id)
		}
		if allowed == nil {
			s.send(editingEvent, b)
			continue
		}
		go func() { // forma oçilgandan keyin hujjat boşqa doiraga ötgan bölişi mumkin; keçikkan eski xabarni UI rev böyiça taşlaydi
			if !allowed() {
				return
			}
			h.mu.Lock()
			defer h.mu.Unlock()
			if _, open := h.subs[s]; open {
				s.send(editingEvent, b)
			}
		}()
	}
}

// liveRowGuard - liveHub.rowGuard: huquq formani oçgandagidek (POST .../editing - yoziş).
func (s *Server) liveRowGuard(p *principal, doc, id string) func() bool {
	need := routeNeed{group: metadata.PermDocuments, object: doc, action: metadata.ActionWrite}
	if p == nil || p.scope(need.group, doc, need.action).unrestricted {
		return nil
	}
	return func() bool {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		ok, err := s.checkRowAccess(ctx, p, need, id)
		return ok && err == nil
	}
}

// setForm - yorliqda oçiq forma holati. Natija: hozir tahrirlayotgan boşqalar.
func (h *liveHub) setForm(key tabKey, doc, id, state string, now time.Time) ([]editorInfo, uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.check(nil)
	old := h.forms[key]
	same := old != nil && old.doc == doc && old.id == id
	switch {
	case state == "leave":
		if same { // yorliq boşqa hujjatga ötib ulgurgan bölsa, keçikkan "leave" uni öçirmasin
			h.dropForm(key)
		}
		return []editorInfo{}, h.editRev
	case !same:
		if old != nil {
			h.dropForm(key)
		}
		if len(h.forms) >= maxEditing { // röyxat töla: ogohlantiriş yöq, iş esa davom etadi
			return h.editors(doc, id, key), h.editRev
		}
		if h.forms == nil {
			h.forms = map[tabKey]*tabForm{}
		}
		old = &tabForm{doc: doc, id: id}
		h.forms[key] = old
		if !h.connected(key) { // oqimi yöq yorliq (uzilgan yoki hali ulanmagan)
			h.lose(key, old, now)
		}
	}
	if edit := state == "edit"; edit == old.since.IsZero() {
		old.since = time.Time{}
		if edit {
			old.since = now
		}
		h.tellEditors(doc, id, key)
	}
	return h.editors(doc, id, key), h.editRev
}

func (h *liveHub) dropForm(key tabKey) {
	f := h.forms[key]
	delete(h.forms, key)
	if f != nil && !f.since.IsZero() {
		h.tellEditors(f.doc, f.id, key)
	}
}

func (h *liveHub) connected(key tabKey) bool {
	for s := range h.subs {
		if s.key == key {
			return true
		}
	}
	return false
}

// lose - oqim uzildi: qayta ulanişga muhlat beriladi, ulanmasa yozuv öçadi.
func (h *liveHub) lose(key tabKey, f *tabForm, now time.Time) {
	f.lost = now
	grace := h.grace
	if grace == 0 {
		grace = editGrace
	}
	time.AfterFunc(grace, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.check(nil)
		if h.forms[key] == f && f.lost.Equal(now) {
			h.dropForm(key)
		}
	})
}

// POST /api/v1/documents/{name}/{id}/editing - yoziş huquqi va yozuvga kiriş withAuth'da tekşirilgan.
func (s *Server) handleDocumentEditing(w http.ResponseWriter, r *http.Request) {
	doc, ok := s.reg().Document(r.PathValue("name"))
	id, client := r.PathValue("id"), clientOf(r)
	var in struct {
		State string `json:"state"`
	}
	err := decodeJSON(r, &in)
	switch {
	case !ok:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "topilmadi", "code": "not_found"})
		return
	case err != nil || client == "" || len(id) > maxDocIDLen || (in.State != "open" && in.State != "edit" && in.State != "leave"):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": `kutilgan: {"state": "open" | "edit" | "leave"} va ` + clientHdr + " sarlavhasi"})
		return
	}
	key, id := keyOf(principalOf(r), client), strings.ToLower(id)
	list, rev := s.live.setForm(key, doc.Name, id, in.State, time.Now().UTC())
	// Hujjat withAuth tekşiruvidan keyin boşqa doiraga ötgan bölişi mumkin: röyxat unga berilmaydi, yorliq ham hisobdan çiqadi.
	if allowed := s.liveRowGuard(principalOf(r), doc.Name, id); allowed != nil && !allowed() {
		s.live.setForm(key, doc.Name, id, "leave", time.Now().UTC())
		writeError(w, errRowClosed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"editors": list, "rev": rev})
}
