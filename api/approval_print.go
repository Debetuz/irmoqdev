package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Kelişuv izi (0.62): kelişuv hujjatning yuborilgan paytdagi mazmuniga bog'lanadi. Iz yuborişda olinadi va har bir qarorda,
// har bir ötkazişda (ötkaziş tranzaksiyasi içida ham) hujjatning hozirgi mazmuni bilan soliştiriladi. Şuning uçun hujjatni
// kim va qaysi yöl bilan özgartirgani muhim emas: tahrir, sana, sörov tili, bazalar almaşuvi, yozilmay qolgan bekor qiliş.
//
// Kiradi: sarlavhaning hamma maydonlari (hisoblanadigani ham), jadval qatorlari tartibi bilan, hujjat sanasining kuni.
// Kirmaydi: tizim ustunlari (versiya, raqam, bosqiç, ötkazilgan va öçiriş belgisi), kun içidagi vaqt (uni ötkaziş qöyadi)
// va taşqi tizim javobi (`post_external.result_fields`, ötkaziş paytida yoziladi).
//
// Böş qiymat (NULL, "", false, {}) izga kirmaydi: sxemaga keyin qöşilgan böş maydon kelişuvni buzmaydi, töldirilgani buzadi.

// approvalPrintRule - iz hisoblaş qoidasining raqami; hisob özgarsa oşiriladi. Boşqa raqamli iz soliştirilmaydi - hujjat qayta
// yuboriladi, "özgargan" deyilmaydi.
const approvalPrintRule = 1

func approvalPrint(doc *metadata.DocumentDef, header map[string]any, sections map[string][]map[string]any) (string, error) {
	day, ok := header[metadata.DocumentDateColumn].(time.Time)
	if !ok {
		return "", fmt.Errorf("Document.%s: kelişuv uçun hujjat sanasi kerak", doc.Name)
	}
	var skip []string
	if doc.PostExternal != nil {
		skip = doc.PostExternal.ResultFields
	}
	content := struct {
		Date     string                         `json:"date"`
		Header   map[string]string              `json:"header"`
		Sections map[string][]map[string]string `json:"sections"`
	}{day.UTC().Format(time.DateOnly), printFields(doc.HeaderFields, header, skip), map[string][]map[string]string{}}
	for _, sec := range doc.TabularOrder {
		for _, row := range sections[sec] {
			content.Sections[sec] = append(content.Sections[sec], printFields(doc.TabularSections[sec], row, nil))
		}
	}
	b, err := json.Marshal(content) // map kalitlari tartiblanadi
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return fmt.Sprintf("%d:%s", approvalPrintRule, hex.EncodeToString(sum[:])), nil
}

func printFields(fields []metadata.FieldDef, values map[string]any, skip []string) map[string]string {
	out := map[string]string{}
	for _, f := range fields {
		if slices.Contains(skip, f.Name) {
			continue
		}
		v, ok := values[f.Name]
		if !ok {
			v = values[strings.ToLower(f.Name)] // ustun nomi
		}
		if s := printValue(f, v); s != "" {
			out[f.Name] = s
		}
	}
	return out
}

// printValue - qiymatning bazaga bog'liq bölmagan yozuvi: 5 va 5.00, bir paytning turli mintaqadagi yozuvi, UUID katta-kiçik
// harfi farq qilmaydi. Böş qiymat - "".
func printValue(f metadata.FieldDef, v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case bool:
		if !x {
			return ""
		}
		return "true"
	case time.Time:
		return x.UTC().Round(time.Microsecond).Format(time.RFC3339Nano) // PostgreSQL mikrosekundgaça saqlaydi
	case []byte:
		v = string(x)
	}
	s := fmt.Sprint(v)
	if s == "" {
		return ""
	}
	if ch, ok := f.RefChartOfCharacteristics(); ok && f.Type == metadata.TypeRef {
		return printChars(ch, s)
	}
	switch f.Type {
	case metadata.TypeDecimal:
		if d, err := decimal.NewFromString(s); err == nil {
			return d.String() // oxiridagi nollarsiz
		}
	case metadata.TypeTimestamp: // xususiyat qiymati
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return printValue(f, t)
		}
	case metadata.TypeUUID, metadata.TypeRef:
		if uuidRe.MatchString(s) { // hisoblar rejasiga havola - kod, u katta-kiçik harfni farqlaydi
			return strings.ToLower(s)
		}
	}
	return s
}

// printChars - xususiyatlar JSON'i: PostgreSQL (JSONB) kalitlar tartibini va böş joyni özgartiradi.
func printChars(ch *metadata.ChartOfCharacteristicsDef, s string) string {
	dec := json.NewDecoder(bytes.NewReader([]byte(s)))
	dec.UseNumber()
	var values map[string]any
	if err := dec.Decode(&values); err != nil {
		return s
	}
	out := map[string]string{}
	for name, v := range values {
		f, _ := ch.Characteristic(name)
		if p := printValue(f, v); p != "" {
			out[name] = p
		}
	}
	if len(out) == 0 {
		return ""
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// samePrintRule - ikkala iz bitta qoida bilan hisoblangan.
func samePrintRule(a, b string) bool {
	ra, _, ok := strings.Cut(a, ":")
	rb, _, _ := strings.Cut(b, ":")
	return ok && ra == rb
}

// bind - holatni hujjatning hozirgi izi bilan soliştiradi; mazmun boşqa bölsa kelişuv bekor: Status "", Reset - oldingi holat.
// Izsiz yoki boşqa qoidadagi eski kelişuv faqat strict bölsa bekor (u nimaga berilgani nomaʼlum). true - bekor bölgan.
func (st *approvalState) bind(print string, strict bool) bool {
	if st.Status != "pending" && st.Status != "approved" || st.Print == print {
		return false
	}
	same := samePrintRule(st.Print, print)
	if !same && !strict {
		return false
	}
	st.Reset = ""
	if same {
		st.Reset = st.Status
	}
	st.Status = ""
	return true
}

// changed - kelişilgan hujjat keyin özgargan.
func (st *approvalState) changed() bool { return st.Status == "" && st.Reset == "approved" }

type postedPrintKey struct{}

// withPostedPrint - mazmuni şu izdagi hujjat hozirgina ötkazilgan edi: özgarmagan bölsa kelişuv soralmaydi.
func withPostedPrint(ctx context.Context, print string) context.Context {
	return context.WithValue(ctx, postedPrintKey{}, print)
}

// approvalGate - ötkazişdan oldin: require_for_post bölsa hujjat faqat kelişilgan mazmuni bilan ötadi. header, sections - aynan
// ötkaziladigan mazmun, period - ötkaziş yozadigan sana. Qaytgan tekşiruvni posting.Input.Check ötkaziş tranzaksiyasi içida
// takrorlaydi (nil - kelişuv kerak emas).
func (s *Server) approvalGate(ctx context.Context, doc *metadata.DocumentDef, id string, header map[string]any, sections map[string][]map[string]any, period time.Time) (func(context.Context, storage.Tx) error, error) {
	check, err := approvalCheck(ctx, doc, id, header, sections, period)
	if err != nil || check == nil {
		return nil, err
	}
	return s.checkTwice(ctx, check)
}

// approvalCheck - approvalGate tekşiruvining özi, kelişuv holati ss dan öqiladi; nil - kelişuv kerak emas.
func approvalCheck(ctx context.Context, doc *metadata.DocumentDef, id string, header map[string]any, sections map[string][]map[string]any, period time.Time) (func(ctx context.Context, ss storage.SettingsStore) error, error) {
	if doc.Approval == nil || !doc.Approval.RequireForPost {
		return nil, nil
	}
	if ctx.Value(noApprovalGateKey{}) != nil || ctx.Value(postedBeforeKey{}) != nil {
		return nil, nil // almaşuvdan kelgan hujjat manbada kelişilgan; yiqilgan tahrirning eski mazmuni qaytarilmoqda
	}
	print, err := approvalPrint(doc, mergeFields(header, map[string]any{metadata.DocumentDateColumn: period}), sections)
	if err != nil {
		return nil, err
	}
	if p, _ := ctx.Value(postedPrintKey{}).(string); p == print {
		return nil, nil
	}
	return func(ctx context.Context, ss storage.SettingsStore) error {
		st, err := readApproval(ctx, ss, doc.Name, id)
		if err != nil {
			return err
		}
		st.bind(print, true)
		switch {
		case st.Status == "approved":
			return nil
		case st.changed():
			return fmt.Errorf("%w: %s", errApprovalChanged, doc.Name)
		}
		return fmt.Errorf("%w: %s avval kelishilishi kerak", errApprovalRequired, doc.Name)
	}, nil
}

// approvalPostedError - ötkazilgan hujjat tahririda kelişuv yetişmasa nima qiliş kerakligi boşqaça: avval ötkazişdan çiqariladi.
func approvalPostedError(doc *metadata.DocumentDef, err error) error {
	if errors.Is(err, errApprovalChanged) || errors.Is(err, errApprovalRequired) {
		return fmt.Errorf("%w: %s", errApprovalPosted, doc.Name)
	}
	return err
}

// checkTwice - tekşiruvni hozir bajaradi va posting.Input.Check uçun qaytaradi: u ötkaziş tranzaksiyasi içida takrorlanadi.
func (s *Server) checkTwice(ctx context.Context, check func(context.Context, storage.SettingsStore) error) (func(context.Context, storage.Tx) error, error) {
	ss, err := s.settingsStore()
	if err != nil {
		return nil, err
	}
	if err := check(ctx, ss); err != nil {
		return nil, err
	}
	return func(ctx context.Context, tx storage.Tx) error { return checkInTx(ctx, tx, check) }, nil
}

func checkInTx(ctx context.Context, tx storage.Tx, check func(context.Context, storage.SettingsStore) error) error {
	ts, ok := tx.(storage.SettingsStore)
	if !ok {
		return fmt.Errorf("bu ombor kelişuvni ötkaziş tranzaksiyasida öqiy olmaydi")
	}
	return check(ctx, ts)
}

// approvalGateEdit - ötkazilgan hujjatni tahrirlab qayta ötkaziş: yangi mazmun hujjat ötkazişdan çiqarilişidan OLDIN
// tekşiriladi (document.Update kabi: berilgan maydon va bölimlar, keyin formulalar). Qaytgan ctx bilan özgarmagan mazmun
// kelişuvsiz qayta ötadi.
func (s *Server) approvalGateEdit(ctx context.Context, doc *metadata.DocumentDef, id string, old map[string]any, oldSections map[string][]map[string]any, header map[string]any, sections map[string][]map[string]any) (context.Context, error) {
	if doc.Approval == nil || !doc.Approval.RequireForPost {
		return ctx, nil
	}
	print, err := approvalPrint(doc, old, oldSections)
	if err != nil {
		return ctx, err
	}
	ctx = withPostedPrint(ctx, print)
	merged, given := mergeFields(old, header), make(map[string][]map[string]any, len(sections))
	for sec, rows := range sections {
		given[sec] = make([]map[string]any, len(rows))
		for i, row := range rows {
			given[sec][i] = mergeFields(row, nil)
		}
	}
	err = document.ApplyFormulas(doc, merged, nil, given, func(sec string) ([]map[string]any, error) { return oldSections[sec], nil })
	if err != nil {
		return ctx, err
	}
	for sec, rows := range oldSections {
		if _, ok := given[sec]; !ok {
			given[sec] = rows
		}
	}
	day, _ := merged[metadata.DocumentDateColumn].(time.Time)
	_, err = s.approvalGate(ctx, doc, id, merged, given, day)
	return ctx, approvalPostedError(doc, err)
}

// approvalBeforeWrite - hujjat yozilişidan oldin: amaldagi, lekin izsiz (0.61 dan qolgan) yoki boşqa qoidadagi kelişuvga
// hozirgi mazmunning izi yoziladi, şunda approvalAfterWrite özgargan-özgarmaganini ajratadi (aks holda özgarişsiz saqlaş ham
// bekor qilardi). Kelişuvi şart qoralamaga yozilmaydi: u baribir qayta yuboriladi. Ötkazilgani va töxtagan navbatdagisi
// (ötkazilgan edi) - yoziladi.
// Xato bölsa hujjat yozilmaydi: aks holda keyingi yozuv özgargan mazmunni kelişilgan deb belgilardi.
func (s *Server) approvalBeforeWrite(ctx context.Context, doc *metadata.DocumentDef, id string) error {
	if doc.Approval == nil {
		return nil
	}
	s.approvalMu.Lock()
	defer s.approvalMu.Unlock()
	unknown := func() (*approvalState, error) { // nil - iz yozişga hojat yöq
		st, err := s.loadApproval(ctx, doc.Name, id)
		if err != nil || st.Status != "pending" && st.Status != "approved" || samePrintRule(st.Print, fmt.Sprintf("%d:", approvalPrintRule)) {
			return nil, err
		}
		return st, nil
	}
	if st, err := unknown(); st == nil {
		return err
	}
	header, sections, err := s.fetchDocument(ctx, doc, id)
	if errors.Is(err, storage.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if doc.Approval.RequireForPost && header.Fields["posted"] != true {
		if queued, err := s.queuedIDs(ctx); err != nil || queued[id] == nil {
			return err
		}
	}
	print, err := approvalPrint(doc, header.Fields, sections)
	if err != nil {
		return err
	}
	// Holat mazmundan KEYIN yana öqiladi: hali ham izsiz bölsa, boşqa server ham şu mazmunni özgartirmagan.
	st, err := unknown()
	if st == nil {
		return err
	}
	st.Print = print
	return s.saveApproval(ctx, doc.Name, id, st)
}

// approvalAfterWrite - hujjat yozilgandan keyin: mazmun kelişilganidan (yoki yuborilganidan) farq qilsa kelişuv bekor qilinadi
// va tarixga yoziladi. Ötkazişni bu yozuv emas, approvalGate töxtatadi: bu yerdagi xato xavfsiz.
func (s *Server) approvalAfterWrite(ctx context.Context, doc *metadata.DocumentDef, id, user string) {
	if doc.Approval == nil {
		return
	}
	s.approvalMu.Lock()
	defer s.approvalMu.Unlock()
	prev, header, err := s.resetApproval(ctx, doc, id)
	if err != nil {
		slog.Warn("kelişuvni bekor qilib bölmadi", "object", doc.Name, "id", id, "err", err)
		return
	}
	if prev != "" {
		s.approvalEvent(ctx, doc, header, "approval_reset", user, prev)
	}
}

// resetApproval - bekor bölgan kelişuvning oldingi holati ("" - bekor bölmagan) va solişturilgan qator.
func (s *Server) resetApproval(ctx context.Context, doc *metadata.DocumentDef, id string) (string, storage.Record, error) {
	st, err := s.loadApproval(ctx, doc.Name, id)
	if err != nil || st.Status != "pending" && st.Status != "approved" {
		return "", storage.Record{}, err
	}
	header, sections, err := s.fetchDocument(ctx, doc, id)
	if err != nil {
		return "", storage.Record{}, err
	}
	print, err := approvalPrint(doc, header.Fields, sections)
	if err != nil {
		return "", storage.Record{}, err
	}
	prev := st.Status
	if !st.bind(print, true) {
		return "", storage.Record{}, nil
	}
	return prev, header, s.saveApproval(ctx, doc.Name, id, st)
}

// boundApproval - hujjatning körsatiladigan kelişuv holati (hozirgi mazmuniga nisbatan). Izsiz eski kelişuv: hujjat hali
// ötkazilmagan va kelişuv şart bölsa qayta yuboriladi, qolganida avvalgidek körinadi.
func (s *Server) boundApproval(ctx context.Context, doc *metadata.DocumentDef, id string, header storage.Record, sections map[string][]map[string]any) (*approvalState, string, error) {
	st, err := s.loadApproval(ctx, doc.Name, id)
	if err != nil {
		return nil, "", err
	}
	print, err := approvalPrint(doc, header.Fields, sections)
	if err != nil {
		return nil, "", err
	}
	posted, _ := header.Fields["posted"].(bool)
	st.bind(print, doc.Approval.RequireForPost && !posted)
	return st, print, nil
}

// printQueue - qayta ötkaziş navbati: kelişuv şart bölgan hujjatlar ötkazişdan çiqarilişidan oldin ötkazilgan mazmunining
// izi yozib qöyiladi. Navbat töxtasa bu hujjatlar oddiy qoralama kabi tahrirlanadi.
func (s *Server) printQueue(ctx context.Context, q *repostQueue) (changed bool, err error) {
	for i := range q.Items {
		it := &q.Items[i]
		doc := s.reg().Documents[it.Doc]
		if doc == nil || doc.Approval == nil || !doc.Approval.RequireForPost || it.Print != "" {
			continue
		}
		header, sections, err := s.fetchDocument(ctx, doc, it.ID)
		if errors.Is(err, storage.ErrNotFound) {
			continue
		}
		if err != nil {
			return false, err
		}
		if header.Fields["posted"] != true { // 0.61 gaça töxtagan navbat: ötkazilgan mazmuni endi nomaʼlum
			continue
		}
		if it.Print, err = approvalPrint(doc, mergeFields(header.Fields, map[string]any{metadata.DocumentDateColumn: it.Period}), sections); err != nil {
			return false, err
		}
		changed = true
	}
	return changed, nil
}

// approvalGateQueued - navbatdagi hujjat ötkazilgan edi: mazmuni öşa bölsa kelişuv soralmaydi, navbat turganda özgargan
// bölsa soraladi. Izsiz (0.61 dan qolgan) navbatda ötkazilgan mazmun nomaʼlum: kelişuviga tegilmagan (har qanday özgariş uni
// bekor qiladi) yoki şu bazada kelişuvga umuman yuborilmagan hujjat ötadi, qolganida kelişuv soraladi.
func (s *Server) approvalGateQueued(ctx context.Context, doc *metadata.DocumentDef, it *repostItem, header map[string]any, sections map[string][]map[string]any) (func(context.Context, storage.Tx) error, error) {
	check, err := approvalCheckQueued(ctx, doc, it, header, sections, it.Period)
	if err != nil || check == nil {
		return nil, err
	}
	return s.checkTwice(ctx, check)
}

func approvalCheckQueued(ctx context.Context, doc *metadata.DocumentDef, it *repostItem, header map[string]any, sections map[string][]map[string]any, period time.Time) (func(context.Context, storage.SettingsStore) error, error) {
	check, err := approvalCheck(withPostedPrint(ctx, it.Print), doc, it.ID, header, sections, period)
	if err != nil || check == nil || it.Print != "" {
		return check, err
	}
	return func(ctx context.Context, ss storage.SettingsStore) error {
		required := check(ctx, ss)
		if !errors.Is(required, errApprovalRequired) {
			return required
		}
		st, err := readApproval(ctx, ss, doc.Name, it.ID)
		if err != nil {
			return err
		}
		if st.Status == "approved" || st.Round == 0 {
			return nil
		}
		return required
	}, nil
}

// approvalGatePost - foydalanuvçi hujjatni özi ötkazmoqda. Hujjat töxtagan navbatda bölsa «Davom etiş» bilan bir xil qoida
// (approvalGateQueued): navbat uni kelişuvsiz ötkazadi-yu, qölda ötkaziş rad etilardi (O25). Navbat ötkaziş tranzaksiyasi
// içida qayta öqiladi: orada hujjat undan çiqarilgan bölişi mumkin.
func (s *Server) approvalGatePost(ctx context.Context, doc *metadata.DocumentDef, id string, header map[string]any, sections map[string][]map[string]any, period time.Time) (func(context.Context, storage.Tx) error, error) {
	own, err := approvalCheck(ctx, doc, id, header, sections, period)
	if err != nil || own == nil {
		return nil, err
	}
	return s.checkTwice(ctx, func(ctx context.Context, ss storage.SettingsStore) error {
		refused := own(ctx, ss)
		if !errors.Is(refused, errApprovalRequired) && !errors.Is(refused, errApprovalChanged) {
			return refused
		}
		q, err := readRepostQueue(ctx, ss)
		if err != nil {
			return err
		}
		it := q.waiting(id)
		if it == nil {
			return refused
		}
		check, err := approvalCheckQueued(ctx, doc, it, header, sections, period)
		if err != nil || check == nil {
			return err
		}
		return check(ctx, ss)
	})
}
