package api

// Veb-otladchik (B53, 2026-12-01; barça skriptlar, modullar va çaqiruvlar steki - O67): skriptni Konfiguratordan qadamlab bajariş.
//
//	GET  /api/v1/configurator/debug/source?kind=&name=&script=
//	     obyekt skriptlari va tanlangan skript matni ulagan modullar bilan (töxtaş nuqtalarini oldindan qöyiş uçun)
//	GET  /api/v1/configurator/debug/input?kind=&name=&script=&id=
//	     yozişdan oldingi va forma skripti uçun boşlanğiç maʼlumot (id böş - yangi yozuv)
//	POST /api/v1/configurator/debug                  {kind: "document"|"catalog"|"processor", name, script, id, period, params,
//	                                                  input: {header, sections, row}, breakpoints: [{file, line, condition}],
//	                                                  stop_on_entry, measure}
//	     measure - tezlik ölçovi (O89): töxtaş nuqtalarisiz oxirigaça, holatda "profile"
//	GET  /api/v1/configurator/debug/{sid}?since=N    holat (N dan yangi holat bo'lguncha 20 soniyagacha kutadi)
//	POST /api/v1/configurator/debug/{sid}/command    {op: "continue"|"step"|"step_over"|"step_out"|"pause"|"stop"|"breakpoints",
//	                                                  breakpoints}
//	GET  /api/v1/configurator/debug/{sid}/vars?level=N
//	POST /api/v1/configurator/debug/{sid}/eval       {expr, level} - vars kabi, skript töxtagan yoki xato bilan tugagan paytda
//
// Skriptlar röyxati va maʼlumoti - debugtarget.go. Bajarish "quruq": bazaga YOZILMAYDI, natija faqat ko'rsatiladi
// (işlovdagi http, mail va ai çaqiruvlari esa haqiqatan bajariladi). Faqat admin (configurator/*).
// Sessiya businesslogic.DebugTimeout dan keyin, oynasi debugAbandoned davomida soramasa yoki tugagach 10 daqiqada o'chiriladi.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/storage"
)

const (
	debugMaxSessions = 8
	debugStackShown  = 50
	// debugAbandoned - oyna yopilgan yoki tarmoq uzilgan: holat söralmayotgan sessiya joy va protsessorni band qilmasin.
	debugAbandoned = 5 * time.Minute
)

var errDebugStopped = errors.New("debugger to'xtatildi")

// errDebugState - buyruq sessiya holatiga mos emas (409).
var errDebugState = errors.New("debugger holati")

type debugBreakpoint struct {
	File      string `json:"file"` // businesslogic.DebugFile.Name
	Line      int    `json:"line"`
	Condition string `json:"condition,omitempty"`
}

type debugPlace struct {
	file string
	line int
}

// debugStep - keyingi töxtaş joyi: töxtaş nuqtasidan taşqari yana qayerda.
type debugStep string

const (
	stepNone debugStep = ""          // faqat töxtaş nuqtasi
	stepInto debugStep = "step"      // keyingi bayonot, çaqirilgan funksiyaning içi ham
	stepOver debugStep = "step_over" // şu funksiyaning keyingi bayonoti
	stepOut  debugStep = "step_out"  // çaqirgan funksiyada
)

// debugCmd - töxtab turgan skriptga buyruq: look berilsa u bajariladi va skript töxtaganiça qoladi.
type debugCmd struct {
	step debugStep
	look func(businesslogic.DebugFrame)
	at   int // look qaysi töxtaşga tegişli (debugSession.pauses)
	done chan struct{}
}

type debugSession struct {
	id     string
	cmds   chan debugCmd
	cancel context.CancelFunc
	ctx    context.Context

	mu       sync.Mutex
	changed  chan struct{} // holat o'zgarganda yopiladi va almashtiriladi
	version  int
	status   string // running | paused | done | error | stopped
	note     string
	errMsg   string
	result   any
	bps      map[debugPlace]string
	step     debugStep
	pause    bool                      // «Pauza» bosilgan: eng yaqin bayonotda, modul matnida ham, töxtaydi
	pauses   int                       // neçançi töxtaş
	from     *businesslogic.DebugFrame // qadam boşlangan joy (nil - sessiya boşi)
	last     *businesslogic.DebugFrame // oxirgi bayonot (xatodan keyin ham körinadi)
	profile  *businesslogic.Profile    // ölçov rejimi; natijasi ijro tugagaç öqiladi
	view     *debugView
	stopped  bool
	seen     time.Time
	finished time.Time
}

// debugView - töxtagan joy. Matn holida saqlanadi: skript qiymatlarini holat sörovi emas, faqat skript goroutine'i öqiydi.
type debugView struct {
	stack []businesslogic.DebugCall
	vars  []businesslogic.DebugVar
}

func viewOf(f businesslogic.DebugFrame) *debugView {
	return &debugView{stack: f.Stack(), vars: f.Vars(0)}
}

func (d *debugSession) bump() { // d.mu ushlangan holda
	d.version++
	close(d.changed)
	d.changed = make(chan struct{})
}

func (d *debugSession) setBreakpoints(list []debugBreakpoint) {
	d.bps = map[debugPlace]string{}
	for _, b := range list {
		if b.Line > 0 {
			d.bps[debugPlace{b.File, b.Line}] = strings.TrimSpace(b.Condition)
		}
	}
}

// arrived - qadam şu joyda tugaydimi. d.mu uşlangan.
func (d *debugSession) arrived(f businesslogic.DebugFrame) bool {
	if d.pause {
		return true
	}
	from := d.from
	if from != nil && d.step != stepOut && f.ID == from.ID && f.File == from.File && f.Line == from.Line && f.Site != from.Site {
		return false // şu qatorning özidagi boşqa bayonot: qadam - qator böyiça
	}
	switch d.step {
	case stepInto: // `import(...)` modul matnini bajaradi: u yerga faqat töxtaş nuqtasi bilan kiriladi
		return !f.Importing() || from != nil && from.File == f.File && from.ID == f.ID
	case stepOver: // bir ifodadagi keyingi çaqiruv ham şu çuqurlikda, lekin boşqa ID bilan
		return from == nil || f.Depth < from.Depth || f.Depth == from.Depth && f.ID == from.ID
	case stepOut:
		return from != nil && f.Depth < from.Depth
	}
	return false
}

// measureRun - ölçov rejimidagi Debugger (businesslogic.Meter): töxtamaydi, faqat «Töxtatiş»ga boyşunadi.
type measureRun struct {
	*businesslogic.Profile
	d *debugSession
}

func (m measureRun) Hit(f businesslogic.DebugFrame) error {
	m.d.mu.Lock()
	m.d.last = &f
	stopped := m.d.stopped
	m.d.mu.Unlock()
	if stopped {
		return errDebugStopped
	}
	return m.Profile.Hit(f)
}

// Hit - businesslogic.Debugger: to'xtash kerakmi, kerak bo'lsa buyruq kelguncha kutadi.
func (d *debugSession) Hit(f businesslogic.DebugFrame) error {
	d.mu.Lock()
	d.last = &f
	if d.stopped {
		d.mu.Unlock()
		return errDebugStopped
	}
	cond, isBP := d.bps[debugPlace{f.File, f.Line}]
	pause := d.arrived(f)
	d.mu.Unlock()
	note := ""
	if !pause && isBP {
		if cond == "" {
			pause = f.First
		} else if _, truthy, err := f.Eval(0, cond); err != nil {
			pause, note = true, "shart hisoblanmadi: "+err.Error()
		} else {
			pause = truthy
		}
	}
	if !pause {
		return nil
	}
	view := viewOf(f)
	d.mu.Lock()
	d.status, d.note, d.view, d.pause = "paused", note, view, false
	d.pauses++
	d.bump()
	d.mu.Unlock()
	for {
		select {
		case <-d.ctx.Done():
			return errDebugStopped
		case c := <-d.cmds:
			if c.look != nil {
				d.answer(c, f)
				continue
			}
			d.mu.Lock()
			d.step, d.from = c.step, &f
			d.mu.Unlock()
			return nil
		}
	}
}

// answer - look'ni bajaradi; skript bu orada yurib, boşqa joyda töxtagan bölsa - bajarmaydi (notöğri joy qiymati çiqardi).
func (d *debugSession) answer(c debugCmd, f businesslogic.DebugFrame) {
	defer close(c.done) // panic bölsa ham sörov javobsiz qolmaydi
	d.mu.Lock()
	stale := c.at != d.pauses
	d.mu.Unlock()
	if !stale {
		c.look(f)
	}
}

// resume - töxtagan skriptni yurgizadi. Holat buyruq topşirilmasdan özgaradi: bir vaqtda kelgan ikki buyruqdan bittasi ötadi.
func (d *debugSession) resume(step debugStep) error {
	d.mu.Lock()
	if d.status != "paused" {
		d.mu.Unlock()
		return fmt.Errorf("%w: skript to'xtamagan", errDebugState)
	}
	d.status, d.note, d.view = "running", "", nil
	d.bump()
	d.mu.Unlock()
	select {
	case d.cmds <- debugCmd{step: step}:
	case <-d.ctx.Done():
	}
	return nil
}

// look - fn'ni töxtagan (skript goroutine'ida) yoki xato bilan tugagan skript holati bilan bajaradi.
func (d *debugSession) look(fn func(businesslogic.DebugFrame)) error {
	d.mu.Lock()
	if d.status == "error" && d.last != nil {
		defer d.mu.Unlock()
		fn(*d.last)
		return nil
	}
	paused, at := d.status == "paused", d.pauses
	d.mu.Unlock()
	if paused {
		ran := false
		c := debugCmd{look: func(f businesslogic.DebugFrame) { ran = true; fn(f) }, at: at, done: make(chan struct{})}
		select {
		case d.cmds <- c:
			if <-c.done; ran {
				return nil
			}
		case <-d.ctx.Done():
		case <-time.After(5 * time.Second): // ayni paytda boşqa buyruq bilan yurib ketdi
		}
	}
	return fmt.Errorf("%w: o'zgaruvchilar faqat skript to'xtagan paytda ko'rinadi", errDebugState)
}

func (d *debugSession) finish(result any, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.note, d.view = "", nil
	switch {
	case d.stopped || errors.Is(err, errDebugStopped):
		d.status = "stopped"
	case err != nil:
		d.status, d.errMsg = "error", err.Error()
	default:
		d.status, d.result = "done", result
	}
	if d.status != "error" {
		d.last = nil
	} else if d.last != nil {
		d.view = viewOf(*d.last)
	}
	d.from, d.finished = nil, time.Now()
	d.bump()
}

func (d *debugSession) snapshot() map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.seen = time.Now()
	bps := make([]debugBreakpoint, 0, len(d.bps))
	for at, c := range d.bps {
		bps = append(bps, debugBreakpoint{File: at.file, Line: at.line, Condition: c})
	}
	slices.SortFunc(bps, func(a, b debugBreakpoint) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	out := map[string]any{"id": d.id, "status": d.status, "version": d.version, "breakpoints": bps}
	if v := d.view; v != nil {
		out["file"], out["line"], out["vars"] = v.stack[0].File, v.stack[0].Line, v.vars
		out["depth"], out["stack"] = len(v.stack), v.stack[:min(len(v.stack), debugStackShown)]
	}
	if d.note != "" {
		out["note"] = d.note
	}
	if d.errMsg != "" {
		out["error"] = d.errMsg
	}
	if d.profile != nil && !d.finished.IsZero() {
		out["profile"] = d.profile.Report()
	}
	if d.result != nil {
		out["result"] = d.result
	}
	return out
}

// watch - oynasi yöqolgan sessiyani töxtatadi.
func (d *debugSession) watch(limit time.Duration) {
	tick := time.NewTicker(limit / 4)
	defer tick.Stop()
	for {
		select {
		case <-d.ctx.Done():
			return
		case <-tick.C:
			d.mu.Lock()
			gone := time.Since(d.seen) > limit
			d.mu.Unlock()
			if gone {
				d.halt()
				return
			}
		}
	}
}

// halt - skriptni töxtatadi: töxtab turgan bölsa ham, cheksiz tsiklda bölsa ham.
func (d *debugSession) halt() {
	d.mu.Lock()
	d.stopped = true
	d.mu.Unlock()
	d.cancel()
}

type debugRegistry struct {
	mu        sync.Mutex
	sessions  map[string]*debugSession
	abandoned time.Duration // testlar uçun; 0 - debugAbandoned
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
		return fmt.Errorf("%w: faol debugger sessiyalari juda ko'p (%d), avvalgilarini to'xtating", errDebugState, active)
	}
	r.sessions[d.id] = d
	return nil
}

func (s *Server) handleDebugStart(w http.ResponseWriter, r *http.Request) {
	var req debugStartRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
	dec.UseNumber() // butun son JSON son sifatida (coerceFields json.Number kutadi)
	if err := dec.Decode(&req); err != nil {
		writeError(w, fmt.Errorf("so'rov tanasi (JSON) noto'g'ri: %w", err))
		return
	}
	o, err := s.debugObject(req.Kind, req.Name, req.Script)
	if err != nil {
		writeError(w, err)
		return
	}
	run, err := s.debugPrepare(r, o, req)
	if err != nil {
		writeError(w, err)
		return
	}

	id, _ := uuid.NewV7()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), businesslogic.DebugTimeout)
	d := &debugSession{id: id.String(), cmds: make(chan debugCmd), cancel: cancel, ctx: ctx,
		changed: make(chan struct{}), status: "running", seen: time.Now()}
	if req.Measure {
		d.profile = businesslogic.NewProfile()
	} else {
		if req.StopOnEntry {
			d.step = stepInto
		}
		d.setBreakpoints(req.Breakpoints)
	}
	if err := s.debug.add(d); err != nil {
		cancel()
		writeError(w, err)
		return
	}
	go d.watch(cmp.Or(s.debug.abandoned, debugAbandoned))
	r = r.WithContext(ctx)
	go func() {
		defer cancel()
		defer func() {
			if p := recover(); p != nil {
				d.finish(nil, fmt.Errorf("ichki xato: %v", p))
			}
		}()
		var dbg businesslogic.Debugger = d
		if d.profile != nil {
			m := measureRun{d.profile, d}
			dbg = m
		}
		res, err := run(r, dbg)
		if d.profile != nil {
			d.profile.End() // keyingi vaqt skriptniki emas
		}
		d.finish(res, err)
	}()
	writeJSON(w, http.StatusOK, map[string]any{"id": d.id, "source": o.script.src})
}

func (s *Server) debugSession(w http.ResponseWriter, r *http.Request) *debugSession {
	d := s.debug.get(r.PathValue("sid"))
	if d == nil {
		writeError(w, fmt.Errorf("%w: debugger sessiyasi topilmadi (tugagan yoki muddati o'tgan)", storage.ErrNotFound))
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
	d.seen = time.Now()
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
	switch op := debugStep(req.Op); req.Op {
	case "breakpoints":
		d.mu.Lock()
		d.setBreakpoints(req.Breakpoints) // holat özgarmaydi: oynada tanlangan stek qatori joyida qoladi
		d.mu.Unlock()
	case "stop":
		d.halt()
	case "pause": // yurayotgan skript keyingi bayonotda töxtaydi
		d.mu.Lock()
		d.pause = d.status == "running"
		d.mu.Unlock()
	case "continue", string(stepInto), string(stepOver), string(stepOut):
		if req.Op == "continue" {
			op = stepNone
		}
		if err := d.resume(op); err != nil {
			writeError(w, err)
			return
		}
	default:
		writeError(w, fmt.Errorf("\"op\" - continue, step, step_over, step_out, pause, stop yoki breakpoints"))
		return
	}
	writeJSON(w, http.StatusOK, d.snapshot())
}

func (s *Server) handleDebugVars(w http.ResponseWriter, r *http.Request) {
	d := s.debugSession(w, r)
	if d == nil {
		return
	}
	level, _ := strconv.Atoi(r.URL.Query().Get("level"))
	var vars []businesslogic.DebugVar
	if err := d.look(func(f businesslogic.DebugFrame) { vars = f.Vars(level) }); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"vars": vars})
}

func (s *Server) handleDebugEval(w http.ResponseWriter, r *http.Request) {
	d := s.debugSession(w, r)
	if d == nil {
		return
	}
	var req struct {
		Expr  string `json:"expr"`
		Level int    `json:"level"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	var v businesslogic.DebugVar
	var evalErr error
	if err := d.look(func(f businesslogic.DebugFrame) { v, _, evalErr = f.Eval(req.Level, req.Expr) }); err != nil {
		writeError(w, err)
		return
	}
	if evalErr != nil {
		writeError(w, fmt.Errorf("ifoda: %w", evalErr))
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleDebugSource(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	o, err := s.debugObject(q.Get("kind"), q.Get("name"), q.Get("script"))
	if err != nil {
		writeError(w, err)
		return
	}
	scripts := o.scripts
	if scripts == nil {
		scripts = []debugScript{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"scripts": scripts, "script": o.script.Name, "source": o.script.src, "files": o.files(s.reg())})
}

func (s *Server) handleDebugInput(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	o, err := s.debugObject(q.Get("kind"), q.Get("name"), q.Get("script"))
	if err == nil && !o.script.Input {
		err = fmt.Errorf("bu skript kiritiladigan maʼlumot bilan emas, bazadagi yozuv bilan işlaydi")
	}
	if err != nil {
		writeError(w, err)
		return
	}
	in, err := s.debugTemplate(r, o, q.Get("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}
