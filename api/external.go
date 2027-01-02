package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
)

// Ötkazişdan oldingi taşqi çaqiruv (K1, 2026-12-12; metadata/postexternal.go, docs/post_external.md).
//
// Holat `irmoq_settings` da (`external/<Hujjat>/<id>`): "pending" - so'rov yuborildi, natija hali yo'q yoki
// noma'lum. Pending turganda ötkaziş va yangi so'rov rad etiladi (409 external_unknown): taşqi tizim çekni
// çiqargan bo'lişi mumkin, qayta yuboriş ikkinçi çek beradi. Hal qiliş: .../external/reset (taşqi tizimda
// yöq - qayta yuboriş mumkin) yoki .../external/result (admin: natijani qöl bilan kiritiş).
//
//	server:  POST .../post -> prepare -> HTTP (server) -> finish -> natija sarlavhaga -> ötkaziş
//	client:  POST .../external/prepare -> {request} -> brauzer yuboradi -> POST .../external/finish -> POST .../post

var (
	errExternalUnknown = errors.New("taşqi tizim natijasi noma'lum")
	errExternalClient  = errors.New("bu hujjat taşqi tizimga brauzer orqali yuboriladi")
	errExternalLocked  = errors.New("taşqi tizim tasdiqlagan hujjat özgartirilmaydi")
	errExternalDone    = errors.New("taşqi çaqiruv allaqaçon bajarilgan")
	errExternalFailed  = errors.New("taşqi tizim rad etdi")
	errExternalResult  = errors.New("taşqi tizim tasdig'i qölda yozilmaydi")
)

const externalKeyPrefix = "external/"

type externalState struct {
	Status string `json:"status"` // pending
	At     string `json:"at"`
	User   string `json:"user"`
	URL    string `json:"url,omitempty"`
	Error  string `json:"error,omitempty"`
}

func externalKey(doc, id string) string { return externalKeyPrefix + doc + "/" + id }

func (s *Server) loadExternal(ctx context.Context, doc, id string) (*externalState, error) {
	ss, err := s.settingsStore()
	if err != nil {
		return nil, err
	}
	v, ok, err := ss.Setting(ctx, externalKey(doc, id))
	if err != nil || !ok || v == "" {
		return nil, err
	}
	st := &externalState{}
	if err := json.Unmarshal([]byte(v), st); err != nil {
		return nil, fmt.Errorf("taşqi çaqiruv holati buzilgan: %w", err)
	}
	return st, nil
}

func (s *Server) saveExternal(ctx context.Context, doc, id string, st *externalState) error {
	ss, err := s.settingsStore()
	if err != nil {
		return err
	}
	if st == nil {
		return ss.SetSetting(ctx, externalKey(doc, id), "")
	}
	b, _ := json.Marshal(st)
	return ss.SetSetting(ctx, externalKey(doc, id), string(b))
}

// externalEvent - row: natija yozilgan yoki rad etilgan hujjat maydonlari (hodisa hududi); nil - amal hujjatni öqimagan.
func (s *Server) externalEvent(ctx context.Context, doc *metadata.DocumentDef, id, action, user, detail string, row map[string]any) {
	if el, ok := s.Store.(storage.EventLog); ok {
		s.appendEventQuiet(ctx, el, storage.ObjectEvent{Kind: "document", Object: doc.Name, ObjectID: id, Action: action, User: user, Detail: detail,
			Scope: s.scopeOf(metadata.PermDocuments, doc.Name, row)})
	}
}

// externalBeforePost - ötkazişdan oldin (POST .../post, postStoredCtx). true - natija yangi yozildi (hujjatni
// qayta öqiş kerak). inScope (nil bölişi mumkin) - sörov yuborilişidan oldin öqilgan hujjat foydalanuvçi doirasidami.
func (s *Server) externalBeforePost(ctx context.Context, user string, doc *metadata.DocumentDef, id string, header map[string]any, inScope func(map[string]any) error) (bool, error) {
	pe := doc.PostExternal
	if !externalMissing(doc, header) {
		return false, nil
	}
	if pe.Transport == metadata.ExternalClient {
		return false, fmt.Errorf("%w: kassir ekrani (brauzer) orqali ötkazing", errExternalClient)
	}
	req, err := s.externalPrepare(ctx, user, doc, id, inScope)
	if err != nil {
		return false, err
	}
	if req == nil { // natija prepare'da (so'rovsiz)
		return true, nil
	}
	resp, err := s.externalSend(ctx, pe, req)
	if err != nil {
		s.markExternalError(ctx, doc, id, err.Error())
		return false, fmt.Errorf("%w: %v. Taşqi tizim jurnalini tekşiring: çek çiqqan bo'lsa natijani qöl bilan kiriting, çiqmagan bo'lsa \"qayta yuboriş\"", errExternalUnknown, err)
	}
	if _, err := s.externalFinish(ctx, user, doc, id, resp, nil); err != nil { // sörovni server özi yubordi: natija yozilişi şart
		return false, err
	}
	return true, nil
}

// externalResultInput - saqlaşda kelgan natija maydonlari (O125). Ularni faqat taşqi çaqiruv yozadi: aks holda foydalanuvçi
// belgini özi yozib, provayderga bormagan hujjatni ötkaza olardi. Özgarmagan qiymat header'dan olinadi (forma hamma maydonni
// yuboradi): şu orada yozilgan natijani eski böş qiymat bosib ketmaydi. Administrator özgartira oladi - qaytgan maydonlar
// tarixga yoziladi (externalManual). stored - bazadagi hujjat, yangisida nil. Foydalanuvçi öqiy olmaydigan maydon yoki hujjat
// solişturilmaydi: aks holda javob qiymat töğri topilganini aytib qöyardi.
func externalResultInput(p *principal, doc *metadata.DocumentDef, stored, header map[string]any) ([]string, error) {
	if doc.PostExternal == nil {
		return nil, nil
	}
	hidden := p.hiddenSet(metadata.PermDocuments, doc.Name)
	readable := stored == nil || p.scope(metadata.PermDocuments, doc.Name, metadata.ActionRead).matches(stored)
	var manual []string
	for _, f := range doc.PostExternal.ResultFields {
		v, ok := header[f]
		if !ok {
			continue
		}
		if readable && (stored == nil || !hidden[f]) && externalText(v) == externalText(storedField(stored, f)) {
			delete(header, f)
			continue
		}
		if p != nil && !p.Admin {
			return nil, fmt.Errorf("%w: Document.%s, %q", errExternalResult, doc.Name, f)
		}
		manual = append(manual, f)
	}
	return manual, nil
}

func externalText(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

// storedField - bazadan öqilgan yozuvdagi maydon: kaliti sxemadagi nom yoki ustun nomi (kiçik harf).
func storedField(row map[string]any, name string) any {
	if v, ok := row[name]; ok {
		return v
	}
	return row[strings.ToLower(name)]
}

// externalManual - administrator natijani oddiy saqlaşda özgartirdi: .../external/result dagi kabi tarixga yoziladi. was - yozuv
// özgartirgan qator, header - yozilgan maydonlar (before_write kiritilganini almaştirgan yoki olib taşlagan bölişi mumkin).
func (s *Server) externalManual(r *http.Request, doc *metadata.DocumentDef, id string, fields []string, was, header map[string]any) {
	res := map[string]string{}
	for _, f := range fields {
		if now := externalText(header[f]); now != externalText(storedField(was, f)) {
			res[f] = now
		}
	}
	if len(res) > 0 {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second) // hujjat yozilgan: mijoz uzilsa ham iz qoladi
		defer cancel()
		s.externalEvent(ctx, doc, id, "external_manual", principalName(r), externalDetail(res), mergeFields(was, header))
	}
}

// externalMissing - hujjat faqat taşqi tasdiq bilan ötkaziladi, tasdiq esa yöq.
func externalMissing(doc *metadata.DocumentDef, header map[string]any) bool {
	return doc.PostExternal != nil && !doc.PostExternal.Done(header)
}

// externalEditError - ötkazilgan hujjat tahririda taşqi tizimga sörov yuborilmaydi: u oçiq tranzaksiya içida bölardi, xato
// bölsa esa çek çiqib, tahrir bekor bölardi. Bunday hujjat post_external sxemaga qöşilgunça ötkazilgan yoki tasdiq
// maydonlari tahrirda böşatilgan.
func externalEditError(doc *metadata.DocumentDef) error {
	cause := fmt.Errorf("Document.%s: %w", doc.Name, posting.ErrAlreadyPosted)
	if doc.PostExternal.Transport == metadata.ExternalClient {
		cause = fmt.Errorf("Document.%s: %w", doc.Name, errExternalClient)
	}
	return &editError{advice: adviceUnpostFirst, text: "hujjatda taşqi tizim tasdig'i yöq - avval ötkazişni bekor qiling, özgartiring va qayta ötkazing: tasdiq şunda olinadi", err: cause}
}

// externalPrepare - holatni tekşiradi, prepare skriptini bajaradi va "pending" ni yozadi.
func (s *Server) externalPrepare(ctx context.Context, user string, doc *metadata.DocumentDef, id string, inScope func(map[string]any) error) (*businesslogic.ExternalRequest, error) {
	pe := doc.PostExternal
	s.externalMu.Lock()
	defer s.externalMu.Unlock()
	header, sections, err := s.fetchDocument(ctx, doc, id)
	if err != nil {
		return nil, err
	}
	if inScope != nil {
		if err := inScope(header.Fields); err != nil {
			return nil, err
		}
	}
	if posted, _ := header.Fields["posted"].(bool); posted {
		return nil, fmt.Errorf("%w: hujjat ötkazilgan", errExternalDone)
	}
	if pe.Done(header.Fields) {
		return nil, errExternalDone
	}
	if err := checkComplete(ctx, doc, header.Fields, sections); err != nil { // çek töliq bölmagan hujjatga çiqmasin
		return nil, err
	}
	if st, err := s.loadExternal(ctx, doc.Name, id); err != nil {
		return nil, err
	} else if st != nil && st.Status == "pending" {
		return nil, fmt.Errorf("%w: so'rov %s da yuborilgan (%s)", errExternalUnknown, st.At, st.User)
	}
	consts, err := s.externalConstants(ctx)
	if err != nil {
		return nil, err
	}
	req, res, err := businesslogic.RunExternalPrepare(s.reg(), pe.Prepare, s.externalHookContext(ctx, user, doc, id, header.Fields, sections, consts), pe.ResultFields)
	if err != nil {
		return nil, err
	}
	if res != nil { // natija so'rovsiz (sinov rejimi va h.k.)
		row, err := s.writeExternalResult(ctx, doc, id, res)
		if err != nil {
			return nil, err
		}
		s.externalEvent(ctx, doc, id, "external", user, externalDetail(res), row)
		return nil, nil
	}
	if err := s.externalURLAllowed(pe, req.URL); err != nil {
		return nil, err
	}
	st := &externalState{Status: "pending", At: s.now().UTC().Format(time.RFC3339), User: user, URL: req.URL}
	if err := s.saveExternal(ctx, doc.Name, id, st); err != nil {
		return nil, err
	}
	return req, nil
}

// externalFinish - finish skripti: reject - pending olinadi (taşqi tizim aniq rad etdi, qayta yuboriş xavfsiz);
// boşqa skript xatosi - pending qoladi (javob keldi, lekin tahlil qilinmadi: natija noma'lum). inScope - javobni brauzer olib kelgan:
// hujjat orada boşqa doiraga ötgan bölsa natija yozilmaydi, pending qoladi.
func (s *Server) externalFinish(ctx context.Context, user string, doc *metadata.DocumentDef, id string, resp businesslogic.ExternalResponse, inScope func(map[string]any) error) (map[string]string, error) {
	pe := doc.PostExternal
	header, sections, err := s.fetchDocument(ctx, doc, id)
	if err == nil && inScope != nil {
		err = inScope(header.Fields)
	}
	if err != nil {
		return nil, err
	}
	consts, err := s.externalConstants(ctx)
	if err != nil {
		return nil, err
	}
	res, err := businesslogic.RunExternalFinish(s.reg(), pe.Finish, s.externalHookContext(ctx, user, doc, id, header.Fields, sections, consts), resp, pe.ResultFields)
	if err != nil {
		if errors.Is(err, businesslogic.ErrRejected) {
			_ = s.saveExternal(ctx, doc.Name, id, nil)
			s.externalEvent(ctx, doc, id, "external_rejected", user, hookMessage(ctx, err), header.Fields)
			return nil, fmt.Errorf("%w: %w", errExternalFailed, err)
		}
		s.markExternalError(ctx, doc, id, err.Error())
		return nil, fmt.Errorf("%w: javob tahlil qilinmadi: %v", errExternalUnknown, err)
	}
	row, err := s.writeExternalResult(ctx, doc, id, res)
	if err != nil {
		return nil, err
	}
	s.externalEvent(ctx, doc, id, "external", user, externalDetail(res), row)
	return res, nil
}

// writeExternalResult - natijani hujjatga yozadi; row - yozilgan hujjat maydonlari.
func (s *Server) writeExternalResult(ctx context.Context, doc *metadata.DocumentDef, id string, res map[string]string) (row map[string]any, err error) {
	patch := map[string]any{}
	for k, v := range res {
		patch[k] = v
	}
	uctx := document.WithRowCheck(ctx, func(fields map[string]any) error {
		row = mergeFields(fields, patch)
		return nil
	})
	if err := document.Update(uctx, s.Store, doc, id, patch, nil); err != nil {
		return nil, err
	}
	return row, s.saveExternal(ctx, doc.Name, id, nil)
}

func (s *Server) markExternalError(ctx context.Context, doc *metadata.DocumentDef, id, msg string) {
	st, err := s.loadExternal(ctx, doc.Name, id)
	if err != nil || st == nil {
		return
	}
	st.Error = msg
	_ = s.saveExternal(ctx, doc.Name, id, st)
}

func externalDetail(res map[string]string) string {
	var parts []string
	for _, k := range sortedKeys(res) {
		parts = append(parts, k+"="+res[k])
	}
	return strings.Join(parts, ", ")
}

// externalHookContext - prepare va finish ötkazişning bir qismi: ötkaziş skripti kabi qator çeklovisiz öqiydi (rls_script.go).
func (s *Server) externalHookContext(ctx context.Context, user string, doc *metadata.DocumentDef, id string, header map[string]any, sections map[string][]map[string]any, consts map[string]any) businesslogic.HookContext {
	return businesslogic.HookContext{
		Ctx: context.WithoutCancel(ctx), Name: "Document." + doc.Name, Fields: doc.HeaderFields, Object: header, SectionDefs: doc.TabularSections,
		Sections: sections, ID: id, User: user, Query: s.scriptQueryPrivileged(ctx), QueryPrivileged: s.scriptQueryPrivileged(ctx), Constants: consts,
	}
}

func (s *Server) externalConstants(ctx context.Context) (map[string]any, error) {
	r := (&http.Request{}).WithContext(ctx)
	return s.scriptConstants(r)
}

// externalURLAllowed - server: app.yaml http_allowed_domains yoki şu kompyuter (127.0.0.1, localhost);
// client: faqat şu kompyuter (brauzer boşqa manzilga yuboriladigan "proksi" bo'lib qolmasin).
func (s *Server) externalURLAllowed(pe *metadata.PostExternalDef, raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("post_external: url noto'g'ri: %w", err)
	}
	host := strings.ToLower(u.Hostname())
	loopback := host == "localhost"
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		loopback = true
	}
	if loopback {
		return nil
	}
	if pe.Transport == metadata.ExternalClient {
		return fmt.Errorf("post_external: transport client - faqat 127.0.0.1 yoki localhost manziliga (%s emas)", host)
	}
	if app := s.reg().App; app != nil {
		for _, d := range app.HTTPAllowedDomains {
			if host == d || strings.HasSuffix(host, "."+d) {
				return nil
			}
		}
	}
	return fmt.Errorf("post_external: %q app.yaml http_allowed_domains ro'yxatida yo'q", host)
}

func (s *Server) externalSend(ctx context.Context, pe *metadata.PostExternalDef, req *businesslogic.ExternalRequest) (businesslogic.ExternalResponse, error) {
	cctx, cancel := context.WithTimeout(ctx, pe.Timeout)
	defer cancel()
	hr, err := http.NewRequestWithContext(cctx, req.Method, req.URL, bytes.NewBufferString(req.Body))
	if err != nil {
		return businesslogic.ExternalResponse{}, err
	}
	for k, v := range req.Headers {
		hr.Header.Set(k, v)
	}
	client := s.ExternalHTTP
	if client == nil {
		client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	resp, err := client.Do(hr)
	if err != nil {
		return businesslogic.ExternalResponse{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return businesslogic.ExternalResponse{}, err
	}
	return businesslogic.ExternalResponse{Status: resp.StatusCode, Body: body}, nil
}

// externalLocked - natija yozilgan va lock: true bo'lsa tahrir, bekor qiliş, öçiriş belgisi rad etiladi.
func (s *Server) externalLocked(ctx context.Context, doc *metadata.DocumentDef, id string) error {
	pe := doc.PostExternal
	if pe == nil || !pe.Lock {
		return nil
	}
	header, _, err := s.fetchDocument(ctx, doc, id)
	if err != nil {
		return nil // topilmasa asosiy amal özi xato beradi
	}
	if pe.Done(header.Fields) {
		return fmt.Errorf("%w: xatoni qaytariş hujjati bilan tuzating", errExternalLocked)
	}
	return nil
}

func (s *Server) externalDoc(w http.ResponseWriter, r *http.Request) (*metadata.DocumentDef, string, bool) {
	doc, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return nil, "", false
	}
	if doc.PostExternal == nil {
		writeError(w, fmt.Errorf("%w: %s hujjatida post_external yo'q", storage.ErrNotFound, doc.Name))
		return nil, "", false
	}
	return doc, r.PathValue("id"), true
}

// GET .../external - {status: none|pending|done, transport, result, pending}.
func (s *Server) handleExternalGet(w http.ResponseWriter, r *http.Request) {
	doc, id, ok := s.externalDoc(w, r)
	if !ok {
		return
	}
	st, err := s.loadExternal(r.Context(), doc.Name, id)
	if err != nil {
		writeError(w, err)
		return
	}
	header, _, err := s.fetchDocument(r.Context(), doc, id) // oxirgi öqiş: qator doirasi aynan shu maydonlarda
	if err == nil {
		err = rowReadable(r, metadata.PermDocuments, doc.Name, header.Fields)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	out := map[string]any{"status": "none", "transport": doc.PostExternal.Transport}
	result := map[string]any{}
	for _, f := range doc.PostExternal.ResultFields {
		result[f] = header.Fields[f]
	}
	out["result"] = maskMap(result, s.hiddenFor(r, metadata.PermDocuments, doc.Name))
	switch {
	case doc.PostExternal.Done(header.Fields):
		out["status"] = "done"
	case st != nil && st.Status == "pending":
		out["status"] = "pending"
		out["pending"] = st
	}
	writeJSON(w, http.StatusOK, out)
}

// POST .../external/prepare - client transport: so'rovni qaytaradi, brauzer uni yuboradi.
func (s *Server) handleExternalPrepare(w http.ResponseWriter, r *http.Request) {
	doc, id, ok := s.externalDoc(w, r)
	if !ok {
		return
	}
	if doc.PostExternal.Transport != metadata.ExternalClient {
		writeError(w, fmt.Errorf("transport server - so'rovni server özi yuboradi (POST .../post)"))
		return
	}
	req, err := s.externalPrepare(r.Context(), principalName(r), doc, id, s.rowCheck(r, metadata.PermDocuments, doc.Name))
	if err != nil {
		writeError(w, err)
		return
	}
	if req == nil { // natija so'rovsiz yozildi - brauzer hech narsa yubormaydi
		writeJSON(w, http.StatusOK, map[string]any{"done": true})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"request": req, "timeout_ms": doc.PostExternal.Timeout.Milliseconds()})
}

// POST .../external/finish {status, body} yoki {error} - brauzer olgan javob.
func (s *Server) handleExternalFinish(w http.ResponseWriter, r *http.Request) {
	doc, id, ok := s.externalDoc(w, r)
	if !ok {
		return
	}
	if doc.PostExternal.Transport != metadata.ExternalClient { // aks holda nomaʼlum natijani istalgan "javob" bilan yopiş mumkin edi
		writeError(w, fmt.Errorf("transport server - javobni server özi oladi (POST .../post)"))
		return
	}
	var req struct {
		Status int    `json:"status"`
		Body   string `json:"body"`
		Error  string `json:"error"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	st, err := s.loadExternal(r.Context(), doc.Name, id)
	if err != nil {
		writeError(w, err)
		return
	}
	if st == nil || st.Status != "pending" {
		writeError(w, fmt.Errorf("avval .../external/prepare"))
		return
	}
	if req.Error != "" {
		s.markExternalError(r.Context(), doc, id, req.Error)
		writeError(w, fmt.Errorf("%w: %s. Taşqi tizim jurnalini tekşiring", errExternalUnknown, req.Error))
		return
	}
	res, err := s.externalFinish(r.Context(), principalName(r), doc, id, businesslogic.ExternalResponse{Status: req.Status, Body: []byte(req.Body)}, s.rowCheck(r, metadata.PermDocuments, doc.Name))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": maskMap(res, s.hiddenFor(r, metadata.PermDocuments, doc.Name))})
}

// POST .../external/reset - "taşqi tizimda bu so'rov bo'yiça hech narsa yöq": pending olinadi, qayta yuboriş mumkin.
func (s *Server) handleExternalReset(w http.ResponseWriter, r *http.Request) {
	doc, id, ok := s.externalDoc(w, r)
	if !ok {
		return
	}
	st, err := s.loadExternal(r.Context(), doc.Name, id)
	if err != nil {
		writeError(w, err)
		return
	}
	if st == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := s.saveExternal(r.Context(), doc.Name, id, nil); err != nil {
		writeError(w, err)
		return
	}
	s.externalEvent(r.Context(), doc, id, "external_reset", principalName(r), st.At+" "+st.Error, nil)
	w.WriteHeader(http.StatusNoContent)
}

// POST .../external/result {maydon: qiymat} - faqat admin: taşqi tizimda çek bor, javob yetib kelmagan.
func (s *Server) handleExternalResult(w http.ResponseWriter, r *http.Request) {
	doc, id, ok := s.externalDoc(w, r)
	if !ok {
		return
	}
	var fields map[string]string
	if err := decodeJSON(r, &fields); err != nil {
		writeError(w, err)
		return
	}
	allowed := map[string]bool{}
	for _, f := range doc.PostExternal.ResultFields {
		allowed[f] = true
	}
	res := map[string]string{}
	filled := false
	for k, v := range fields {
		if !allowed[k] {
			writeError(w, fmt.Errorf("%q - result_fields'da yo'q", k))
			return
		}
		res[k] = strings.TrimSpace(v)
		if res[k] != "" {
			filled = true
		}
	}
	if !filled {
		writeError(w, fmt.Errorf("kamida bitta natija maydoni kerak"))
		return
	}
	header, _, err := s.fetchDocument(r.Context(), doc, id)
	if err != nil {
		writeError(w, err)
		return
	}
	if doc.PostExternal.Done(header.Fields) {
		writeError(w, errExternalDone)
		return
	}
	row, err := s.writeExternalResult(r.Context(), doc, id, res)
	if err != nil {
		writeError(w, err)
		return
	}
	s.externalEvent(r.Context(), doc, id, "external_manual", principalName(r), externalDetail(res), row)
	writeJSON(w, http.StatusOK, map[string]any{"result": res})
}
