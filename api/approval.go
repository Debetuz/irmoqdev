package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Kelishuv (согласование, 2026-12-07; sxema: metadata/approval.go).
//
//	GET  /api/v1/documents/{name}/{id}/approval          holat (qadamlar, kim qaror qila oladi)
//	POST /api/v1/documents/{name}/{id}/approval/submit   kelishuvga yuborish (hujjatni yozish huquqi)
//	POST /api/v1/documents/{name}/{id}/approval/decide   {"decision": "approve"|"reject", "comment", "version"} - joriy qadam
//	                                                     roli; version - qaror qiluvçi körgan hujjat versiyasi (forma yuboradi)
//	GET  /api/v1/approvals                               menga kelgan (joriy qadam roli menda) kelishuvlar
//
// Holat irmoq_settings'da (`approval/<Hujjat>/<id>` -> JSON), har amal irmoq_events tarixiga yoziladi. Qadamlar
// ketma-ket; `when` sharti bajarilmagan qadam yuborishda o'tkazib yuboriladi. Kelişuv hujjatning yuborilgan mazmuniga
// bog'langan (approval_print.go): mazmun özgarsa kutilayotgan yoki tugagan kelishuv bekor bo'ladi. `require_for_post: true` -
// hujjat faqat kelişilgan mazmuni bilan ötkaziladi (409 approval_required, approval_changed, approval_posted). Bitta jarayon
// ichida approvalMu bilan ketma-ketlashtiriladi (ikki kelishuvchi bir vaqtda bossa ham qadam bir marta yopiladi).

var (
	errApprovalRequired = errors.New("hujjat kelishilmagan")
	errApprovalChanged  = errors.New("hujjat tasdiqlangandan keyin özgargan, qayta yuboring")
	errApprovalPosted   = errors.New("bu özgariş tasdiqlanmagan: ötkazişni bekor qiling, özgartiring va qayta yuboring")
	errApprovalState    = errors.New("kelishuv holati bu amalga mos emas")
	errApprovalRole     = errors.New("bu qadamni boshqa rol kelishadi")
)

const approvalKeyPrefix = "approval/"

type approvalStep struct {
	Name    string     `json:"name"`
	Role    string     `json:"role"`
	State   string     `json:"state"` // waiting | approved | rejected | skipped
	User    string     `json:"user,omitempty"`
	At      *time.Time `json:"at,omitempty"`
	Comment string     `json:"comment,omitempty"`
}

type approvalState struct {
	Round       int            `json:"round"`
	Status      string         `json:"status"` // "" (yuborilmagan) | pending | approved | rejected
	SubmittedBy string         `json:"submitted_by,omitempty"`
	SubmittedID string         `json:"submitted_id,omitempty"` // yuboruvçining hisob belgisi (UserEntry.ID); API javobida yöq
	SubmittedAt *time.Time     `json:"submitted_at,omitempty"`
	Print       string         `json:"print,omitempty"` // yuborilgan mazmunning izi (approval_print.go); API javobida yöq
	Reset       string         `json:"reset,omitempty"` // mazmun özgargani uçun bekor bölgan: oldingi Status
	Steps       []approvalStep `json:"steps"`
}

func approvalKey(doc, id string) string { return approvalKeyPrefix + doc + "/" + id }

func (st *approvalState) current() int {
	if st.Status != "pending" {
		return -1
	}
	for i, s := range st.Steps {
		if s.State == "waiting" {
			return i
		}
	}
	return -1
}

func (s *Server) settingsStore() (storage.SettingsStore, error) {
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		return nil, fmt.Errorf("bu ombor kelishuvni saqlay olmaydi (sozlamalar jadvali yo'q)")
	}
	return ss, nil
}

func (s *Server) loadApproval(ctx context.Context, doc, id string) (*approvalState, error) {
	ss, err := s.settingsStore()
	if err != nil {
		return nil, err
	}
	return readApproval(ctx, ss, doc, id)
}

func readApproval(ctx context.Context, ss storage.SettingsStore, doc, id string) (*approvalState, error) {
	v, ok, err := ss.Setting(ctx, approvalKey(doc, id))
	if err != nil {
		return nil, err
	}
	st := &approvalState{Steps: []approvalStep{}}
	if ok && v != "" {
		if err := json.Unmarshal([]byte(v), st); err != nil {
			return nil, fmt.Errorf("kelishuv holati buzilgan: %w", err)
		}
	}
	return st, nil
}

func (s *Server) saveApproval(ctx context.Context, doc, id string, st *approvalState) error {
	ss, err := s.settingsStore()
	if err != nil {
		return err
	}
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return ss.SetSetting(ctx, approvalKey(doc, id), string(b))
}

func hasRole(p *principal, role string) bool {
	if p == nil || p.Admin {
		return true
	}
	for _, r := range p.Roles {
		if strings.EqualFold(r, role) {
			return true
		}
	}
	return false
}

func (s *Server) approvalDoc(w http.ResponseWriter, r *http.Request) (*metadata.DocumentDef, string, bool) {
	doc, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return nil, "", false
	}
	if doc.Approval == nil {
		writeError(w, fmt.Errorf("%w: Document.%s uchun kelishuv e'lon qilinmagan", storage.ErrNotFound, doc.Name))
		return nil, "", false
	}
	return doc, r.PathValue("id"), true
}

func (s *Server) approvalJSON(r *http.Request, doc *metadata.DocumentDef, st *approvalState) map[string]any {
	p := principalOf(r)
	cur := st.current()
	steps := make([]map[string]any, len(st.Steps))
	for i, sp := range st.Steps {
		m := map[string]any{"name": sp.Name, "role": sp.Role, "state": sp.State, "user": sp.User, "comment": sp.Comment, "synonyms": nil}
		if sp.At != nil {
			m["at"] = *sp.At
		}
		for _, ds := range doc.Approval.Steps {
			if ds.Name == sp.Name {
				m["synonyms"] = synJSON(ds.Synonyms)
			}
		}
		steps[i] = m
	}
	out := map[string]any{"status": st.Status, "round": st.Round, "steps": steps, "require_for_post": doc.Approval.RequireForPost,
		"changed":    st.changed(), // mazmun kelişilgandan keyin özgargan
		"can_submit": st.Status != "pending" && st.Status != "approved" && p.can(metadata.PermDocuments, doc.Name, metadata.ActionWrite),
		"can_decide": cur >= 0 && hasRole(p, st.Steps[cur].Role), "submitted_by": st.SubmittedBy}
	if st.SubmittedAt != nil {
		out["submitted_at"] = *st.SubmittedAt
	}
	return out
}

func (s *Server) handleApprovalGet(w http.ResponseWriter, r *http.Request) {
	doc, id, ok := s.approvalDoc(w, r)
	if !ok {
		return
	}
	header, sections, err := s.fetchDocument(r.Context(), doc, id)
	if err != nil {
		writeError(w, err)
		return
	}
	st, _, err := s.boundApproval(r.Context(), doc, id, header, sections)
	if err != nil {
		writeError(w, err)
		return
	}
	// Izohlar hujjatdan keyin, alohida öqildi: şu orada hujjat boşqa doiraga ötgan bölsa, yangi doiradagi izoh berilmaydi.
	ok, err = s.checkRowAccess(r.Context(), principalOf(r), routeNeed{group: metadata.PermDocuments, object: doc.Name, action: metadata.ActionRead}, id)
	if err == nil && !ok {
		err = errRowClosed
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.approvalJSON(r, doc, st))
}

func (s *Server) handleApprovalSubmit(w http.ResponseWriter, r *http.Request) {
	doc, id, ok := s.approvalDoc(w, r)
	if !ok {
		return
	}
	header, sections, err := s.fetchDocument(r.Context(), doc, id)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.rowCheck(r, metadata.PermDocuments, doc.Name)(header.Fields); err != nil {
		writeError(w, err)
		return
	}
	if posted, _ := header.Fields["posted"].(bool); posted {
		writeError(w, fmt.Errorf("%w: o'tkazilgan hujjat kelishuvga yuborilmaydi", errApprovalState))
		return
	}
	if del, _ := header.Fields["deleted"].(bool); del {
		writeError(w, fmt.Errorf("%w: o'chirishga belgilangan hujjat", errApprovalState))
		return
	}
	if err := checkComplete(r.Context(), doc, header.Fields, sections); err != nil {
		writeError(w, err)
		return
	}
	s.approvalMu.Lock()
	defer s.approvalMu.Unlock()
	st, print, err := s.boundApproval(r.Context(), doc, id, header, sections)
	if err != nil {
		writeError(w, err)
		return
	}
	if st.Status == "pending" || st.Status == "approved" {
		writeError(w, fmt.Errorf("%w: kelishuv allaqachon %s", errApprovalState, st.Status))
		return
	}
	now := time.Now().UTC()
	st.Round++
	st.Print, st.Reset = print, "" // qadamlar şartlari ham şu mazmundan hisoblanadi
	st.SubmittedBy, st.SubmittedID, st.SubmittedAt = "", "", &now
	if p := principalOf(r); p != nil {
		st.SubmittedBy, st.SubmittedID = p.Name, p.id
	}
	st.Steps = []approvalStep{}
	for _, ds := range doc.Approval.Steps {
		state := "waiting"
		if len(ds.When) > 0 && !metadata.ConditionsMet(ds.When, header.Fields, doc.HeaderFields) {
			state = "skipped"
		}
		st.Steps = append(st.Steps, approvalStep{Name: ds.Name, Role: ds.Role, State: state})
	}
	st.Status = "pending"
	if st.current() < 0 {
		st.Status = "approved" // birorta qadam kerak emas (shartlar bo'yicha)
	}
	if err := s.saveApproval(r.Context(), doc.Name, id, st); err != nil {
		writeError(w, err)
		return
	}
	s.approvalEvent(r.Context(), doc, header, "approval_submit", principalName(r), fmt.Sprintf("round %d", st.Round))
	s.approvalNotify(doc, id, st)
	writeJSON(w, http.StatusOK, s.approvalJSON(r, doc, st))
}

type approvalDecision struct {
	Decision string `json:"decision"`
	Comment  string `json:"comment"`
	Version  int64  `json:"version"` // 0 - tekşirilmaydi (forma har doim yuboradi)
}

func (s *Server) handleApprovalDecide(w http.ResponseWriter, r *http.Request) {
	doc, id, ok := s.approvalDoc(w, r)
	if !ok {
		return
	}
	var req approvalDecision
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if req.Decision != "approve" && req.Decision != "reject" {
		writeError(w, fmt.Errorf("\"decision\" approve yoki reject bo'lishi kerak"))
		return
	}
	if len(req.Comment) > 2000 {
		writeError(w, fmt.Errorf("izoh juda uzun (2000 belgidan ko'p)"))
		return
	}
	header, sections, err := s.fetchDocument(r.Context(), doc, id)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.rowCheck(r, metadata.PermDocuments, doc.Name)(header.Fields); err != nil {
		writeError(w, err)
		return
	}
	if req.Version > 0 && req.Version != recordVersion(header) {
		writeError(w, fmt.Errorf("document: %s (%s): %w - hujjat siz oçganingizdan keyin özgargan, qayta oçing", doc.Name, id, storage.ErrStaleState))
		return
	}
	s.approvalMu.Lock()
	defer s.approvalMu.Unlock()
	st, _, err := s.boundApproval(r.Context(), doc, id, header, sections)
	if err != nil {
		writeError(w, err)
		return
	}
	cur := st.current()
	if cur < 0 {
		writeError(w, fmt.Errorf("%w: kutilayotgan qadam yo'q", errApprovalState))
		return
	}
	p := principalOf(r)
	if !hasRole(p, st.Steps[cur].Role) {
		writeError(w, fmt.Errorf("%w: %q qadamini %q roli kelishadi", errApprovalRole, st.Steps[cur].Name, st.Steps[cur].Role))
		return
	}
	now := time.Now().UTC()
	step := &st.Steps[cur]
	step.User, step.At, step.Comment = principalName(r), &now, strings.TrimSpace(req.Comment)
	action := "approval_approve"
	if req.Decision == "reject" {
		step.State, st.Status, action = "rejected", "rejected", "approval_reject"
	} else {
		step.State = "approved"
		if st.current() < 0 {
			st.Status = "approved"
		}
	}
	if err := s.saveApproval(r.Context(), doc.Name, id, st); err != nil {
		writeError(w, err)
		return
	}
	s.approvalEvent(r.Context(), doc, header, action, principalName(r), step.Name+": "+step.Comment)
	s.approvalNotify(doc, id, st)
	writeJSON(w, http.StatusOK, s.approvalJSON(r, doc, st))
}

// approvalEvent - header: qaror tekşirgan qator. Hodisa hududi undan olinadi, bazadan qayta öqilmaydi: orada hujjat boşqa hududga
// ötgan bölişi mumkin (O15).
func (s *Server) approvalEvent(ctx context.Context, doc *metadata.DocumentDef, header storage.Record, action, user, detail string) {
	if el, ok := s.Store.(storage.EventLog); ok {
		s.appendEventQuiet(ctx, el, storage.ObjectEvent{Kind: "document", Object: doc.Name, ObjectID: header.ID, Action: action, User: user,
			Detail: strings.TrimSpace(detail), Scope: s.scopeOf(metadata.PermDocuments, doc.Name, header.Fields)})
	}
}

// approvalNotify — jonli "approval" hodisasi: kutilayotgan bo'lsa joriy qadam roliga (so'rov), tugagan bo'lsa
// yuborgan hisobga (natija). Matn UI'da tarjima qilinadi.
func (s *Server) approvalNotify(doc *metadata.DocumentDef, id string, st *approvalState) {
	data := map[string]any{"document": doc.Name, "id": id, "status": st.Status}
	var filter func(p *principal) bool
	if cur := st.current(); cur >= 0 {
		role := st.Steps[cur].Role
		data["step"] = st.Steps[cur].Name
		filter = func(p *principal) bool {
			return p == nil || hasRole(p, role) && p.can(metadata.PermDocuments, doc.Name, metadata.ActionRead)
		}
	} else {
		name, id := st.SubmittedBy, st.SubmittedID
		filter = func(p *principal) bool { return p == nil || p.isAccount(name, id) }
	}
	s.live.publish(liveEvent{Type: "approval", Data: data, filter: filter})
}

// handleApprovalsMine — joriy qadami menga (rolimga) tegishli kutilayotgan kelishuvlar.
func (s *Server) handleApprovalsMine(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	sl, ok := s.Store.(storage.SettingsLister)
	if !ok {
		writeJSON(w, http.StatusOK, out)
		return
	}
	all, err := sl.AllSettings(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	p := principalOf(r)
	reg := s.reg()
	for k, v := range all {
		rest, ok := strings.CutPrefix(k, approvalKeyPrefix)
		if !ok || v == "" {
			continue
		}
		docName, id, ok := strings.Cut(rest, "/")
		doc := reg.Documents[docName]
		if !ok || doc == nil || doc.Approval == nil || !p.can(metadata.PermDocuments, docName, metadata.ActionRead) {
			continue
		}
		var st approvalState
		if json.Unmarshal([]byte(v), &st) != nil {
			continue
		}
		cur := st.current()
		if cur < 0 || !hasRole(p, st.Steps[cur].Role) {
			continue
		}
		item := map[string]any{"document": docName, "id": id, "step": st.Steps[cur].Name, "role": st.Steps[cur].Role, "submitted_by": st.SubmittedBy}
		if st.SubmittedAt != nil {
			item["submitted_at"] = *st.SubmittedAt
		}
		header, sections, err := s.fetchDocument(r.Context(), doc, id)
		if err != nil || rowReadable(r, metadata.PermDocuments, docName, header.Fields) != nil {
			continue // o'chirilgan yoki ko'rinmaydigan
		}
		if print, err := approvalPrint(doc, header.Fields, sections); err != nil || st.bind(print, doc.Approval.RequireForPost) {
			continue // yuborilgandan keyin özgargan: qayta yuborilmaguniça qaror kutmaydi
		}
		item["number"], item["date"] = header.Fields["number"], header.Fields[metadata.DocumentDateColumn]
		out = append(out, item)
		if len(out) >= 500 {
			break
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, _ := out[i]["submitted_at"].(time.Time)
		b, _ := out[j]["submitted_at"].(time.Time)
		return a.Before(b)
	})
	writeJSON(w, http.StatusOK, out)
}

// approvalMetaJSON — /metadata uchun: qadamlar (nom, sinonim, rol) va require_for_post; nil - kelishuvsiz.
func approvalMetaJSON(a *metadata.ApprovalDef) any {
	if a == nil {
		return nil
	}
	steps := make([]map[string]any, len(a.Steps))
	for i, s := range a.Steps {
		steps[i] = map[string]any{"name": s.Name, "role": s.Role, "synonyms": synJSON(s.Synonyms)}
	}
	return map[string]any{"require_for_post": a.RequireForPost, "steps": steps}
}
