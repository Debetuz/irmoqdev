package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Xato maʼlumoti (0.58). `error` va `code` avvalgidek texnik matn va barqaror kod; `info` esa sababning tuzilgan
// maʼlumoti: interfeys undan foydalanuvçi tilida, sinonimlar va maʼlumotnoma nomlari bilan xabar tuzadi (app.js,
// explainError), texnik matn «Batafsil» ostida qoladi.
//
// Huquq: foydalanuvçi köra olmaydigan registr, maydon yoki hujjat haqida `info` da hech narsa yöq, `restricted: true`
// bölsa `error` ham umumiy matn (visibleText): asl matnda şu nomlar bor, u faqat xatolar jurnalida (administrator uçun).

type errorInfo struct {
	Shortage       *shortageInfo  `json:"shortage,omitempty"`
	Shortages      []shortageInfo `json:"shortages,omitempty"`       // yetişmovçilik bittadan köp bölsa - hammasi, Shortage - birinçisi
	ShortagesTotal int            `json:"shortages_total,omitempty"` // Shortages çegaradan (shortagesInfoMax) uzun bölsa - hammasi neçta
	Field          *fieldInfo     `json:"field,omitempty"`
	Fields         []fieldInfo    `json:"fields,omitempty"`        // töldirilmagan maydonlar (incomplete_document), Field - birinçisi
	FieldsTotal    int            `json:"fields_total,omitempty"`  // Fields çegaradan (incompleteInfoMax) uzun bölsa - hammasi neçta
	Document       *docRefInfo    `json:"document,omitempty"`      // bekor qilişga tösiq bölgan keyingi hujjat yoki almaşuvda band hujjat
	LockDate       string         `json:"lock_date,omitempty"`     // davr şu kungaça yopilgan (YYYY-MM-DD)
	LockByRole     bool           `json:"lock_by_role,omitempty"`  // taqiq foydalanuvçining rolidan (umumiy sanadan emas)
	RoleEarly      string         `json:"role_early,omitempty"`    // sozlama: şu rol sanasi umumiy sanadan (lock_date) erta
	DocDate        string         `json:"doc_date,omitempty"`      // hujjat sanasi (YYYY-MM-DD)
	EntryDate      string         `json:"entry_date,omitempty"`    // hisob-kitob yozuvi röyxatga olingan kun (YYYY-MM-DD): hujjatniki emas, şu yopilgan
	SequenceFrom   string         `json:"sequence_from,omitempty"` // ketma-ketlik şu paytdan buzilgan
	SequenceTo     string         `json:"sequence_to,omitempty"`   // yopilayotgan davr oxiri (YYYY-MM-DD): şu kungaça tiklaş kifoya
	RepostTo       string         `json:"repost_to,omitempty"`     // qayta ötkaziş çegarasi (YYYY-MM-DD): hujjat sanasi (doc_date) undan keyin
	AccountCode    string         `json:"account_code,omitempty"`  // band hisob kodi
	Entry          *entryInfo     `json:"entry,omitempty"`         // entry_sides: provodka tomonlari notöğri
	Number         string         `json:"number,omitempty"`        // ambiguous_number: ikki xil öqiladigan son
	Line           int            `json:"line,omitempty"`          // sörov matnidagi joy
	Column         int            `json:"column,omitempty"`
	Cell           *cellInfo      `json:"cell,omitempty"`       // cell_too_long: matni Excel katagiga siğmagan katak
	Credential     string         `json:"credential,omitempty"` // password | name: login yoki parol talabga mos emas
	Phone          string         `json:"phone,omitempty"`      // telefon liniyasi sozlamasidagi notöğri maydon (phone_api.go, badPhone)
	Denied         string         `json:"denied,omitempty"`     // hujjat amali: post | unpost | edit_posted | backdate - şu huquq yöq
	Commit         string         `json:"commit,omitempty"`     // ötkazilgan hujjat tahriri: rolled_back - yozilmadi, takrorlaş xavfsiz; unknown - nomaʼlum
	Edit           string         `json:"edit,omitempty"`       // ötkazilgan hujjat tahriri yozilmadi: retry_or_unpost | unpost_first - nima qiliş kerak
	Notes          []noteItem     `json:"notes,omitempty"`      // Konfigurator: sabablar foydalanuvçi tilida (cfgnote.go)
	Restricted     bool           `json:"restricted,omitempty"` // texnik matnda foydalanuvçi körmaydigan nom bor

	// shortHidden - yetişmovçilikning bir qismi (registr, qator yoki ölçov) foydalanuvçiga yopiq: javobdagi `error` ham
	// faqat köradigan qismidan tuziladi (visibleText).
	shortHidden bool
}

// incompleteInfoMax - Fields'dagi maydonlar soni: yuzlab qatorli hujjatda javob oşib ketmaydi.
const incompleteInfoMax = 100

// shortagesInfoMax - Shortages'dagi yetişmovçiliklar soni.
const shortagesInfoMax = 100

type shortageInfo struct {
	Register string         `json:"register"`
	Dims     []keyValueInfo `json:"dims"`
	Resource string         `json:"resource"`
	Missing  string         `json:"missing"`      // musbat decimal matn
	At       string         `json:"at,omitempty"` // faqat past_negative: minus boşlangan payt (RFC3339)
}

type keyValueInfo struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

type fieldInfo struct {
	Group   string `json:"group,omitempty"` // documents | catalogs | info_registers | tasks | processors | constants | charts
	Object  string `json:"object,omitempty"`
	Section string `json:"section,omitempty"`
	Row     int    `json:"row,omitempty"`   // 1 dan
	Field   string `json:"field,omitempty"` // böş - maydon foydalanuvçidan yaşirilgan
	Reason  string `json:"reason"`          // required | invalid | too_long | bad_ref | div_by_zero
	Max     int    `json:"max,omitempty"`
}

type cellInfo struct {
	Ref    string `json:"ref"`              // "C12"
	Row    int    `json:"row"`              // varaqdagi qator
	Column string `json:"column,omitempty"` // ustun sarlavhasi, foydalanuvçi tilida; çop şaklida böş
	Max    int    `json:"max"`
}

type entryInfo struct {
	Reason  string `json:"reason"`            // no_account | one_side | mixed
	Account string `json:"account,omitempty"` // balans hisobining kodi
	Other   string `json:"other,omitempty"`   // mixed: balansdan taşqari hisobning kodi
}

type docRefInfo struct {
	Name   string `json:"name"`
	ID     string `json:"id"`
	Number any    `json:"number,omitempty"`
	Date   any    `json:"date,omitempty"`
}

// errorCause - javob xatosi emas, balki natija içidagi sabab (qayta ötkaziş röyxati, import qatori, fon vazifasi):
// errorBody bilan bir xil maydonlar, interfeys ham bir xil explainError bilan öqiydi.
type errorCause struct {
	Error  string     `json:"error"`
	Code   string     `json:"code,omitempty"`
	Detail string     `json:"detail,omitempty"` // reject: texnik zanjir (error - muallif matni)
	Info   *errorInfo `json:"info,omitempty"`
}

func (s *Server) errorCause(ctx context.Context, p *principal, err error) errorCause {
	_, code := classify(err)
	c := errorCause{Code: code, Info: s.errorInfo(ctx, p, err)}
	c.Error = c.Info.visibleText(publicText(err, code), code)
	var re *businesslogic.RejectError
	if errors.As(err, &re) {
		if text := re.In(ctx); text != c.Error {
			c.Error, c.Detail = text, c.Error
		}
	}
	return c
}

// causeText - sababning bir qatorli matni, tuzilgan maʼlumotsiz joylar uçun (işlov natijasidagi post_error, 1C
// sinxronlaş). Foydalanuvçi - ctx'dagi; u köra olmaydigan narsa aytilmaydi. err.Error() ni natijaga yozmang.
func (s *Server) causeText(ctx context.Context, err error) string {
	return s.errorCause(ctx, principalFrom(ctx), err).Error
}

// accountCodeError - hisob kodi band; kod alohida.
type accountCodeError struct {
	code string
	err  error
}

func (e *accountCodeError) Error() string { return e.err.Error() }
func (e *accountCodeError) Unwrap() error { return e.err }

// errorViewer - xato kimga körsatilayotgani (withAuth qöyadi, msgWriter'da turadi).
type errorViewer struct {
	s *Server
	r *http.Request
}

// viewerOf - javob yozuvçisi zanjiridan errorViewer'ni topadi (marşrut withAuth'siz bölsa - nil).
func viewerOf(w http.ResponseWriter) *errorViewer {
	for w != nil {
		if mw, ok := w.(*msgWriter); ok && mw.viewer != nil {
			return mw.viewer
		}
		u, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return nil
		}
		w = u.Unwrap()
	}
	return nil
}

// setViewer - kirgan foydalanuvçini xato javoblari uçun belgilaydi.
func (s *Server) setViewer(r *http.Request) {
	if mw, ok := r.Context().Value(userMsgKey{}).(*msgWriter); ok {
		mw.viewer = &errorViewer{s: s, r: r}
	}
}

func (v *errorViewer) context() context.Context {
	if v == nil {
		return context.Background()
	}
	return v.r.Context()
}

// account - xatoni köradigan hisob kaliti; "" - nomaʼlum yoki oçiq rejim.
func (v *errorViewer) account() string {
	if v == nil {
		return ""
	}
	return principalOf(v.r).accountKey()
}

func (v *errorViewer) info(err error) *errorInfo {
	if v == nil {
		return nil
	}
	return v.s.errorInfo(v.r.Context(), principalOf(v.r), err)
}

// errorInfo - xatodan tuzilgan maʼlumot; aytadigan narsa bölmasa nil. p - xatoni köradigan foydalanuvçi (nil - oçiq
// rejim, hamma narsa körinadi).
func (s *Server) errorInfo(ctx context.Context, p *principal, err error) *errorInfo {
	out := &errorInfo{}
	reg := s.reg()
	var ses *storage.ShortagesError
	var se *storage.ShortageError
	if errors.As(err, &ses) {
		s.shortagesInfo(p, reg, ses.List, out)
	} else if errors.As(err, &se) {
		s.shortageInfo(p, reg, se, out)
	}
	var inc *document.IncompleteError
	var fe *document.FieldError
	var re *storage.RefError
	var ne *storage.NotNullError
	switch {
	case errors.As(err, &inc):
		out.setBlanks(p, reg, inc, incompleteInfoMax)
	case errors.As(err, &fe):
		if fe.Object != "" {
			setFieldInfo(p, reg, out, fieldInfo{Group: fe.Group, Object: fe.Object, Section: fe.Section, Row: fe.Row, Field: fe.Field, Reason: fe.Reason, Max: fe.Max})
		}
	case errors.As(err, &re):
		if f := refField(reg, re); f != nil {
			setFieldInfo(p, reg, out, *f)
		}
	case errors.As(err, &ne):
		// Baza böş qiymatni qabul qilmadi, dastur tekşiruvi esa ötkazgan (masalan maydon ixtiyoriy bölgan, ustun - yöq).
		if f := columnField(reg, ne.Table, ne.Column); f != nil {
			f.Reason = document.ReasonRequired
			setFieldInfo(p, reg, out, *f)
		}
	}
	var ue *storage.UniqueError
	if errors.As(err, &ue) {
		// Matnda ustun nomi ham, band qiymat ham bor; qiymatni foydalanuvçi emas, skript qöygan bölişi mumkin.
		for _, c := range ue.Columns {
			if f := columnField(reg, ue.Table, c); f != nil && (!objectVisible(p, f.Group, f.Object) || p.hiddenSet(f.Group, f.Object)[f.Field]) {
				out.Restricted = true
			}
		}
	}
	var le *document.LaterDocumentError
	if errors.As(err, &le) {
		out.Document = s.laterDocInfo(ctx, p, reg, le)
	}
	var up *storage.UnpostedError
	if errors.As(err, &up) {
		// Matnda raqam ham bor: hujjatni köra olmaydigan odamga umumiy matn qaytadi.
		if out.Document = s.readableDoc(ctx, p, reg.Documents[up.Doc], up.ID); out.Document == nil {
			out.Restricted = true
		}
	}
	var xe *exchangeBusyError
	if errors.As(err, &xe) && xe.doc.Name != "" && p.can(metadata.PermDocuments, xe.doc.Name, metadata.ActionRead) {
		out.Document = &xe.doc
	}
	var pe *storage.PeriodLockedError
	if errors.As(err, &pe) {
		out.LockDate, out.LockByRole = pe.Lock.Format("2006-01-02"), pe.Role != ""
		if !pe.Doc.IsZero() {
			out.DocDate = pe.Doc.Format("2006-01-02")
		}
		if !pe.Entry.IsZero() {
			out.EntryDate = pe.Entry.Format("2006-01-02")
		}
	}
	var rl *roleLockEarlyError
	if errors.As(err, &rl) {
		out.LockDate, out.RoleEarly = rl.lock, rl.role
	}
	var qe *storage.SequenceError
	if errors.As(err, &qe) {
		out.SequenceFrom = qe.From.Format(time.RFC3339)
		if !qe.To.IsZero() {
			out.SequenceTo = qe.To.Format("2006-01-02")
		}
	}
	var be *repostBeyondError
	if errors.As(err, &be) {
		out.RepostTo, out.DocDate = be.To.Format("2006-01-02"), be.Date.Format("2006-01-02")
	}
	var ae *accountCodeError
	if errors.As(err, &ae) {
		out.AccountCode = ae.code
	}
	var es *businesslogic.EntrySidesError
	if errors.As(err, &es) {
		if ar, ok := reg.AccountingRegister(es.Ledger); ok && p.can(metadata.PermCharts, ar.ChartName, metadata.ActionRead) {
			out.Entry = &entryInfo{Reason: es.Reason, Account: es.Account, Other: es.Other}
		} else {
			out.Restricted = true // hisob kodlari foydalanuvçiga oçiq emas
		}
	}
	var an *ambiguousNumberError
	if errors.As(err, &an) {
		out.Number = an.number
	}
	var sx *query.SyntaxError
	var rx *query.ResolveError
	if errors.As(err, &sx) {
		out.Line, out.Column = sx.Pos.Line, sx.Pos.Col
	} else if errors.As(err, &rx) {
		out.Line, out.Column = rx.Pos.Line, rx.Pos.Col
	}
	var ce *xlsx.CellTextError
	if errors.As(err, &ce) {
		out.Cell = &cellInfo{Ref: ce.Ref, Row: ce.Row, Column: ce.Column, Max: xlsx.MaxCellText}
	}
	var de *deniedError
	if errors.As(err, &de) {
		out.Denied = de.action
	}
	var rs *reportSourceError
	if errors.As(err, &rs) {
		out.Restricted = true
	}
	var ee *editError
	if errors.As(err, &ee) {
		out.Commit, out.Edit = ee.commit, ee.advice
	}
	if !out.Restricted && mentionsHidden(p, reg, err.Error()) {
		out.Restricted = true
	}
	if !out.Restricted {
		out.Notes = errorNotes(err)
	}
	if reflect.ValueOf(*out).IsZero() {
		return nil
	}
	return out
}

// shortagesInfo - foydalanuvçi köra oladigan yetişmovçiliklar; yaşirinlarining nomi ham, soni ham berilmaydi (Restricted).
func (s *Server) shortagesInfo(p *principal, reg *metadata.SchemaRegistry, list []*storage.ShortageError, out *errorInfo) {
	total := 0
	for _, se := range list {
		one := &errorInfo{}
		s.shortageInfo(p, reg, se, one)
		out.shortHidden = out.shortHidden || one.shortHidden
		if one.Shortage == nil {
			out.Restricted = out.Restricted || one.Restricted
			continue
		}
		if total++; total <= shortagesInfoMax {
			out.Shortages = append(out.Shortages, *one.Shortage)
		}
	}
	if total > 0 {
		out.Shortage = &out.Shortages[0]
	}
	if total == 1 {
		out.Shortages = nil
	}
	if total > shortagesInfoMax {
		out.ShortagesTotal = total
	}
}

func (s *Server) shortageInfo(p *principal, reg *metadata.SchemaRegistry, se *storage.ShortageError, out *errorInfo) {
	rd, ok := reg.Register(se.Register)
	if !ok {
		return
	}
	row := make(map[string]any, len(se.Dims))
	for _, d := range se.Dims {
		row[d.Name] = d.Value
	}
	if !p.can(metadata.PermRegisters, rd.Name, metadata.ActionRead) || !p.scope(metadata.PermRegisters, rd.Name, metadata.ActionRead).matches(row) {
		out.Restricted, out.shortHidden = true, true // registr yoki şu qator foydalanuvçiga oçiq emas
		return
	}
	defs := fieldMap(rd.Dimensions)
	dims := []keyValueInfo{}
	for _, d := range se.Dims {
		if d.Value == nil {
			continue
		}
		if !refVisible(p, defs[d.Name]) {
			out.shortHidden = true
			continue
		}
		dims = append(dims, keyValueInfo{Name: d.Name, Value: d.Value})
	}
	out.Shortage = &shortageInfo{Register: rd.Name, Dims: dims, Resource: se.Resource, Missing: se.Missing.String()}
	if !se.At.IsZero() {
		out.Shortage.At = se.At.Format(time.RFC3339)
	}
}

// shortagesVisibleMax - visibleText'dagi yetişmovçiliklar soni (storage.ShortagesError matnidagi bilan bir xil).
const shortagesVisibleMax = 10

// visibleText - javobdagi `error`: odatda text özgarmaydi. Yetişmovçilikning bir qismi foydalanuvçiga yopiq bölsa matn
// faqat köradiganlaridan qayta tuziladi - yopiq registr, qator va ularning soni aytilmaydi; boşqa yopiq nom bölsa matn
// umumiy, sababni kod va `info` aytadi (Codex topilmalari, 2026-12-27). Töliq matn xatolar jurnalida, administrator uçun.
func (i *errorInfo) visibleText(text, code string) string {
	if i == nil || !i.shortHidden && !i.Restricted {
		return text
	}
	if !i.shortHidden {
		return fmt.Sprintf("xato tafsiloti sizga yopiq (%s) - administratorga murojaat qiling", code)
	}
	list, total := i.Shortages, i.ShortagesTotal
	if len(list) == 0 && i.Shortage != nil {
		list = []shortageInfo{*i.Shortage}
	}
	total = max(total, len(list))
	var b strings.Builder
	b.WriteString(storage.ErrInsufficientStock.Error())
	for n, x := range list {
		if n == shortagesVisibleMax {
			fmt.Fprintf(&b, "; yana %d ta", total-n)
			break
		}
		if n == 0 {
			b.WriteString(": ")
		} else {
			b.WriteString("; ")
		}
		b.WriteString("registr " + x.Register)
		for _, d := range x.Dims {
			fmt.Fprintf(&b, ", %s=%v", d.Name, d.Value)
		}
		fmt.Fprintf(&b, ": %s - %s yetmaydi", x.Resource, x.Missing)
	}
	b.WriteString(" (tafsilotning bir qismi sizga yopiq)")
	return b.String()
}

// refVisible - maydon havola qilgan obyekt foydalanuvçiga körinadimi (oddiy maydon - ha).
func refVisible(p *principal, f metadata.FieldDef) bool {
	if c, ok := f.RefCatalog(); ok {
		return p.can(metadata.PermCatalogs, c.Name, metadata.ActionRead)
	}
	if d, ok := f.RefDocument(); ok {
		return p.can(metadata.PermDocuments, d.Name, metadata.ActionRead)
	}
	if c, ok := f.RefChartOfAccounts(); ok {
		return p.can(metadata.PermCharts, c.Name, metadata.ActionRead)
	}
	return true
}

// objectVisible - obyekt ustida istalgan huquq bormi (nomi foydalanuvçiga maʼlum).
func objectVisible(p *principal, group, object string) bool {
	for _, a := range []string{metadata.ActionRead, metadata.ActionWrite, metadata.ActionPost, metadata.ActionRun} {
		if p.can(group, object, a) {
			return true
		}
	}
	return false
}

func setFieldInfo(p *principal, _ *metadata.SchemaRegistry, out *errorInfo, f fieldInfo) {
	if f.Group != fieldGroupConstants && !objectVisible(p, f.Group, f.Object) {
		out.Restricted = true
		return
	}
	if p.hiddenSet(f.Group, f.Object)[f.Field] {
		f.Field = "" // maydon bu foydalanuvçidan yaşirilgan (hidden_fields)
		out.Restricted = true
	}
	out.Field = &f
}

// setBlanks - töldirilmagan maydonlar (max tagaça) va birinçisi; hujjat foydalanuvçiga körinmasa - faqat Restricted.
func (out *errorInfo) setBlanks(p *principal, reg *metadata.SchemaRegistry, inc *document.IncompleteError, limit int) {
	for i, f := range inc.Fields {
		if i == limit {
			out.FieldsTotal = len(inc.Fields)
			break
		}
		setFieldInfo(p, reg, out, fieldInfo{Group: f.Group, Object: f.Object, Section: f.Section, Row: f.Row, Field: f.Field, Reason: f.Reason})
		if out.Field == nil {
			return
		}
		out.Fields = append(out.Fields, *out.Field)
	}
	out.Field = &out.Fields[0]
}

// fieldGroupConstants - konstantalar (ruxsat guruhi yöq: yoziş faqat administratorga).
const fieldGroupConstants = "constants"

// refField - FK xatosidagi maydon.
func refField(reg *metadata.SchemaRegistry, re *storage.RefError) *fieldInfo {
	f := columnField(reg, re.Table, re.Column)
	if f == nil {
		return nil
	}
	f.Reason = document.ReasonBadRef
	if re.Value == "" {
		f.Reason = document.ReasonRequired
	}
	return f
}

// columnField - bazadagi jadval va ustundan hujjat yoki maʼlumotnoma maydoni (registr yoki noaniq jadval - nil).
func columnField(reg *metadata.SchemaRegistry, table, column string) *fieldInfo {
	table, column = strings.Trim(table, `"`), strings.Trim(column, `"`)
	if table == "" || column == "" {
		return nil
	}
	find := func(fields []metadata.FieldDef) string {
		for _, f := range fields {
			if strings.EqualFold(f.Name, column) {
				return f.Name
			}
		}
		return ""
	}
	for _, d := range reg.Documents {
		if postgres.DocumentTable(d.Name) == table {
			if n := find(d.HeaderFields); n != "" {
				return &fieldInfo{Group: metadata.PermDocuments, Object: d.Name, Field: n}
			}
		}
		for sec, fields := range d.TabularSections {
			if postgres.DocumentSectionTable(d.Name, sec) != table {
				continue
			}
			if n := find(fields); n != "" {
				return &fieldInfo{Group: metadata.PermDocuments, Object: d.Name, Section: sec, Field: n}
			}
		}
	}
	for _, c := range reg.Catalogs {
		if postgres.CatalogTable(c.Name) == table {
			if n := find(c.Attributes); n != "" {
				return &fieldInfo{Group: metadata.PermCatalogs, Object: c.Name, Field: n}
			}
		}
	}
	return nil
}

// laterDocInfo - tösiq bölgan hujjatning turi, raqami va sanasi; foydalanuvçi uni köra olmasa nil.
func (s *Server) laterDocInfo(ctx context.Context, p *principal, reg *metadata.SchemaRegistry, le *document.LaterDocumentError) *docRefInfo {
	for _, d := range reg.Documents {
		writes := false
		for _, r := range d.PostRegisterDefs() {
			writes = writes || r.Name == le.Register
		}
		for _, l := range d.PostLedgerDefs() {
			writes = writes || l.Name == le.Ledger
		}
		if !writes {
			continue
		}
		if ref := s.readableDoc(ctx, p, d, le.RecorderID); ref != nil {
			return ref
		}
	}
	return nil
}

// readableDoc - hujjatning turi, raqami va sanasi; foydalanuvçi uni köra olmasa yoki u topilmasa nil.
func (s *Server) readableDoc(ctx context.Context, p *principal, d *metadata.DocumentDef, id string) *docRefInfo {
	if d == nil || !p.can(metadata.PermDocuments, d.Name, metadata.ActionRead) {
		return nil
	}
	recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.DocumentTable(d.Name), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}, Limit: 1})
	if err != nil || len(recs) == 0 || !p.scope(metadata.PermDocuments, d.Name, metadata.ActionRead).matches(recs[0].Fields) {
		return nil
	}
	return &docRefInfo{Name: d.Name, ID: recs[0].ID, Number: recs[0].Fields["number"], Date: recs[0].Fields[metadata.DocumentDateColumn]}
}

// mentionsHidden - texnik matnda foydalanuvçi köra olmaydigan obyekt nomi (yoki jadvali) uçraydimi.
func mentionsHidden(p *principal, reg *metadata.SchemaRegistry, text string) bool {
	if p == nil || p.Admin {
		return false
	}
	words := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return r != '_' && (r < '0' || r > '9') && (r < 'a' || r > 'z')
	}) {
		words[w] = true
	}
	hidden := func(group, name string, tables ...string) bool {
		if objectVisible(p, group, name) {
			return false
		}
		for _, n := range append(tables, strings.ToLower(name)) {
			if words[n] {
				return true
			}
		}
		return false
	}
	for _, x := range reg.Registers {
		if hidden(metadata.PermRegisters, x.Name, postgres.RegisterTable(x.Name)) {
			return true
		}
	}
	for _, x := range reg.AccountingRegisters {
		if hidden(metadata.PermAccountingRegisters, x.Name, postgres.LedgerTable(x.Name)) {
			return true
		}
	}
	for _, x := range reg.InformationRegisters {
		if hidden(metadata.PermInfoRegisters, x.Name, postgres.InfoRegisterTable(x.Name)) {
			return true
		}
	}
	for _, x := range reg.CalculationRegisters {
		if hidden(metadata.PermCalcRegisters, x.Name, postgres.CalcRegisterTable(x.Name)) {
			return true
		}
	}
	for _, x := range reg.Catalogs {
		if hidden(metadata.PermCatalogs, x.Name, postgres.CatalogTable(x.Name)) {
			return true
		}
	}
	for _, x := range reg.Documents {
		if hidden(metadata.PermDocuments, x.Name, postgres.DocumentTable(x.Name)) {
			return true
		}
	}
	return false
}
