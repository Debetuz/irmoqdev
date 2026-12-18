package api

// Veb-otladchik (B53, 2026-12-01): o'tkazish skripti yoki ishlovni Konfiguratordan qadamlab bajarish.
//
//	POST /api/v1/configurator/debug                  {kind: "document"|"processor", name, id, period, params,
//	                                                  breakpoints: [{line, condition}], stop_on_entry}
//	GET  /api/v1/configurator/debug/{sid}?since=N    holat (N dan yangi holat bo'lguncha 20 soniyagacha kutadi)
//	POST /api/v1/configurator/debug/{sid}/command    {op: "continue"|"step"|"stop"|"breakpoints", breakpoints}
//	POST /api/v1/configurator/debug/{sid}/eval       {expr} - faqat to'xtagan paytda
//
// Bajarish "quruq": hujjat harakatlari va ishlov yaratgan elementlar bazaga YOZILMAYDI, faqat natija
// sifatida ko'rsatiladi (posting.DebugRun, businesslogic.RunProcessor). Faqat admin (configurator/*).
// Sessiya businesslogic.DebugTimeout dan keyin yoki tugagach 10 daqiqada o'chiriladi.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
)

const debugMaxSessions = 8

var errDebugStopped = errors.New("otladka to'xtatildi")

// errDebugState - buyruq sessiya holatiga mos emas (409).
var errDebugState = errors.New("otladka holati")

type debugBreakpoint struct {
	Line      int    `json:"line"`
	Condition string `json:"condition,omitempty"`
}

type debugCmd struct {
	op    string
	expr  string
	reply chan debugEvalReply
}

type debugEvalReply struct {
	v   businesslogic.DebugVar
	err error
}

type debugSession struct {
	id     string
	source string
	cmds   chan debugCmd
	cancel context.CancelFunc
	ctx    context.Context

	mu       sync.Mutex
	changed  chan struct{} // holat o'zgarganda yopiladi va almashtiriladi
	version  int
	status   string // running | paused | done | error | stopped
	line     int
	vars     []businesslogic.DebugVar
	note     string
	errMsg   string
	result   any
	bps      map[int]string
	step     bool
	stopped  bool
	finished time.Time
}

func (d *debugSession) bump() { // d.mu ushlangan holda
	d.version++
	close(d.changed)
	d.changed = make(chan struct{})
}

func (d *debugSession) setBreakpoints(list []debugBreakpoint) {
	d.bps = map[int]string{}
	for _, b := range list {
		if b.Line > 0 {
			d.bps[b.Line] = strings.TrimSpace(b.Condition)
		}
	}
}

// Hit - businesslogic.Debugger: to'xtash kerakmi, kerak bo'lsa buyruq kelguncha kutadi.
func (d *debugSession) Hit(f businesslogic.DebugFrame) error {
	d.mu.Lock()
	if d.stopped {
		d.mu.Unlock()
		return errDebugStopped
	}
	cond, isBP := d.bps[f.Line]
	pause := d.step
	d.mu.Unlock()
	note := ""
	if !pause && isBP {
		if cond == "" {
			pause = true
		} else if _, truthy, err := f.Eval(cond); err != nil {
			pause, note = true, "shart hisoblanmadi: "+err.Error()
		} else {
			pause = truthy
		}
	}
	if !pause {
		return nil
	}
	d.mu.Lock()
	d.status, d.line, d.vars, d.note = "paused", f.Line, f.Vars, note
	d.bump()
	d.mu.Unlock()
	for {
		select {
		case <-d.ctx.Done():
			return errDebugStopped
		case c := <-d.cmds:
			switch c.op {
			case "eval":
				v, _, err := f.Eval(c.expr)
				c.reply <- debugEvalReply{v: v, err: err}
				continue
			case "stop":
				d.mu.Lock()
				d.stopped = true
				d.mu.Unlock()
				return errDebugStopped
			}
			d.mu.Lock()
			d.step = c.op == "step"
			d.status, d.note = "running", ""
			d.bump()
			d.mu.Unlock()
			return nil
		}
	}
}

func (d *debugSession) finish(result any, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case d.stopped || errors.Is(err, errDebugStopped):
		d.status = "stopped"
	case err != nil:
		d.status, d.errMsg = "error", err.Error()
	default:
		d.status, d.result = "done", result
	}
	d.line, d.vars = 0, nil
	d.finished = time.Now()
	d.bump()
}

func (d *debugSession) snapshot() map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	bps := make([]debugBreakpoint, 0, len(d.bps))
	for l, c := range d.bps {
		bps = append(bps, debugBreakpoint{Line: l, Condition: c})
	}
	sort.Slice(bps, func(i, j int) bool { return bps[i].Line < bps[j].Line })
	out := map[string]any{"id": d.id, "status": d.status, "version": d.version, "breakpoints": bps}
	if d.status == "paused" {
		out["line"], out["vars"] = d.line, d.vars
		if d.note != "" {
			out["note"] = d.note
		}
	}
	if d.errMsg != "" {
		out["error"] = d.errMsg
	}
	if d.result != nil {
		out["result"] = d.result
	}
	return out
}

type debugRegistry struct {
	mu       sync.Mutex
	sessions map[string]*debugSession
}

func (r *debugRegistry) get(id string) *debugSession {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gcLocked()
	return r.sessions[id]
}

func (r *debugRegistry) gcLocked() {
	for id, d := range r.sessions {
		d.mu.Lock()
		old := !d.finished.IsZero() && time.Since(d.finished) > 10*time.Minute
		d.mu.Unlock()
		if old {
			delete(r.sessions, id)
		}
	}
}

func (r *debugRegistry) add(d *debugSession) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sessions == nil {
		r.sessions = map[string]*debugSession{}
	}
	r.gcLocked()
	active := 0
	for _, x := range r.sessions {
		x.mu.Lock()
		if x.finished.IsZero() {
			active++
		}
		x.mu.Unlock()
	}
	if active >= debugMaxSessions {
		return fmt.Errorf("%w: faol otladka sessiyalari juda ko'p (%d), avvalgilarini to'xtating", errDebugState, active)
	}
	r.sessions[d.id] = d
	return nil
}

type debugStartRequest struct {
	Kind        string            `json:"kind"`
	Name        string            `json:"name"`
	ID          string            `json:"id"`
	Period      string            `json:"period"`
	Params      map[string]any    `json:"params"`
	Breakpoints []debugBreakpoint `json:"breakpoints"`
	StopOnEntry bool              `json:"stop_on_entry"`
}

func (s *Server) handleDebugStart(w http.ResponseWriter, r *http.Request) {
	var req debugStartRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.UseNumber() // ishlov parametrlari: int JSON son sifatida (coerceFields json.Number kutadi)
	if err := dec.Decode(&req); err != nil {
		writeError(w, fmt.Errorf("so'rov tanasi (JSON) noto'g'ri: %w", err))
		return
	}
	reg := s.reg()
	var run func(ctx context.Context, d *debugSession) (any, error)
	var source string
	switch req.Kind {
	case "document":
		doc, err := s.lookupDocument(req.Name)
		if err != nil {
			writeError(w, err)
			return
		}
		if strings.TrimSpace(doc.TengoScript) == "" {
			writeError(w, fmt.Errorf("Document.%s'da o'tkazish skripti yo'q", doc.Name))
			return
		}
		period := s.now().UTC()
		if req.Period != "" {
			p, err := time.Parse(time.RFC3339, req.Period)
			if err != nil {
				writeError(w, fmt.Errorf("\"period\" RFC3339 sifatida tahlil qilinmadi: %w", err))
				return
			}
			period = p
		}
		header, sections, err := s.fetchDocument(r.Context(), doc, req.ID)
		if err != nil {
			writeError(w, err)
			return
		}
		hv := make(map[string]any, len(header.Fields))
		for k, v := range header.Fields {
			hv[k] = v
		}
		sv := make(map[string][]map[string]any, len(sections))
		for k, rows := range sections {
			sv[k] = rows
		}
		in := posting.Input{Document: doc, DocumentID: req.ID, Period: period, Operative: isOperative(period, s.now()), Header: hv, Sections: sv}
		source = doc.TengoScript
		run = func(ctx context.Context, d *debugSession) (any, error) {
			res, err := posting.DebugRun(ctx, reg, s.Store, in, d)
			if err != nil {
				return nil, err
			}
			return map[string]any{"movements": res.Movements, "entries": res.Entries, "records": res.Records, "calculations": res.Calcs}, nil
		}
	case "processor":
		p, ok := reg.Processor(req.Name)
		if !ok {
			writeError(w, fmt.Errorf("%w: processor %q sxemada yo'q", storage.ErrNotFound, req.Name))
			return
		}
		for _, f := range p.Params {
			if _, ok := req.Params[f.Name]; !ok {
				writeError(w, fmt.Errorf("parametr %q berilmagan", f.Name))
				return
			}
		}
		params, err := coerceFields(fieldMap(p.Params), req.Params)
		if err != nil {
			writeError(w, err)
			return
		}
		consts, err := posting.LoadConstants(r.Context(), reg, s.Store)
		if err != nil {
			writeError(w, err)
			return
		}
		source = p.TengoScript
		run = func(ctx context.Context, d *debugSession) (any, error) {
			res, err := businesslogic.RunProcessor(reg, businesslogic.ProcessorContext{Processor: p, Params: params, Query: s.scriptQuery(ctx), Constants: consts, Debug: d, OneC: s.scriptOneC(ctx), Endpoints: s.scriptEndpoints(ctx), Mail: s.scriptMail(ctx), AI: s.scriptAI(ctx)})
			if err != nil {
				return nil, err
			}
			return map[string]any{"log": res.Log, "creates": res.Creates, "updates": res.Updates, "documents": res.Documents}, nil
		}
	default:
		writeError(w, fmt.Errorf("\"kind\" - \"document\" yoki \"processor\" bo'lishi kerak"))
		return
	}

	id, _ := uuid.NewV7()
	ctx, cancel := context.WithTimeout(context.Background(), businesslogic.DebugTimeout)
	d := &debugSession{id: id.String(), source: source, cmds: make(chan debugCmd), cancel: cancel, ctx: ctx,
		changed: make(chan struct{}), status: "running", step: req.StopOnEntry}
	d.setBreakpoints(req.Breakpoints)
	if err := s.debug.add(d); err != nil {
		cancel()
		writeError(w, err)
		return
	}
	go func() {
		defer cancel()
		defer func() {
			if p := recover(); p != nil {
				d.finish(nil, fmt.Errorf("ichki xato: %v", p))
			}
		}()
		res, err := run(ctx, d)
		d.finish(res, err)
	}()
	writeJSON(w, http.StatusOK, map[string]any{"id": d.id, "source": source})
}

func (s *Server) debugSession(w http.ResponseWriter, r *http.Request) *debugSession {
	d := s.debug.get(r.PathValue("sid"))
	if d == nil {
		writeError(w, fmt.Errorf("%w: otladka sessiyasi topilmadi (tugagan yoki muddati o'tgan)", storage.ErrNotFound))
	}
	return d
}

func (s *Server) handleDebugState(w http.ResponseWriter, r *http.Request) {
	d := s.debugSession(w, r)
	if d == nil {
		return
	}
	var since int
	if v := r.URL.Query().Get("since"); v != "" {
		fmt.Sscanf(v, "%d", &since)
	}
	d.mu.Lock()
	ch, ver := d.changed, d.version
	d.mu.Unlock()
	if since >= ver {
		select {
		case <-ch:
		case <-time.After(20 * time.Second):
		case <-r.Context().Done():
			return
		}
	}
	writeJSON(w, http.StatusOK, d.snapshot())
}

func (s *Server) handleDebugCommand(w http.ResponseWriter, r *http.Request) {
	d := s.debugSession(w, r)
	if d == nil {
		return
	}
	var req struct {
		Op          string            `json:"op"`
		Breakpoints []debugBreakpoint `json:"breakpoints"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	switch req.Op {
	case "breakpoints":
		d.mu.Lock()
		d.setBreakpoints(req.Breakpoints)
		d.bump()
		d.mu.Unlock()
	case "stop":
		d.mu.Lock()
		d.stopped = true
		paused := d.status == "paused"
		d.mu.Unlock()
		if paused {
			select {
			case d.cmds <- debugCmd{op: "stop"}:
			case <-time.After(2 * time.Second):
			}
		}
	case "continue", "step":
		d.mu.Lock()
		paused := d.status == "paused"
		d.mu.Unlock()
		if !paused {
			writeError(w, fmt.Errorf("%w: skript to'xtamagan", errDebugState))
			return
		}
		select {
		case d.cmds <- debugCmd{op: req.Op}:
		case <-time.After(5 * time.Second):
			writeError(w, fmt.Errorf("%w: skript buyruqni qabul qilmadi", errDebugState))
			return
		}
	default:
		writeError(w, fmt.Errorf("\"op\" - continue, step, stop yoki breakpoints"))
		return
	}
	writeJSON(w, http.StatusOK, d.snapshot())
}

func (s *Server) handleDebugEval(w http.ResponseWriter, r *http.Request) {
	d := s.debugSession(w, r)
	if d == nil {
		return
	}
	var req struct {
		Expr string `json:"expr"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	reply := make(chan debugEvalReply, 1)
	select {
	case d.cmds <- debugCmd{op: "eval", expr: req.Expr, reply: reply}:
	case <-time.After(2 * time.Second):
		writeError(w, fmt.Errorf("%w: ifoda faqat skript to'xtagan paytda hisoblanadi", errDebugState))
		return
	}
	select {
	case rep := <-reply:
		if rep.err != nil {
			writeError(w, fmt.Errorf("ifoda: %w", rep.err))
			return
		}
		writeJSON(w, http.StatusOK, rep.v)
	case <-time.After(5 * time.Second):
		writeError(w, fmt.Errorf("%w: ifoda hisoblanmadi (vaqt tugadi)", errDebugState))
	}
}

// GET /api/v1/configurator/debug/source?kind=document|processor&name=X - skript matni (to'xtash
// nuqtalarini ishga tushirishdan oldin qo'yish uchun).
func (s *Server) handleDebugSource(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	name := q.Get("name")
	var src string
	switch q.Get("kind") {
	case "document":
		doc, err := s.lookupDocument(name)
		if err != nil {
			writeError(w, err)
			return
		}
		src = doc.TengoScript
	case "processor":
		p, ok := s.reg().Processor(name)
		if !ok {
			writeError(w, fmt.Errorf("%w: processor %q sxemada yo'q", storage.ErrNotFound, name))
			return
		}
		src = p.TengoScript
	default:
		writeError(w, fmt.Errorf("\"kind\" - \"document\" yoki \"processor\" bo'lishi kerak"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"source": src})
}
