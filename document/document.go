package document

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/internal/sequence"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// ---------------------------------------------------------------------------
// Create
// ---------------------------------------------------------------------------

// Create — yangi hujjat yozuvi yaratadi: sarlavha (header) + tabel qismlar
// (sections), bitta tranzaksiyada (atomik). Yaratilgan hujjat boshlang'ich
// holatda: posted=false, deleted=false, version=1 (bularni chaqiruvchi
// ALOHIDA bermaydi — DDL DEFAULT orqali o'rnatiladi, xuddi Catalog Insert'i
// kabi).
//
// header — Document.HeaderFields'da e'lon qilingan HAR BIR maydon uchun
// aniq bitta qiymat (barcha header maydonlar NOT NULL — qarang: ddl.go,
// documentDDL). sections — Document.TabularOrder'dagi HAR BIR bo'lim uchun
// (bo'sh bo'lishi mumkin — qatorlar yo'q degani, lekin xarita kaliti sifatida
// bo'lishi shart emas, faqat mavjud bo'lganlari tekshiriladi).
//
// Qaytadi: yangi hujjatning ID'si (UUIDv7).
func Create(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, header map[string]any, sections map[string][]map[string]any) (string, error) {
	if doc == nil {
		return "", fmt.Errorf("document: Create: doc (metadata.DocumentDef) nil bo'lishi mumkin emas")
	}
	if header == nil {
		header = map[string]any{}
	}
	if err := prepareCreate(doc, header, sections); err != nil {
		return "", fmt.Errorf("document: Create: %s: %w", doc.Name, err)
	}

	tx, err := store.BeginTx(ctx)
	if err != nil {
		return "", fmt.Errorf("document: Create: %s: tranzaksiya ochilmadi: %w", doc.Name, err)
	}
	finished := false
	defer func() {
		if !finished {
			_ = tx.Rollback(ctx)
		}
	}()
	id, err := createInTx(ctx, tx, doc, "", header, sections)
	if err != nil {
		return "", err
	}
	if err := LogCreated(ctx, tx, doc, id, header); err != nil {
		return "", fmt.Errorf("document: Create: %s: %w", doc.Name, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("document: Create: %s: commit xatosi: %w", doc.Name, err)
	}
	finished = true
	return id, nil
}

// LogCreated - yaratiş hodisasi (storage.LogAction); CreateTx çaqiruvçisi uni öz tranzaksiyasida çaqiradi.
func LogCreated(ctx context.Context, tx storage.Tx, doc *metadata.DocumentDef, id string, header map[string]any) error {
	return storage.LogAction(ctx, tx, storage.ObjectAction{Kind: "document", Object: doc.Name, ID: id, Action: "create", Row: header})
}

// CreateTx — Create'ning chaqiruvchi tranzaksiyasi ichidagi varianti (2026-12-01, HTTP servislar:
// bir nechta element va hujjat bitta tranzaksiyada). Commit/Rollback — chaqiruvchining ishi.
func CreateTx(ctx context.Context, tx storage.Tx, doc *metadata.DocumentDef, header map[string]any, sections map[string][]map[string]any) (string, error) {
	if doc == nil {
		return "", fmt.Errorf("document: CreateTx: doc (metadata.DocumentDef) nil bo'lishi mumkin emas")
	}
	if header == nil {
		header = map[string]any{}
	}
	if err := prepareCreate(doc, header, sections); err != nil {
		return "", fmt.Errorf("document: Create: %s: %w", doc.Name, err)
	}
	return createInTx(ctx, tx, doc, "", header, sections)
}

// CreateTxWithID — CreateTx, lekin id chaqiruvchidan (2026-12-07: skript `documents.X.add` id'ni oldindan
// qaytaradi). id UUID bo'lishi shart.
func CreateTxWithID(ctx context.Context, tx storage.Tx, doc *metadata.DocumentDef, id string, header map[string]any, sections map[string][]map[string]any) (string, error) {
	if _, err := uuid.Parse(id); err != nil {
		return "", fmt.Errorf("document: Create: id UUID emas: %q", id)
	}
	if doc == nil {
		return "", fmt.Errorf("document: CreateTx: doc (metadata.DocumentDef) nil bo'lishi mumkin emas")
	}
	if header == nil {
		header = map[string]any{}
	}
	if err := prepareCreate(doc, header, sections); err != nil {
		return "", fmt.Errorf("document: Create: %s: %w", doc.Name, err)
	}
	return createInTx(ctx, tx, doc, id, header, sections)
}

func createInTx(ctx context.Context, tx storage.Tx, doc *metadata.DocumentDef, givenID string, header map[string]any, sections map[string][]map[string]any) (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("document: Create: UUIDv7 generatsiyasida xato: %w", err)
	}
	if givenID != "" {
		id = uuid.MustParse(givenID)
	}

	docTable := postgres.DocumentTable(doc.Name)

	// Hujjat raqami (2026-09-17) — FAQAT `numbering:` e'lon qilingan bo'lsa,
	// SHU tranzaksiya ichida ajratiladi: hisoblagich qatori qulflanadi, ya'ni
	// parallel ikki hujjat bir xil raqam olmaydi; yozuv muvaffaqiyatsiz bo'lsa
	// (Rollback) raqam ham berilmagan holicha qoladi.
	//
	// Davr kaliti YARATISH VAQTIga qarab hisoblanadi (hujjat sarlavhasidagi
	// "sana" maydoniga EMAS): metadata darajasida "qaysi header maydon sanani
	// bildiradi" degan konstruktsiya hali yo'q — xuddi posting.Input.Period
	// chaqiruvchidan ANIQ so'ralishining sababi (qarang posting/post.go).
	fields := header
	if doc.Numbering != nil && !doc.Numbering.AssignOnPost { // assign: post — raqam o'tkazishda (posting.Post)
		// Davr kaliti hujjat sanasidan (2026-12-06, 1C kabi); validateHeader uni doim to'ldiradi.
		now, _ := header[metadata.DocumentDateColumn].(time.Time)
		if now.IsZero() {
			now = metadata.WallClock(time.Now())
		}
		seq, err := tx.NextNumber(ctx, doc.Name, doc.Numbering.PeriodKey(now))
		if err != nil {
			return "", fmt.Errorf("document: Create: %s: raqam ajratilmadi: %w", doc.Name, err)
		}
		number, err := doc.Numbering.FormatCtx(ctx, seq, now)
		if err != nil {
			return "", fmt.Errorf("document: Create: %s: %w", doc.Name, err)
		}
		fields = make(map[string]any, len(header)+1)
		for k, v := range header {
			fields[k] = v
		}
		fields[colNumber] = number
	}

	headerRec := storage.Record{Table: docTable, ID: id.String(), Fields: fields}
	if err := tx.BulkInsert(ctx, docTable, []storage.Record{headerRec}); err != nil {
		return "", fmt.Errorf("document: Create: %s: sarlavha yozilmadi: %w", doc.Name, err)
	}

	for _, secName := range doc.TabularOrder {
		rows := sections[secName]
		if len(rows) == 0 {
			continue
		}
		secTable := postgres.DocumentSectionTable(doc.Name, secName)
		recs := sectionRecords(secTable, id.String(), rows)
		if err := tx.BulkInsert(ctx, secTable, recs); err != nil {
			return "", fmt.Errorf("document: Create: %s.%s: %w", doc.Name, secName, err)
		}
	}

	return id.String(), nil
}

// sectionRecords — bitta tabel qismining qator xaritalarini storage.Record'ga
// aylantiradi: "doc_id" va "line_no" (1'dan boshlab, berilgan tartibda)
// implicit maydonlar sifatida qo'shiladi. Record.ID ATAYLAB bo'sh ("") —
// bu jadvalda sinтетик id ustuni yo'q (kompozit PRIMARY KEY (doc_id,
// line_no), qarang: storage/types.go, Record doc-izohi).
func sectionRecords(table, docID string, rows []map[string]any) []storage.Record {
	recs := make([]storage.Record, len(rows))
	for i, row := range rows {
		fields := make(map[string]any, len(row)+2)
		for k, v := range row {
			fields[k] = v
		}
		fields["doc_id"] = docID
		fields["line_no"] = int64(i + 1)
		recs[i] = storage.Record{Table: table, ID: "", Fields: fields}
	}
	return recs
}

// ---------------------------------------------------------------------------
// Update
// ---------------------------------------------------------------------------

// Update — mavjud hujjatni tahrirlaydi. FAQAT posted == false bo'lganda
// ruxsat etiladi (1С'dagi "ўтказилган ҳужжат таҳрирланмайди" qoidasi —
// business rule emas, STRUCTURAL invariant, chunki colPosted ustuni
// allaqachon DDL'da bor).
//
// header — QISMAN yangilanadi: faqat shu xaritada berilgan maydonlar
// o'zgaradi (bo'sh/nil bo'lsa — header umuman o'zgarmaydi). Optimistic
// concurrency avtomatik: joriy version o'qilib, storage.Tx.Update'ga
// uzatiladi (boshqa parallel tahrir bo'lsa — storage.ErrStaleState).
//
// sections — bu xaritada NOMI KO'RSATILGAN har bir bo'lim TO'LIQ
// almashtiriladi (eski qatorlar o'chirilib, yangilari — 1'dan qayta
// raqamlanib — yoziladi); xaritada YO'Q bo'lim o'zgarmaydi. Bo'limni
// bo'shatish uchun bo'sh (lekin nil emas) slice bering.
func Update(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string, header map[string]any, sections map[string][]map[string]any) error {
	_, err := UpdateAt(ctx, store, doc, id, 0, header, sections)
	return err
}

// UpdateAt - Update, lekin hujjat expect versiyasida bölsagina (0 - tekşirilmaydi): forma oçilgandan keyin boşqa odam
// saqlagan bölsa ErrStaleState, uning işi öçib ketmaydi. Natija - yangi versiya.
func UpdateAt(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string, expect int64, header map[string]any, sections map[string][]map[string]any) (int64, error) {
	if doc == nil {
		return 0, fmt.Errorf("document: Update: doc (metadata.DocumentDef) nil bo'lishi mumkin emas")
	}
	if id == "" {
		return 0, fmt.Errorf("document: Update: %s: id bo'sh bo'lishi mumkin emas", doc.Name)
	}
	if header == nil {
		header = map[string]any{}
	}
	if err := applyRowFormulas(doc, sections, false); err != nil {
		return 0, fmt.Errorf("document: Update: %s: %w", doc.Name, err)
	}
	if len(header) > 0 {
		if err := validateHeader(doc, header, false); err != nil {
			return 0, fmt.Errorf("document: Update: %s: %w", doc.Name, AtObject(err, metadata.PermDocuments, doc.Name))
		}
	}
	for secName, rows := range sections {
		if _, ok := doc.TabularSections[secName]; !ok {
			return 0, fmt.Errorf("document: Update: %s: noma'lum tabel qismi %q", doc.Name, secName)
		}
		if err := validateSectionRows(doc, secName, rows); err != nil {
			return 0, fmt.Errorf("document: Update: %s: %w", doc.Name, err)
		}
	}

	docTable := postgres.DocumentTable(doc.Name)
	cur, err := findByID(ctx, store, docTable, id)
	if err != nil {
		return 0, fmt.Errorf("document: Update: %s (%s): %w", doc.Name, id, err)
	}
	if posted, _ := cur.Fields["posted"].(bool); posted {
		return 0, fmt.Errorf("document: Update: %s (%s): %w — tahrirlashdan oldin Unpost qiling", doc.Name, id, ErrAlreadyPosted)
	}
	if err := checkRow(ctx, cur.Fields); err != nil {
		return 0, fmt.Errorf("document: Update: %s (%s): %w", doc.Name, id, err)
	}
	version, _ := cur.Fields["version"].(int64)
	if expect > 0 && expect != version {
		return 0, fmt.Errorf("document: Update: %s (%s): %w — hujjat forma oçilgandan keyin özgargan, qayta oçing", doc.Name, id, storage.ErrStaleState)
	}
	if err := prepareUpdate(ctx, store, doc, id, cur, header, sections); err != nil {
		return 0, fmt.Errorf("document: Update: %s (%s): %w", doc.Name, id, err)
	}

	tx, err := store.BeginTx(ctx)
	if err != nil {
		return 0, fmt.Errorf("document: Update: %s (%s): tranzaksiya ochilmadi: %w", doc.Name, id, err)
	}
	finished := false
	defer func() {
		if !finished {
			_ = tx.Rollback(ctx)
		}
	}()

	// Sarlavha HAR DOIM versiya tekşiruvi bilan yoziladi (2026-12-19). Avval faqat tabel qismlari özgarganda sarlavhaga
	// tegilmasdi: versiya oşmas va tekşirilmas edi - şu orada ötkazilgan hujjat tahrirlanib qolar (hujjat va registr
	// farq qilar), ötkaziş esa özi öqigan eski mazmunni yangi versiya ustiga yozar edi. Sarlavha maydoni berilmagan
	// bölsa `posted = false` qayta yoziladi (yuqorida tekşirilgan qiymat) - versiya oşadi, poyga bölsa ErrStaleState.
	headerFields := header
	if len(headerFields) == 0 && len(sections) > 0 {
		headerFields = map[string]any{"posted": false}
	}
	if len(headerFields) > 0 {
		if err := tx.Update(ctx, docTable, id, headerFields, version); err != nil {
			return 0, fmt.Errorf("document: Update: %s (%s): sarlavha: %w", doc.Name, id, err)
		}
	}

	for secName, rows := range sections {
		secTable := postgres.DocumentSectionTable(doc.Name, secName)
		if _, err := tx.DeleteWhere(ctx, secTable, []storage.Condition{
			{Column: "doc_id", Op: storage.OpEq, Value: id},
		}); err != nil {
			return 0, fmt.Errorf("document: Update: %s (%s): %s eski qatorlarini o'chirishda xato: %w", doc.Name, id, secName, err)
		}
		if len(rows) == 0 {
			continue
		}
		recs := sectionRecords(secTable, id, rows)
		if err := tx.BulkInsert(ctx, secTable, recs); err != nil {
			return 0, fmt.Errorf("document: Update: %s (%s): %s yozishda xato: %w", doc.Name, id, secName, err)
		}
	}

	if err := storage.LogAction(ctx, tx, storage.ObjectAction{Kind: "document", Object: doc.Name, ID: id, Action: "update", Row: rowAfter(cur.Fields, header)}); err != nil {
		return 0, fmt.Errorf("document: Update: %s (%s): %w", doc.Name, id, err)
	}
	after := version + int64(min(len(headerFields), 1))
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("document: Update: %s (%s): commit xatosi: %w", doc.Name, id, err)
	}
	finished = true
	return after, nil
}

// PrepareHeaderUpdate (2026-12-07, so'rov tilidagi UPDATE) — Update'ning sarlavha qismi YOZMASDAN: maydonlar
// tekshiruvi, o'tkazilgan hujjat rad etiladi (ErrAlreadyPosted), formulalar va required_when (header'ga
// hisoblangan qiymatlar qo'shiladi). Qaytgan version bilan chaqiruvchi o'z tranzaksiyasida tx.Update qiladi -
// ko'p hujjatni bitta tranzaksiyada o'zgartirish uchun.
func PrepareHeaderUpdate(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string, header map[string]any) (int64, error) {
	if err := validateHeader(doc, header, false); err != nil {
		return 0, fmt.Errorf("document: %s: %w", doc.Name, AtObject(err, metadata.PermDocuments, doc.Name))
	}
	cur, err := findByID(ctx, store, postgres.DocumentTable(doc.Name), id)
	if err != nil {
		return 0, fmt.Errorf("document: %s (%s): %w", doc.Name, id, err)
	}
	if posted, _ := cur.Fields["posted"].(bool); posted {
		return 0, fmt.Errorf("document: %s (%s): %w — avval o'tkazishdan chiqaring", doc.Name, id, ErrAlreadyPosted)
	}
	version, _ := cur.Fields["version"].(int64)
	if err := prepareUpdate(ctx, store, doc, id, cur, header, nil); err != nil {
		return 0, fmt.Errorf("document: %s (%s): %w", doc.Name, id, err)
	}
	return version, nil
}

// ---------------------------------------------------------------------------
// Unpost
// ---------------------------------------------------------------------------

// Unpost — hujjatning "ўтказилган" holatini bekor qiladi: haqiqiy DELETE
// (сторно EMAS — qarang: CLAUDE.md, "Unpost va Append-Only qoidasi",
// 2026-09-05, avvalgi qarorning ONGLI ravishda bekor qilinishi), lekin
// QAT'IY xavfsizlik sharti bilan:
//
//	Ushbu hujjatning har bir Movement'i tegishli (registr, o'lchov) kaliti
//	bo'yicha — shu hujjatning davridan (period) KEYIN, BOSHQA hech qanday
//	hujjat o'sha kalitga harakat yozmagan bo'lsagina ruxsat etiladi.
//
// Shart bajarilmasa — rad etiladi, ANIQ xato bilan (qaysi hujjatni oldin
// Unpost qilish kerakligi ko'rsatilgan holda — qarang: storage.LaterMovement.
// BlockingRecorderID). Bu — to'liq Sequence Tracker (hali qurilmagan, qarang:
// ROADMAP.md §6.2) TALAB QILMAYDIGAN, lekin baribir xavfsiz oraliq yechim.
//
// Bosqich B (2026-09-06) — AYNAN SHU XAVFSIZLIK SHARTI endi `Document.
// PostLedgerDefs()` orqali e'lon qilingan har bir AccountingRegister
// (ledger_<Nom>) uchun ham qo'llaniladi: har bir provodkaning debit VA
// credit tomoni (o'z subconto to'plami bilan) alohida "tegilgan kalit"
// sifatida tekshiriladi (`storage.LaterLedgerEntryCheck` — ledger jadvali
// ASIMMETRIK, bitta qator IKKI hisobga tegishli, qarang: storage/types.go).
// Qulflash (Lock) BITTA chaqiruvda — registr VA ledger kalitlari birga
// (`Tx.Lock`ning "barcha kerakli kalitlar bitta chaqiruvda" shartiga mos,
// qarang: posting/post.go, xuddi shunday Post() ichida).
func Unpost(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string) error {
	if doc == nil {
		return fmt.Errorf("document: Unpost: doc (metadata.DocumentDef) nil bo'lishi mumkin emas")
	}
	if id == "" {
		return fmt.Errorf("document: Unpost: %s: id bo'sh bo'lishi mumkin emas", doc.Name)
	}

	docTable := postgres.DocumentTable(doc.Name)
	cur, err := findByID(ctx, store, docTable, id)
	if err != nil {
		return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
	}
	if err := checkRow(ctx, cur.Fields); err != nil {
		return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
	}
	posted, _ := cur.Fields["posted"].(bool)
	if !posted {
		return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, ErrNotPosted)
	}
	if err := beforeOf(ctx).unpost(cur.Fields); err != nil {
		return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
	}
	return unpostDocument(ctx, store, doc, id, cur, nil)
}

// unpostDocument — Unpost'ning asosiy qismi: `cur` — allaqachon o'qilgan va
// posted=true ekani tekshirilgan hujjat qatori. extra — 2.5-qadamdagi
// hujjat yozuviga "posted": false bilan BIRGA yoziladigan qo'shimcha
// maydonlar (masalan SetDeletionMark uchun "deleted": true) — shu tufayli
// "o'tkazishni bekor qilish + o'chirishga belgilash" BITTA tranzaksiyada,
// atomik bajariladi (2026-09-18).
func unpostDocument(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string, cur storage.Record, extra map[string]any) error {
	_, inTx := store.(*storage.TxEngine) // butun tranzaksiyani çaqiruvçi (tahrir) özi takrorlaydi
	exclusive := doc.ClosesPeriod        // sozlamalar qulfi; davr yopuvçi hujjat sanani özi yozişi mumkin
	for attempt := 1; ; attempt++ {
		err := unpostOnce(ctx, store, doc, id, cur, extra, &exclusive)
		if inTx || !errors.Is(err, storage.ErrTxRestart) {
			return err
		}
		if attempt == unpostAttempts {
			return fmt.Errorf("%w (%w)", storage.ErrStaleState, err)
		}
	}
}

// lastClosing - taqiqlaş sanasi aynan şu davr yopuvçi hujjat qöygan kunmi: şunda bekor qiliş davrni qayta oçadi, sana prev ga
// qaytadi. Keyingi davr yopilgan yoki şu kunni keyin boşqa hujjat ham yopgan bölsa - PeriodLockedError (faqat eng söngi
// yopilişni bekor qiliş mumkin); sanani kimdir oldinga surgan bölsa - false: u endi hujjatniki emas va özgartirilmaydi.
// st - Engine yoki Tx.
func lastClosing(ctx context.Context, st any, doc *metadata.DocumentDef, id string) (last bool, prev string, err error) {
	if !doc.ClosesPeriod {
		return false, "", nil
	}
	day, prev, ok, err := storage.ClosedPeriod(ctx, st, id)
	if err != nil {
		return false, "", fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
	}
	if !ok {
		return false, "", nil
	}
	lock, has, err := storage.LockDate(ctx, st)
	if err != nil {
		return false, "", fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
	}
	if !has {
		return false, "", nil
	}
	at := lock.Format("2006-01-02")
	if at > day {
		return false, "", &storage.PeriodLockedError{Lock: lock,
			Err: fmt.Errorf("document: Unpost: %s (%s): %w: keyingi davr yopilgan (taqiqlash sanasi %s) - avval keyingi yopilishni bekor qiling",
				doc.Name, id, storage.ErrPeriodLocked, lock.Format("02.01.2006"))}
	}
	if at < day {
		return false, prev, nil
	}
	last, listed, err := storage.LastCloser(ctx, st, id, day)
	if err != nil {
		return false, "", fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
	}
	if !listed {
		other, err := closedByOther(ctx, st, doc, id, day)
		if err != nil {
			return false, "", fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
		}
		if other != "" {
			return false, "", &storage.PeriodLockedError{Lock: lock,
				Err: fmt.Errorf("document: Unpost: %s (%s): %w: %s ni boşqa hujjat ham yopgan (%s), qaysi biri keyin yopgani maʼlum emas "+
					"(0.63.5 dan oldingi yozuv) - taqiqlaş sanasini oldinga surib bekor qiling, keyin sanani qöying",
					doc.Name, id, storage.ErrPeriodLocked, lock.Format("02.01.2006"), other)}
		}
	} else if !last {
		return false, "", &storage.PeriodLockedError{Lock: lock,
			Err: fmt.Errorf("document: Unpost: %s (%s): %w: %s ni keyin boşqa hujjat ham yopgan - avval uni bekor qiling",
				doc.Name, id, storage.ErrPeriodLocked, lock.Format("02.01.2006"))}
	}
	return true, prev, nil
}

// closedByOther - şu kunni yopgan va hali ötkazilgan boşqa hujjat (böş - yöq). Yopganlar röyxati bölmagan eski yozuvlar uçun
// (O48): tartibni tiklab bölmaydi, hujjat raqami ham, vaqti ham qaysi biri keyin yopganini isbotlamaydi.
func closedByOther(ctx context.Context, st any, doc *metadata.DocumentDef, id, day string) (string, error) {
	r, ok := st.(finder)
	if !ok {
		return "", nil
	}
	ids, err := storage.ClosersOf(ctx, r, day)
	if err != nil {
		return "", err
	}
	types := []string{doc.Name} // sxema berilmagan: boşqa turdagi hujjat topilmaydi va ehtiyotan ötkazilgan deb olinadi
	reg, _ := ctx.Value(schemaKey{}).(*metadata.SchemaRegistry)
	if reg != nil {
		types = slices.Sorted(maps.Keys(reg.Documents))
	}
	for _, other := range ids {
		if other == id {
			continue
		}
		found := false
		for _, name := range types {
			recs, err := r.Find(ctx, storage.Query{Table: postgres.DocumentTable(name), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: other}}})
			if err != nil {
				return "", err
			}
			if len(recs) > 0 {
				if found = true; recs[0].Fields["posted"] == true {
					return name + " " + other, nil
				}
				break
			}
		}
		if !found && reg == nil {
			return other, nil
		}
	}
	return "", nil
}

// PeriodLock - hujjat taqiqlaş sanasi bilan yopiqmi (ctx dagi foydalanuvçi uçun): ötkazilgani - bekor qiliş bilan bir qarorda
// (unpostLock), qoralama - sanasi böyiça. Yopiq bölsa storage.PeriodLockedError, undagi sana - umumiy va rol sanasining
// keyingisi. ctx - WithSchema bilan, Unpost dagidek.
func PeriodLock(ctx context.Context, st any, doc *metadata.DocumentDef, id string, cur storage.Record) error {
	var byDate error
	if d, ok := documentDate(cur); ok {
		byDate = storage.CheckPeriodLock(ctx, st, d)
	}
	if posted, _ := cur.Fields["posted"].(bool); !posted {
		return byDate
	}
	_, _, err := unpostLock(ctx, st, doc, id, cur)
	var own, common *storage.PeriodLockedError
	if errors.As(err, &own) && errors.As(byDate, &common) && common.Lock.After(own.Lock) {
		return byDate
	}
	return err
}

// unpostLock - bekor qiliş taqiqlaş sanasiga qarşi emasmi. reopen - davr yopuvçi hujjat öz davrini qayta oçadi (lastClosing):
// umumiy sana tekşirilmaydi (u şu hujjatniki), foydalanuvçining rol sanasi esa amal qiladi (0.59).
func unpostLock(ctx context.Context, st any, doc *metadata.DocumentDef, id string, cur storage.Record) (reopen bool, prev string, err error) {
	if reopen, prev, err = lastClosing(ctx, st, doc, id); err != nil {
		return false, "", err
	}
	check := storage.CheckPeriodLock
	if reopen {
		check = storage.CheckRoleLock
	}
	if d, ok := documentDate(cur); ok {
		if err := check(ctx, st, d); err != nil {
			return false, "", fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
		}
	}
	return reopen, prev, nil
}

// unpostAttempts - qulf kutilganda nişon qatorlari yana özgarib, ularning kaliti band bölsa yoki ketma-ketlik belgisi özgarsa
// (storage.LockSettings), amal boşidan boşlanadi.
const unpostAttempts = 5

func unpostOnce(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string, cur storage.Record, extra map[string]any, exclusive *bool) error {
	docTable := postgres.DocumentTable(doc.Name)
	version, _ := cur.Fields["version"].(int64)

	// 0-qadam: davr yopuvçi hujjat (B57) - öz davrini qayta oçadimi. Oçsa umumiy sana tekşirilmaydi va şu tranzaksiyada avvalgi
	// taqiqlaş sanasi qaytariladi. Taqiq hujjatning özi böyiça ham (2026-12-20, tekşiruv №8): harakat yozmaydigan ötkazilgan
	// hujjat ham yopilgan davrda ötkazişdan çiqarilmaydi. Bu yerda - erta rad etiş uçun; qaror 6-qadamda, qulf ostida.
	reopen, reopenPrev, err := unpostLock(ctx, store, doc, id, cur)
	if err != nil {
		return err
	}

	// 1-qadam: ushbu hujjat HAR BIR post_register'ga yozgan harakatlarini
	// topish, (registr, kalit) bo'yicha deduplikatsiya qilib — har bir kalit
	// uchun ENG KECHKI period'ni saqlab (odatda barchasi bir xil — bitta
	// PostDocument chaqiruvi BIR XIL Input.Period ishlatadi, lekin bir nechta
	// Post chaqiruvi bir xil kalitga qayta yozgan nazariy holat uchun ham
	// to'g'ri ishlaydi).
	type touchedKey struct {
		register string
		key      storage.BalanceKey
		period   time.Time
		lastID   string // shu period'dagi eng keyingi harakat id'si (UUIDv7 - o'tkazish tartibi)
		// soft - bekor qilish shu kalitda qoldiqni faqat OSHIRADI (sotuvni, chiqimni bekor qilish; faqat balance
		// registr): keyingi hujjat bekor qilishni to'smaydi (2026-12-19).
		soft bool
	}
	byHash := make(map[string]touchedKey)
	form := storage.KeysOf(store) // ötkaziş bilan bir xil kalit
	// O'tkazishdan chiqarish izi (B60): o'chiriladigan qatorlar nusxasi (jadval -> qatorlar).
	logRows := map[string][]map[string]any{}
	seq := "" // birinçi harakat raqami: bir xil sanada hujjatning örni (internal/sequence)
	regByName := make(map[string]*metadata.RegisterDef, len(doc.PostRegisterDefs()))
	for _, r := range doc.PostRegisterDefs() {
		regByName[r.Name] = r
		movRecs, err := store.Find(ctx, storage.Query{
			Table: postgres.RegisterTable(r.Name),
			Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}},
		})
		if err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): registr %q harakatlarini o'qishda xato: %w", doc.Name, id, r.Name, err)
		}
		for _, mr := range movRecs {
			logRows[postgres.RegisterTable(r.Name)] = append(logRows[postgres.RegisterTable(r.Name)], mr.Fields)
			key := form.Key(r, mr.Fields)
			period, _ := mr.Fields["period"].(time.Time)
			hash := r.Name + "|" + key.Hash()
			mid := sequence.MovementID(mr)
			seq = sequence.FirstID(seq, mid)
			existing, ok := byHash[hash]
			switch {
			case !ok || period.After(existing.period):
				byHash[hash] = touchedKey{register: r.Name, key: key, period: period, lastID: mid}
			case period.Equal(existing.period) && mid > existing.lastID:
				existing.lastID = mid
				byHash[hash] = existing
			}
		}
		if r.Kind == metadata.KindBalance && len(movRecs) > 0 {
			res := make([]string, len(r.Resources))
			for i, f := range r.Resources {
				res[i] = f.Name
			}
			dec, err := storage.DecreasingKeys(form, r, movRecs, res, -1)
			if err != nil {
				return fmt.Errorf("document: Unpost: %s (%s): registr %q: %w", doc.Name, id, r.Name, err)
			}
			for h, tk := range byHash {
				if tk.register == r.Name && !dec[tk.key.Hash()] {
					tk.soft = true
					byHash[h] = tk
				}
			}
		}
	}

	// 1.1-qadam: taqiqlash sanasi (2026-12-01, B2) — yopilgan davrdagi harakatlarni o'chirib
	// bo'lmaydi (bekor qilish va o'chirishga belgilash shu yerdan o'tadi).
	for _, tk := range byHash {
		if reopen {
			break
		}
		if err := storage.CheckPeriodLock(ctx, store, tk.period); err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
		}
	}

	// 1.5-qadam: xuddi shu narsa — ledger (AccountingRegister) tomonida.
	// Ledger jadvali ASIMMETRIK: bitta qator IKKITA hisobga (debit va
	// credit) tegishli, har birining O'Z subconto to'plami bilan — shuning
	// uchun har bir qator IKKI alohida "tegilgan tomon" beradi (touchedSide).
	// Qulflash kaliti (lockKeys) FAQAT hisob nomi bo'yicha (subconto'siz —
	// posting/post.go, lockKeysForLedgers bilan BIR XIL granulyarlik,
	// aks holda Post() va Unpost() bir xil hisob uchun turli advisory-lock
	// raqamiga tushib, bir-birini haqiqatan bloklamay qo'yardi), lekin
	// xavfsizlik tekshiruvi (HasLaterLedgerEntry) subconto DARAJASIDA
	// (storage.LaterLedgerEntryCheck.Subconto) — bu ikkisi ATAYLAB turli
	// granulyarlikda.
	type touchedSide struct {
		ledger   string
		account  string // storage darajasidagi AccountID (UUID matni)
		subconto map[string]string
		period   time.Time
		lastID   string
	}
	ledgerChecksByHash := make(map[string]touchedSide)
	ledgerLockByHash := make(map[string]storage.LockKey)
	for _, ar := range doc.PostLedgerDefs() {
		ledgerRecs, err := store.Find(ctx, storage.Query{
			Table: postgres.LedgerTable(ar.Name),
			Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}},
		})
		if err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): ledger %q harakatlarini o'qishda xato: %w", doc.Name, id, ar.Name, err)
		}

		// Qulf kaliti — hisob ID'si (2026-09-18, hisoblar rejasi 1C modeli:
		// dasturda qo'shilgan hisobning nomi yo'q). posting.lockKeysForLedgers
		// ham AYNAN shu kalitni ishlatadi — ikkalasi bir xil bo'lishi SHART.
		addSide := func(accountID string, subconto map[string]string, period time.Time, mid string) error {
			if accountID == "" {
				return nil // balansdan taşqari provodkaning böş tomoni
			}
			accountID = strings.ToLower(accountID)
			lockHash := ar.Name + "|" + accountID
			if _, ok := ledgerLockByHash[lockHash]; !ok {
				ledgerLockByHash[lockHash] = storage.LockKey{
					Register: ledgerLockPrefix + ar.Name,
					Key:      storage.BalanceKey{Dims: map[string]any{"account": accountID}},
				}
			}
			subJSON, err := json.Marshal(subconto)
			if err != nil {
				return fmt.Errorf("subconto kanonikallashtirish xatosi: %w", err)
			}
			checkHash := ar.Name + "|" + accountID + "|" + string(subJSON)
			existing, ok := ledgerChecksByHash[checkHash]
			switch {
			case !ok || period.After(existing.period):
				ledgerChecksByHash[checkHash] = touchedSide{ledger: ar.Name, account: accountID, subconto: subconto, period: period, lastID: mid}
			case period.Equal(existing.period) && mid > existing.lastID:
				existing.lastID = mid
				ledgerChecksByHash[checkHash] = existing
			}
			return nil
		}

		for _, lr := range ledgerRecs {
			logRows[postgres.LedgerTable(ar.Name)] = append(logRows[postgres.LedgerTable(ar.Name)], lr.Fields)
			period, _ := lr.Fields["period"].(time.Time)
			debitID, _ := lr.Fields["debit_account"].(string)
			creditID, _ := lr.Fields["credit_account"].(string)
			subDt, err := unmarshalSubconto(lr.Fields["subconto_dt"])
			if err != nil {
				return fmt.Errorf("document: Unpost: %s (%s): ledger %q: subconto_dt dekod xatosi: %w", doc.Name, id, ar.Name, err)
			}
			subCt, err := unmarshalSubconto(lr.Fields["subconto_ct"])
			if err != nil {
				return fmt.Errorf("document: Unpost: %s (%s): ledger %q: subconto_ct dekod xatosi: %w", doc.Name, id, ar.Name, err)
			}
			mid := sequence.MovementID(lr)
			seq = sequence.FirstID(seq, mid)
			if err := addSide(debitID, subDt, period, mid); err != nil {
				return fmt.Errorf("document: Unpost: %s (%s): ledger %q: %w", doc.Name, id, ar.Name, err)
			}
			if err := addSide(creditID, subCt, period, mid); err != nil {
				return fmt.Errorf("document: Unpost: %s (%s): ledger %q: %w", doc.Name, id, ar.Name, err)
			}
		}
	}

	// Taqiqlash sanasi provodkalar uchun ham (B57: faqat provodka yozgan hujjat avval bu tekshiruvdan o'tib ketardi).
	if !reopen {
		for _, sd := range ledgerChecksByHash {
			if err := storage.CheckPeriodLock(ctx, store, sd.period); err != nil {
				return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
			}
		}
	}

	// Ma'lumot va hisob-kitob registrlari yozuvlari ham izga (B60); ular shu hujjatnikidir, boshqa hujjat ularga
	// tegmaydi (hujjat versiyasi 2.5-qadamda tekshiriladi), shuning uchun tranzaksiyadan oldin o'qish xavfsiz.
	sideIDs := map[string][]string{} // jadval -> shu hujjat yozuvlari id'lari (qayta hisoblaş tuzatişlarini topiş uçun)
	calcTables := map[string]bool{}
	for _, cr := range doc.PostCalcRegisterDefs() {
		calcTables[postgres.CalcRegisterTable(cr.Name)] = true
	}
	var registered []time.Time // hisob-kitob yozuvlarining registration_period kunlari: hujjat sanasidan boşqa bölişi mumkin
	for _, tbl := range unpostSideTables(doc) {
		recs, err := store.Find(ctx, storage.Query{Table: tbl, Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}})
		if err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): %s o'qishda xato: %w", doc.Name, id, tbl, err)
		}
		for _, r := range recs {
			logRows[tbl] = append(logRows[tbl], r.Fields)
			if p, ok := r.Fields["registration_period"].(time.Time); ok && calcTables[tbl] {
				registered = append(registered, p)
			}
			if mid := sequence.MovementID(r); mid != "" {
				sideIDs[tbl] = append(sideIDs[tbl], mid)
				seq = sequence.FirstID(seq, mid)
			}
		}
	}

	if !reopen {
		if err := storage.CheckRegistrationLock(ctx, store, registered...); err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
		}
	}

	// 1.7-qadam: hujjatdan hosil bölgan qatorlar (2026-12-20, tekşiruv №12) - şu bekor qiliş bilan birga öçiriladi,
	// aks holda ular keyingi qayta yozişgaça (yoki hamişa) yig'indilarni buzib turardi.
	// Bu öqiş faqat kalit va sanalar uçun: qatorlar qulf ostida qayta öqiladi (2.6-qadam).
	known, err := derivedRows(ctx, store, doc, id, sideIDs)
	if err != nil {
		return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
	}
	for _, d := range known {
		for _, lk := range d.locks {
			hash := lk.Register + "|" + lk.Key.Hash()
			if _, ok := ledgerLockByHash[hash]; !ok {
				ledgerLockByHash[hash] = lk
			}
		}
		if reopen {
			continue
		}
		if err := d.checkLock(ctx, store); err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
		}
	}

	for _, cr := range doc.PostCalcRegisterDefs() { // qayta hisoblaş şu yozuvlarga tuzatiş yozib ulgurmasin
		if cr.Chart().Prorates() && len(sideIDs[postgres.CalcRegisterTable(cr.Name)]) > 0 {
			lk := RecalcLock(cr.Name)
			ledgerLockByHash[lk.Register+"|"+lk.Key.Hash()] = lk
		}
	}

	// Amaldagi `non_negative` qoidalari tranzaksiyadan OLDIN öqiladi: `unless` konstantasi `store` orqali, yaʼni
	// puldagi boşqa ulaniş bilan öqiladi - tranzaksiya içida u ikkinçi ulanişni kutib, köp parallel amalda hammasi
	// osilib qolardi (2026-12-27 sinovi, posting/post.go bilan bir xil).
	nnActive := make(map[string][]string)
	for _, r := range doc.PostRegisterDefs() {
		nn, err := storage.ActiveNonNegative(ctx, store, r.NonNegativeRules())
		if err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
		}
		nnActive[r.Name] = nn
	}

	if ls, ok := store.(storage.UnpostLogStore); ok { // jurnal jadvali tranzaksiyadan oldin (storage.UnpostLogStore)
		if err := ls.EnsureUnpostLog(ctx); err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
		}
	}
	tx, err := store.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("document: Unpost: %s (%s): tranzaksiya ochilmadi: %w", doc.Name, id, err)
	}
	finished := false
	defer func() {
		if !finished {
			_ = tx.Rollback(ctx)
		}
	}()

	// 2-qadam: Lock (Deterministic Lock Ordering) — boshqa parallel
	// Post/Unpost bilan poyga holatining oldini olish uchun, xuddi
	// posting.Post()dagi kabi. Registr VA ledger kalitlari BITTA
	// chaqiruvda (Tx.Lock doc-izohi: "barcha kerakli kalitlar bitta
	// chaqiruvda berilishi SHART" — aks holda teskari tartibda mos kelib
	// deadlock xavfi bor).
	if len(byHash) > 0 || len(ledgerLockByHash) > 0 {
		lockKeys := make([]storage.LockKey, 0, len(byHash)+len(ledgerLockByHash))
		for _, t := range byHash {
			// lock_by — Post bilan BIR XIL granulyarlik (aks holda qulflar to'qnashmaydi).
			lockKeys = append(lockKeys, form.Lock(regByName[t.register], t.key.Dims))
		}
		for _, lk := range ledgerLockByHash {
			lockKeys = append(lockKeys, lk)
		}
		if err := tx.Lock(ctx, lockKeys); err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): qulflashda xato: %w", doc.Name, id, err)
		}
	}

	// 2.5-qadam: hujjatning o'zini "posted=false" deb belgilash (va, agar berilgan bo'lsa, extra maydonlar - masalan o'chirish
	// belgisi). Harakatlarni öçirişdan OLDIN (2026-12-28, AGENTS 86): ular va kalitlari qulfdan oldin öqilgan, qulf kutilganda
	// hujjat boşqa mazmun bilan qayta ötkazilgan bölişi mumkin. Şunda versiya şu yerda rad etadi; aks holda quyida yangi
	// harakatlar ularning kaliti olinmasdan öçirilib, ikki amal bir-birini kutib qolardi. Qator qulfi mazmunni oxirigaça uşlaydi.
	final := map[string]any{"posted": false}
	for k, v := range extra {
		final[k] = v
	}
	if err := tx.Update(ctx, docTable, id, final, version); err != nil {
		return fmt.Errorf("document: Unpost: %s (%s): hujjatni belgilashda xato: %w", doc.Name, id, err)
	}

	// 2.6-qadam: hosil bölgan qatorlar qulf ostida (O33). Mapping manba hisoblarini uşlab yozadi, biz ularni kutgan bölsak,
	// uning qatorlari yuqoridagi öqişda hali yöq edi - egasiz qolardi. Yangi nişon hisoblari kutmasdan olinadi.
	rd, err := storage.ReaderOf(tx)
	if err != nil {
		return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
	}
	derived, err := derivedRows(ctx, rd, doc, id, sideIDs)
	if err != nil {
		return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
	}
	var more []storage.LockKey
	for _, d := range derived {
		logRows[d.table] = append(logRows[d.table], d.rows...)
		for _, lk := range d.locks {
			if _, ok := ledgerLockByHash[lk.Register+"|"+lk.Key.Hash()]; !ok {
				more = append(more, lk)
			}
		}
	}
	if len(more) > 0 {
		if err := storage.LockMore(ctx, tx, more); err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): qulflashda xato: %w", doc.Name, id, err)
		}
	}

	// 3-qadam: xavfsizlik sharti — HAR BIR kalit bo'yicha, Lock()dan KEYIN (boshqa tranzaksiya bilan poyga holati bo'lmasligi
	// uchun). Provodka (ledger) tösiq emas (0.59): hisob qoldig'i yig'indi, eski yozuv olinsa keyingilarining natijasi
	// özgarmaydi. Avval bitta keyingi provodka eski hujjatni bekor qilişni taqiqlardi.
	if len(byHash) > 0 {
		checks := make([]storage.LaterMovementCheck, 0, len(byHash))
		order := make([]touchedKey, 0, len(byHash))
		for _, t := range byHash {
			if t.soft || laterAsSequence(ctx) || !laterBlocks(regByName[t.register]) {
				// Qoldiqni faqat oshiradi yoki tartibga bog'liq emas - keyingi hujjatga taʼsir qilmaydi. Keyingi
				// hujjatlarning FIFO tannarxi eskirgan bo'lsa ketma-ketlik belgilanadi (6-qadam).
				continue
			}
			checks = append(checks, storage.LaterMovementCheck{
				Register: t.register, Key: t.key, AfterPeriod: t.period, ExcludeRecorderID: id, AfterID: t.lastID,
				ExpenseOnly: laterExpenseOnly(regByName[t.register]),
			})
			order = append(order, t)
		}
		results, err := tx.HasLaterMovement(ctx, checks)
		if err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): xavfsizlik tekshiruvida xato: %w", doc.Name, id, err)
		}
		for i, res := range results {
			if !res.Found {
				continue
			}
			return &LaterDocumentError{Register: order[i].register, RecorderID: res.BlockingRecorderID, Err: fmt.Errorf(
				"document: Unpost: %s (%s): registr %q bo'yicha %w (recorder_id=%s) — avval o'shani (va undan keyingilarini, tartib bilan) Unpost qiling",
				doc.Name, id, order[i].register, ErrLaterDocumentExists, res.BlockingRecorderID,
			)}
		}
	}

	// 4-qadam: DELETE — har bir post_register bo'yicha, FAQAT shu
	// recorder_id'ga tegishli qatorlar (AGENTS.md rule 8'ning tor istisnosi). Tartib (bu yerda va quyida) - ötkazişdagidek, nom
	// böyiça: sxema yangilaniş ham jadvallarni şunday qulflaydi (storage/postgres, lockMoves).
	var short, past []*storage.ShortageError
	warn, _ := ctx.Value(pastCheckKey{}).(func([]*storage.ShortageError))
	for _, r := range slices.SortedFunc(slices.Values(doc.PostRegisterDefs()), func(a, b *metadata.RegisterDef) int { return strings.Compare(a.Name, b.Name) }) {
		if _, err := tx.DeleteWhere(ctx, postgres.RegisterTable(r.Name), []storage.Condition{
			{Column: "recorder_id", Op: storage.OpEq, Value: id},
		}); err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): registr %q harakatlarini o'chirishda xato: %w", doc.Name, id, r.Name, err)
		}
		// 4.1-qadam: `non_negative` (2026-12-19) - kirimni bekor qilish qoldiqni manfiyga tushirmasin (1C UT "Контроль
		// остатков"). Sanadan mustaqil - orqa sanali sotuv ham ushlanadi.
		nn := nnActive[r.Name]
		if len(nn) > 0 && !skipBalanceCheck(ctx) {
			rows := logRows[postgres.RegisterTable(r.Name)]
			recs := make([]storage.Record, len(rows))
			for i, f := range rows {
				recs[i] = storage.Record{Fields: f}
			}
			found, err := storage.CheckNonNegative(ctx, tx, form, r, nn, recs, -1, nil)
			if err != nil {
				return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
			}
			short = append(short, found...)
			if warn != nil && len(short) == 0 {
				late, err := storage.PastShortages(ctx, tx, form, r, nn, storage.PastChange{Removed: recs})
				if err != nil {
					return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
				}
				past = append(past, late...)
			}
		}
	}
	if err := storage.Shortages(short); err != nil {
		return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
	}

	// 4.5-qadam: xuddi shu narsa — har bir post_ledger bo'yicha. Tartib - ötkazişdagidek, jadval nomi böyiça (posting/post.go).
	ledgers := slices.Clone(doc.PostLedgerDefs())
	slices.SortFunc(ledgers, func(a, b *metadata.AccountingRegisterDef) int {
		return strings.Compare(postgres.LedgerTable(a.Name), postgres.LedgerTable(b.Name))
	})
	for _, ar := range ledgers {
		if _, err := tx.DeleteWhere(ctx, postgres.LedgerTable(ar.Name), []storage.Condition{
			{Column: "recorder_id", Op: storage.OpEq, Value: id},
		}); err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): ledger %q harakatlarini o'chirishda xato: %w", doc.Name, id, ar.Name, err)
		}
	}

	// 4.6-qadam (2026-09-14): hujjatga bo'ysunuvchi ma'lumot registrlari —
	// shu hujjat yozgan qatorlar o'chiriladi. HasLaterMovement tengdoshi
	// ATAYLAB yo'q: ma'lumot registrida qoldiq tushunchasi yo'q, keyingi
	// hujjatlar bu qatorga tayanmaydi (slice-last shunchaki oldingi qiymatga
	// qaytadi).
	for _, ir := range slices.SortedFunc(slices.Values(doc.PostInfoRegisterDefs()), func(a, b *metadata.InformationRegisterDef) int { return strings.Compare(a.Name, b.Name) }) {
		if _, err := tx.DeleteWhere(ctx, postgres.InfoRegisterTable(ir.Name), []storage.Condition{
			{Column: "recorder_id", Op: storage.OpEq, Value: id},
		}); err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): ma'lumot registri %q qatorlarini o'chirishda xato: %w", doc.Name, id, ir.Name, err)
		}
	}

	// 4.7-qadam (2026-10-02): hisob-kitob registri yozuvlari — shu hujjat yozganlari o'chiriladi.
	for _, cr := range slices.SortedFunc(slices.Values(doc.PostCalcRegisterDefs()), func(a, b *metadata.CalculationRegisterDef) int { return strings.Compare(a.Name, b.Name) }) {
		if _, err := tx.DeleteWhere(ctx, postgres.CalcRegisterTable(cr.Name), []storage.Condition{
			{Column: "recorder_id", Op: storage.OpEq, Value: id},
		}); err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): hisob-kitob registri %q yozuvlarini o'chirishda xato: %w", doc.Name, id, cr.Name, err)
		}
	}

	// 4.8-qadam (tekşiruv №12): hosil bölgan qatorlar - recorder böyiça (Append-Only istisnosi, jamlanma ham yuritiladi).
	for _, d := range derived {
		for _, rid := range d.recorders {
			if _, err := tx.DeleteWhere(ctx, d.table, []storage.Condition{
				{Column: "recorder_id", Op: storage.OpEq, Value: rid}, {Column: "recorder_type", Op: storage.OpEq, Value: d.recorderType},
			}); err != nil {
				return fmt.Errorf("document: Unpost: %s (%s): %s hosil qatorlarini öçirişda xato: %w", doc.Name, id, d.table, err)
			}
		}
	}

	// 4.9-qadam (B60): o'chirilgan qatorlar izi - shu tranzaksiyada (commit bo'lmasa iz ham yo'q).
	if lt, ok := tx.(storage.UnpostLogTx); ok && len(logRows) > 0 {
		reason := "unpost"
		if del, _ := extra["deleted"].(bool); del {
			reason = "deletion_mark"
		}
		number, _ := cur.Fields[colNumber].(string)
		if err := lt.LogUnpost(ctx, storage.UnpostEntry{Document: doc.Name, DocID: id, Number: number, Reason: reason,
			User: storage.AuditUser(ctx), Rows: logRows}); err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): o'tkazishdan chiqarish izini yozishda xato: %w", doc.Name, id, err)
		}
	}

	// 4.10-qadam (outbox, 2026-12-07): hali yuborilmagan xabarlar bekor qilinadi - shu tranzaksiyada. Yuborilganlari
	// o'zgarmaydi (tashqi tizimdagi hujjatni bekor qilish - sxema muallifining alohida xabari).
	if ot, ok := tx.(storage.OutboxTx); ok {
		if _, err := ot.CancelOutboxFor(ctx, doc.Name, id); err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): navbatdagi xabarlarni bekor qilishda xato: %w", doc.Name, id, err)
		}
	}

	if fn, ok := ctx.Value(unpostTxKey{}).(func(context.Context, storage.Tx) error); ok {
		if err := fn(ctx, tx); err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
		}
	}

	action := "unpost"
	if del, _ := extra["deleted"].(bool); del {
		action = "mark"
	}
	if err := storage.LogAction(ctx, tx, storage.ObjectAction{Kind: "document", Object: doc.Name, ID: id, Action: action, Row: cur.Fields}); err != nil {
		return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
	}
	// Keyingi hujjatlarning eskirgan guruhlari: kalitlar qulfi bizda, sozlamalar qulfi esa hali olinmagan (AGENTS 86).
	outdated, err := sequence.Unposted(ctx, rd, doc, id, logRows, seq)
	if err != nil {
		return fmt.Errorf("document: Unpost: %s (%s): ketma-ketlik: %w", doc.Name, id, err)
	}

	// 6-qadam: taqiqlaş sanasi tranzaksiya içida qayta (2026-12-20, tekşiruv №9): tranzaksiyadan oldingi
	// tekşiruv bilan Commit orasida sana özgarsa, yopilgan davrdagi harakatlar öçib ketardi. Umumiy qulf bilan
	// qayta öqiladi (yozuvçi kutadi); davr qayta oçilişi (reopen) ham şu tranzaksiyada yoziladi. Hujjat qatoridan KEYIN
	// (AGENTS 86): qulfni oldin olib qatorni kutgan bekor qiliş şu qatorni uşlagan tahrir bilan bir-birini kutardi.
	reopenedInTx := false
	if _, ok := tx.(storage.SettingsStore); ok {
		// Davr yopuvçi hujjat va belgi qöyadigan amal qulfni darhol yolg'iz oladi: umumiysini keyin kötarib bölmaydi.
		mark, err := storage.LockSettings(ctx, tx, outdated, exclusive)
		if err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
		}
		// Sana şu paytgaça özgargan bölişi mumkin (O46): eski qaror bilan administrator yopgan davr oçilib ketardi.
		if reopen, reopenPrev, err = unpostLock(ctx, tx, doc, id, cur); err != nil {
			return err
		}
		if !reopen {
			var periods []time.Time
			for _, tk := range byHash {
				periods = append(periods, tk.period)
			}
			for _, sd := range ledgerChecksByHash {
				periods = append(periods, sd.period)
			}
			for _, p := range periods {
				if err := storage.CheckPeriodLock(ctx, tx, p); err != nil {
					return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
				}
			}
			if doc.ClosesPeriod { // sana boşqaniki, lekin hujjat kunni endi yopmaydi
				if err := storage.ForgetClosing(ctx, tx, id); err != nil {
					return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
				}
			}
		} else {
			if err := storage.ReopenPeriod(ctx, tx, id, reopenPrev); err != nil {
				return fmt.Errorf("document: Unpost: %s (%s): taqiqlaş sanasi qaytarilmadi: %w", doc.Name, id, err)
			}
			reopenedInTx = true
		}
		// Hujjat sanasidan boşqa kunga yozilgan qatorlar. Davr qayta oçilgan bölsa sana endi avvalgisi: undan oldin yopilgan
		// davrdagi yozuv öçirilmaydi (O43).
		if err := storage.CheckRegistrationLock(ctx, tx, registered...); err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
		}
		for _, d := range derived {
			if err := d.checkLock(ctx, tx); err != nil {
				return fmt.Errorf("document: Unpost: %s (%s): %w", doc.Name, id, err)
			}
		}
		if err := mark(); err != nil {
			return fmt.Errorf("document: Unpost: %s (%s): ketma-ketlik belgisi: %w", doc.Name, id, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("document: Unpost: %s (%s): commit xatosi: %w", doc.Name, id, err)
	}
	finished = true
	if warn != nil {
		warn(past)
	}
	if reopen && !reopenedInTx {
		if err := storage.ReopenPeriod(ctx, store, id, reopenPrev); err != nil {
			return fmt.Errorf("document: Unpost: %s (%s) bekor qilindi, lekin taqiqlash sanasi qaytarilmadi (qo'lda qo'ying): %w", doc.Name, id, err)
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// O'chirish belgisi (1C: "пометка удаления", 2026-09-18)
// ---------------------------------------------------------------------------

// SetDeletionMark — hujjatni o'chirishga belgilaydi (mark=true) yoki belgini
// olib tashlaydi (mark=false). Bu JISMONIY o'chirish EMAS: qator `deleted=true`
// bilan qoladi, unga havola qilgan boshqa yozuvlar buzilmaydi, belgi istalgan
// vaqt olib tashlanadi (1C bilan bir xil).
//
// 1C xulqi: o'tkazilgan hujjatni belgilash uni AVVAL o'tkazishdan chiqaradi —
// bu yerda BITTA tranzaksiyada (unpostDocument + "deleted": true), ya'ni
// Unpost'ning barcha xavfsizlik shartlari amal qiladi: keyingi hujjat
// bloklasa, belgilash ham ErrLaterDocumentExists bilan rad etiladi va hech
// narsa o'zgarmaydi.
//
// Belgi allaqachon kerakli holatda bo'lsa — hech narsa qilinmaydi (xato emas:
// ikki marta bosilgan tugma ma'lumotni buzmaydi). Belgilangan hujjatni
// o'tkazib bo'lmaydi — buni posting paketi tekshiradi
// (posting.ErrMarkedForDeletion).
func SetDeletionMark(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string, mark bool) error {
	if doc == nil {
		return fmt.Errorf("document: SetDeletionMark: doc (metadata.DocumentDef) nil bo'lishi mumkin emas")
	}
	if id == "" {
		return fmt.Errorf("document: SetDeletionMark: %s: id bo'sh bo'lishi mumkin emas", doc.Name)
	}
	docTable := postgres.DocumentTable(doc.Name)
	cur, err := findByID(ctx, store, docTable, id)
	if err != nil {
		return fmt.Errorf("document: SetDeletionMark: %s (%s): %w", doc.Name, id, err)
	}
	if err := checkRow(ctx, cur.Fields); err != nil {
		return fmt.Errorf("document: SetDeletionMark: %s (%s): %w", doc.Name, id, err)
	}
	if deleted, _ := cur.Fields["deleted"].(bool); deleted == mark {
		return nil
	}
	posted, _ := cur.Fields["posted"].(bool)
	if mark {
		if posted {
			if check, ok := ctx.Value(unpostCheckKey{}).(func(map[string]any) error); ok {
				if err := check(cur.Fields); err != nil {
					return fmt.Errorf("document: SetDeletionMark: %s (%s): %w", doc.Name, id, err)
				}
			}
			if err := beforeOf(ctx).unpost(cur.Fields); err != nil {
				return fmt.Errorf("document: SetDeletionMark: %s (%s): %w", doc.Name, id, err)
			}
		}
		if err := beforeOf(ctx).delete(cur.Fields); err != nil {
			return fmt.Errorf("document: SetDeletionMark: %s (%s): %w", doc.Name, id, err)
		}
	}
	if mark && posted {
		if err := unpostDocument(ctx, store, doc, id, cur, map[string]any{"deleted": true}); err != nil {
			return fmt.Errorf("document: SetDeletionMark: %w", err)
		}
		return nil
	}
	version, _ := cur.Fields["version"].(int64)
	tx, err := store.BeginTx(ctx)
	if err != nil {
		return err
	}
	err = tx.Update(ctx, docTable, id, map[string]any{"deleted": mark}, version)
	if fn, ok := ctx.Value(unpostTxKey{}).(func(context.Context, storage.Tx) error); err == nil && ok && mark {
		err = fn(ctx, tx)
	}
	if err == nil {
		action := map[bool]string{true: "mark", false: "unmark"}[mark]
		err = storage.LogAction(ctx, tx, storage.ObjectAction{Kind: "document", Object: doc.Name, ID: id, Action: action, Row: cur.Fields})
	}
	if err != nil {
		_ = tx.Rollback(ctx)
		return fmt.Errorf("document: SetDeletionMark: %s (%s): %w", doc.Name, id, err)
	}
	return tx.Commit(ctx)
}

// ErrStateTransition — o'tish bosqichlar marshrutida yo'q (strict rejim, B71). ErrStateRole — o'tish foydalanuvchi
// rollariga ruxsat etilmagan.
var (
	ErrStateTransition = errors.New("bosqich o'tishi marshrutda yo'q")
	ErrStateRole       = errors.New("bu bosqich o'tishiga rolingiz ruxsat bermaydi")
)

// StateOpts — SetStateWith parametrlari. CanRoles nil bo'lsa rol tekshirilmaydi (ishonchli chaqiruvchi: skript,
// test); aks holda o'tishda rollar ko'rsatilgan bo'lsa, CanRoles(rollar) true qaytarishi shart.
type StateOpts struct {
	CanRoles func(roles []string) bool
}

// StateChange — SetStateWith natijasi: qaysi bosqichdan qaysiga va marshrutdan tashqarimi (warn rejimida yozildi).
type StateChange struct {
	From, To string
	Changed  bool
	OffRoute bool
	Version  int64 // hujjatning joriy versiyasi: oçiq forma keyingi saqlaşda şuni yuboradi
}

// SetState — hujjat holatini (Document.States, §10.1) o'zgartiradi (2026-09-19); rol tekshiruvisiz SetStateWith.
func SetState(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id, state string) error {
	_, err := SetStateWith(ctx, store, doc, id, state, StateOpts{})
	return err
}

// SetStateWith — hujjat bosqichini o'zgartiradi. Marshrut (state_route, B71) bo'lsa: joriy bosqichdan yangisiga o'tish
// marshrutda bo'lishi kerak (strict - aks holda ErrStateTransition, warn - yoziladi va OffRoute=true), o'tishda rollar
// ko'rsatilgan bo'lsa - ErrStateRole. Marshrutsiz hujjatda har qanday e'lon qilingan bosqich mumkin (2026-08-21).
// O'tkazilgan hujjatda ham ruxsat; o'chirishga belgilangan hujjatda - ErrMarkedForDeletion. Bosqich allaqachon
// shunday bo'lsa - xato emas, hech narsa yozilmaydi (Changed=false). Joriy bosqich bo'sh bo'lsa - boshlang'ich
// (states[0]) hisoblanadi.
func SetStateWith(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id, state string, opts StateOpts) (StateChange, error) {
	var ch StateChange
	if doc == nil {
		return ch, fmt.Errorf("document: SetState: doc (metadata.DocumentDef) nil bo'lishi mumkin emas")
	}
	if id == "" {
		return ch, fmt.Errorf("document: SetState: %s: id bo'sh bo'lishi mumkin emas", doc.Name)
	}
	if len(doc.States) == 0 {
		return ch, fmt.Errorf("document: SetState: %s hujjatida holatlar (states) e'lon qilinmagan", doc.Name)
	}
	if !slices.Contains(doc.States, state) {
		return ch, fmt.Errorf("document: SetState: %s: %q holati yo'q (mumkin: %s)", doc.Name, state, strings.Join(doc.States, ", "))
	}
	docTable := postgres.DocumentTable(doc.Name)
	cur, err := findByID(ctx, store, docTable, id)
	if err != nil {
		return ch, fmt.Errorf("document: SetState: %s (%s): %w", doc.Name, id, err)
	}
	if err := checkRow(ctx, cur.Fields); err != nil {
		return ch, fmt.Errorf("document: SetState: %s (%s): %w", doc.Name, id, err)
	}
	if deleted, _ := cur.Fields["deleted"].(bool); deleted {
		return ch, fmt.Errorf("document: SetState: %s (%s): %w", doc.Name, id, ErrMarkedForDeletion)
	}
	from, _ := cur.Fields["state"].(string)
	if from == "" {
		from = doc.States[0]
	}
	ch.From, ch.To = from, state
	version, _ := cur.Fields["version"].(int64)
	ch.Version = version
	if from == state {
		return ch, nil
	}
	if r := doc.StateRoute; r != nil {
		if !r.Allowed(from, state) {
			if r.Strict() {
				next := r.Next(from)
				hint := "hech qaysi"
				if len(next) > 0 {
					hint = strings.Join(next, ", ")
				}
				return ch, fmt.Errorf("document: SetState: %s: %s -> %s (mumkin: %s): %w", doc.Name, from, state, hint, ErrStateTransition)
			}
			ch.OffRoute = true
		} else if roles := r.RolesFor(from, state); len(roles) > 0 && opts.CanRoles != nil && !opts.CanRoles(roles) {
			return ch, fmt.Errorf("document: SetState: %s: %s -> %s (rollar: %s): %w", doc.Name, from, state, strings.Join(roles, ", "), ErrStateRole)
		}
	}
	change := map[string]any{"state": state}
	err = func() error { // bosqiç va uning hodisasi birga: "qayerda qotib qoldi" hisoboti hodisaga qaraydi
		tx, err := store.BeginTx(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if err := tx.Update(ctx, docTable, id, change, version); err != nil {
			return err
		}
		action := "state"
		if ch.OffRoute {
			action = "state_off"
		}
		if err := storage.LogAction(ctx, tx, storage.ObjectAction{Kind: "document", Object: doc.Name, ID: id, Action: action, Detail: from + " → " + state, Row: rowAfter(cur.Fields, change)}); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}()
	if err != nil {
		return ch, fmt.Errorf("document: SetState: %s (%s): %w", doc.Name, id, err)
	}
	ch.Changed = true
	ch.Version++
	return ch, nil
}

// ledgerLockPrefix — posting/post.go'dagi bir xil nomli konstantaning
// TENGDOSHI (paketlar orasida umumiy const yo'q, ataylab: `document` na
// `businesslogic`ni, na `posting`ni import qilmaydi — import sikli xavfini
// yo'q qilish uchun, qarang: CLAUDE.md, "Bosqich A" bo'limi). Ikkalasi ham
// bir xil qiymatga ega bo'lishi SHART — aks holda Post() va Unpost() bir
// xil hisob uchun turli advisory-lock raqamiga tushib, bir-birini haqiqatan
// bloklamay qo'yardi.
const ledgerLockPrefix = "ledger:"

// colNumber — hujjat raqami ustuni (2026-09-17). Qiymat storage/postgres va
// storage/sqlite paketlaridagi bir xil nomli (unexported) konstanta bilan
// AYNAN bir xil bo'lishi SHART — ular export qilinmagani uchun bu yerda
// alohida e'lon qilinadi (ledgerLockPrefix bilan bir xil sabab).
const colNumber = "number"

// unmarshalSubconto — ledger_<Nom> jadvalidan o'qilgan subconto_dt/
// subconto_ct ustunini (storage.Record.Fields'da JSONB matn — qarang:
// storage/postgres/postgres.go, normalizeScanned) map[string]string'ga
// dekod qiladi. nil/bo'sh qiymat — bo'sh xarita (xato emas), chunki ustun
// NOT NULL DEFAULT '{}'::jsonb (hisob subconto talab qilmasa ham qator bor).
func unmarshalSubconto(v any) (map[string]string, error) {
	s, _ := v.(string)
	if s == "" {
		return map[string]string{}, nil
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]string{}
	}
	return m, nil
}

// findByID — bitta jadvaldan id bo'yicha BITTA yozuvni topadi.
// storage.ErrNotFound — topilmasa.
func findByID(ctx context.Context, store storage.Engine, table, id string) (storage.Record, error) {
	recs, err := store.Find(ctx, storage.Query{
		Table: table,
		Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}},
	})
	if err != nil {
		return storage.Record{}, err
	}
	if len(recs) == 0 {
		return storage.Record{}, storage.ErrNotFound
	}
	return recs[0], nil
}

// ---------------------------------------------------------------------------
// Validatsiya
// ---------------------------------------------------------------------------

// errUnknownField — Create/Update'ga Document sxemasida e'lon qilinmagan
// maydon nomi berilganda (masalan AI skriptidagi tipografik xato).
// Hujjat holati ziddiyatlari (2026-09-14) — errors.Is bilan tanib olinadi,
// `api` ularni 409 Conflict'ga xaritalaydi (api/response.go, statusFor).
// Xato matnlari 2026-09-14'gacha bo'lganidek.
var (
	// ErrAlreadyPosted — o'tkazilgan hujjatni tahrirlashga urinish.
	ErrAlreadyPosted = errors.New("hujjat allaqachon o'tkazilgan (posted)")
	// ErrNotPosted — o'tkazilmagan hujjatni Unpost qilishga urinish.
	ErrNotPosted = errors.New("hujjat allaqachon o'tkazilmagan (posted=false)")

	// ErrMarkedForDeletion — hujjat o'chirishga belgilangan (holatini o'zgartirib
	// bo'lmaydi). posting.ErrMarkedForDeletion'ning tengdoshi (paketlar bir-birini
	// import qilmaydi); API ikkalasini bir xil kod/status bilan xaritalaydi.
	ErrMarkedForDeletion = errors.New("hujjat o'chirishga belgilangan")
	// ErrLaterDocumentExists — Unpost xavfsizlik sharti buzildi: shu kalit/
	// hisob bo'yicha bu hujjatdan KEYIN yozilgan boshqa hujjat bor.
	ErrLaterDocumentExists = errors.New("bu hujjatdan KEYIN yozilgan boshqa hujjat bor")
)

var errUnknownField = errors.New("noma'lum maydon")

// validateFieldValue — bitta qiymatning FieldDef.Type'ga mos ekanini
// tekshiradi. AGENTS.md rule 1 ("float64 QABUL QILINMAYDI") shu yerda ham
// amal qiladi: decimal maydon FAQAT string sifatida qabul qilinadi.
// optionalEmpty — ixtiyoriy maydonning bo'sh qiymati: matn — "" (ustun NOT NULL), havola — NULL.
func optionalEmpty(f metadata.FieldDef) any {
	if f.Type != metadata.TypeString {
		return nil // ixtiyoriy havola/son/sana — NULL (2026-12-01)
	}
	return ""
}

func validateFieldValue(f metadata.FieldDef, v any) error {
	err := checkFieldValue(f, v)
	if err == nil {
		return nil
	}
	reason := ReasonInvalid
	if v == nil {
		reason = ReasonRequired
	}
	return &FieldError{Field: f.Name, Reason: reason, Err: err}
}

func checkFieldValue(f metadata.FieldDef, v any) error {
	if f.Optional && (v == nil || v == "") {
		return nil // ixtiyoriy maydon bo'sh (2026-12-01)
	}
	switch f.Type {
	case metadata.TypeDecimal:
		if _, ok := v.(string); !ok {
			return fmt.Errorf("maydon %q — decimal, matn (\"123.45\") sifatida berilishi shart, olingan turi: %T", f.Name, v)
		}
	case metadata.TypeInt64:
		switch v.(type) {
		case int64, int:
		default:
			return fmt.Errorf("maydon %q — int, olingan turi: %T", f.Name, v)
		}
	case metadata.TypeBool:
		if _, ok := v.(bool); !ok {
			return fmt.Errorf("maydon %q — bool, olingan turi: %T", f.Name, v)
		}
	case metadata.TypeTimestamp:
		if _, ok := v.(time.Time); !ok {
			return fmt.Errorf("maydon %q — timestamp (time.Time), olingan turi: %T", f.Name, v)
		}
	case metadata.TypeString, metadata.TypeUUID, metadata.TypeRef, metadata.TypeEnum:
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("maydon %q — matn, olingan turi: %T", f.Name, v)
		}
		if err := metadata.CheckText(s); err != nil {
			return fmt.Errorf("maydon %q: %w", f.Name, err)
		}
	default:
		return fmt.Errorf("maydon %q: noma'lum DataType: %v", f.Name, f.Type)
	}
	return nil
}

// validateHeader — header xaritasini Document.HeaderFields'ga solishtiradi.
// requireAll == true (Create) — HAR BIR HeaderField berilgan bo'lishi SHART
// (NOT NULL ustunlarga mos). requireAll == false (Update) — faqat berilgan
// maydonlar tekshiriladi (qisman yangilash). Ikkala holatda ham — xaritadagi
// noma'lum (Document'da e'lon qilinmagan) maydon DARHOL rad etiladi.
func validateHeader(doc *metadata.DocumentDef, header map[string]any, requireAll bool) error {
	known := make(map[string]metadata.FieldDef, len(doc.HeaderFields))
	for _, f := range doc.HeaderFields {
		known[f.Name] = f
		if v, ok := header[f.Name]; ok && f.Optional && f.Type != metadata.TypeString && v == "" {
			header[f.Name] = nil // bo'sh ixtiyoriy havola — NULL (2026-12-01)
		}
	}

	// Hujjat sanasi (2026-12-06, tizim maydoni): berilsa - sana bo'lishi shart, yaratishda berilmasa - joriy
	// "devor soati".
	if v, ok := header[metadata.DocumentDateColumn]; ok {
		t, isTime := v.(time.Time)
		if !isTime || t.IsZero() {
			return fmt.Errorf("header.%q (hujjat sanasi) sana bo'lishi kerak, berilgan: %T", metadata.DocumentDateColumn, v)
		}
	} else if requireAll {
		header[metadata.DocumentDateColumn] = metadata.WallClock(time.Now())
	}

	if requireAll {
		for _, f := range doc.HeaderFields {
			v, ok := header[f.Name]
			if !ok {
				if _, isChars := f.RefChartOfCharacteristics(); isChars && f.Type == metadata.TypeRef {
					continue // ПВХ xususiyatlari — ixtiyoriy (ustun standarti: bo'sh obyekt)
				}
				if f.Optional {
					header[f.Name] = optionalEmpty(f) // ixtiyoriy maydon (2026-12-01)
					continue
				}
				return &FieldError{Field: f.Name, Reason: ReasonRequired, Err: fmt.Errorf("header maydoni %q berilmagan", f.Name)}
			}
			if err := validateFieldValue(f, v); err != nil {
				return err
			}
		}
	}

	for k, v := range header {
		if k == metadata.DocumentDateColumn {
			continue
		}
		f, ok := known[k]
		if !ok {
			return fmt.Errorf("%w: header.%q (Document.%s.HeaderFields'da yo'q)", errUnknownField, k, doc.Name)
		}
		if !requireAll {
			if err := validateFieldValue(f, v); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateSections — Create uchun: sections xaritasidagi HAR BIR bo'lim
// Document.TabularSections'da e'lon qilingan bo'lishi va har bir qatorda
// BARCHA maydonlar to'liq berilgan bo'lishi kerak.
func validateSections(doc *metadata.DocumentDef, sections map[string][]map[string]any) error {
	known := make(map[string]bool, len(doc.TabularOrder))
	for _, s := range doc.TabularOrder {
		known[s] = true
	}
	for secName, rows := range sections {
		if !known[secName] {
			return fmt.Errorf("noma'lum tabel qismi %q", secName)
		}
		if err := validateSectionRows(doc, secName, rows); err != nil {
			return err
		}
	}
	return nil
}

// validateSectionRows — bitta tabel qismining qatorlarini tekshiradi: har
// bir qatorda Document.TabularSections[secName]'dagi HAR BIR maydon aniq
// bitta bor bo'lishi (to'liq, qisman EMAS — tabel qatori har doim BUTUN
// almashtiriladi, qarang: Update doc-izohi) va noma'lum maydon yo'qligi.
func validateSectionRows(doc *metadata.DocumentDef, secName string, rows []map[string]any) error {
	fields, ok := doc.TabularSections[secName]
	if !ok {
		return fmt.Errorf("noma'lum tabel qismi %q", secName)
	}
	known := make(map[string]metadata.FieldDef, len(fields))
	for _, f := range fields {
		known[f.Name] = f
	}
	for i, row := range rows {
		for _, f := range fields {
			if v, ok := row[f.Name]; ok && f.Optional && f.Type != metadata.TypeString && v == "" {
				row[f.Name] = nil // bo'sh ixtiyoriy havola — NULL (2026-12-01)
			}
			v, ok := row[f.Name]
			if !ok {
				if f.Optional {
					row[f.Name] = optionalEmpty(f)
					continue
				}
				return &FieldError{Group: metadata.PermDocuments, Object: doc.Name, Section: secName, Row: i + 1, Field: f.Name, Reason: ReasonRequired,
					Err: fmt.Errorf("%s[%d]: maydon %q berilmagan", secName, i, f.Name)}
			}
			if err := validateFieldValue(f, v); err != nil {
				return AtObject(AtRow(fmt.Errorf("%s[%d]: %w", secName, i, err), secName, i), metadata.PermDocuments, doc.Name)
			}
		}
		for k := range row {
			if _, ok := known[k]; !ok {
				return fmt.Errorf("%w: %s[%d].%q", errUnknownField, secName, i, k)
			}
		}
	}
	return nil
}

// unpostSideTables - hujjat yozadigan ma'lumot va hisob-kitob registrlari jadvallari.
func unpostSideTables(doc *metadata.DocumentDef) []string {
	var out []string
	for _, ir := range doc.PostInfoRegisterDefs() {
		out = append(out, postgres.InfoRegisterTable(ir.Name))
	}
	for _, cr := range doc.PostCalcRegisterDefs() {
		out = append(out, postgres.CalcRegisterTable(cr.Name))
	}
	return out
}

// rowAfter - bazadan öqilgan qator ustiga yozilgan maydonlar. Öqilgan qator kaliti - sxemadagi nom yoki ustun nomi (kiçik
// harf), şuning uçun ikkalasi ham almaştiriladi.
func rowAfter(row, written map[string]any) map[string]any {
	out := maps.Clone(row)
	for k, v := range written {
		if low := strings.ToLower(k); low != k {
			delete(out, low)
		}
		out[k] = v
	}
	return out
}

type rowCheckKey struct{}

// WithRowCheck - UpdateAt, Unpost, SetDeletionMark va SetStateWith hujjatning özi öqigan maydonlarini check'ga beradi; xato
// bölsa hech narsa yozilmaydi. Yoziş şu maydonlar versiyasiga bog'langan: çaqiruvçi oldinroq tekşirgan yozuv emas, aynan
// özgartirilayotgani tekşiriladi (qator doirasi, 0.61).
func WithRowCheck(ctx context.Context, check func(fields map[string]any) error) context.Context {
	return context.WithValue(ctx, rowCheckKey{}, check)
}

func checkRow(ctx context.Context, fields map[string]any) error {
	if check, ok := ctx.Value(rowCheckKey{}).(func(map[string]any) error); ok {
		return check(fields)
	}
	return nil
}

type unpostCheckKey struct{}

// WithUnpostCheck - SetDeletionMark ötkazilgan hujjatni belgilaşdan (demak, bekor qilişdan) oldin check'ni bazadagi
// joriy maydonlar bilan çaqiradi; xato bölsa hech narsa özgarmaydi (0.59, bekor qiliş huquqi alohida). Hujjat şu orada
// özgarsa bekor qiliş versiya tekşiruvida töxtaydi.
func WithUnpostCheck(ctx context.Context, check func(fields map[string]any) error) context.Context {
	return context.WithValue(ctx, unpostCheckKey{}, check)
}

// Before - foydalanuvçi amalidan oldingi tekşiruvlar (`before_unpost`, `before_delete` skriptlari). fields - bazadan şu
// amalning özi öqigan qator, yoziş uning versiyasiga bog'langan: hujjat shu orada özgarsa amal ErrStaleState bilan töxtaydi.
// Xato bölsa hech narsa yozilmaydi. Maydonlardan biri nil bölişi mumkin.
type Before struct {
	Unpost func(fields map[string]any) error
	Delete func(fields map[string]any) error
}

func (b Before) unpost(fields map[string]any) error { return runBefore(b.Unpost, fields) }
func (b Before) delete(fields map[string]any) error { return runBefore(b.Delete, fields) }

func runBefore(fn func(map[string]any) error, fields map[string]any) error {
	if fn == nil {
		return nil
	}
	return fn(fields)
}

type beforeKey struct{}

// WithBefore - Unpost va SetDeletionMark (belgi qöyişda; ötkazilgan hujjatda avval Unpost, keyin Delete) b ni huquq va
// holat tekşiruvlaridan keyin, tranzaksiyadan oldin çaqiradi. Tizim amallari (qayta ötkaziş, tahrir, almaşuv) buni bermaydi:
// u yerda bekor qiliş vaqtinça yoki boşqa bazada tekşirilgan.
func WithBefore(ctx context.Context, b Before) context.Context {
	return context.WithValue(ctx, beforeKey{}, b)
}

func beforeOf(ctx context.Context) Before {
	b, _ := ctx.Value(beforeKey{}).(Before)
	return b
}

type unpostTxKey struct{}

// WithUnpostTx - fn bekor qiliş tranzaksiyasining içida, Commit'dan oldin bajariladi (hujjat qatori yozilib bölgan); xato
// bölsa hujjat ötkazilganiça qoladi. Vaqtinça bekor qiluvçi amal qaytariş yozuvini şu yerda qoldiradi: hujjat bekor bölgani
// va yozuv birga saqlanadi (0.62, api/unposted.go).
func WithUnpostTx(ctx context.Context, fn func(ctx context.Context, tx storage.Tx) error) context.Context {
	return context.WithValue(ctx, unpostTxKey{}, fn)
}

type pastCheckKey struct{}

// WithPastCheck - bekor qiliş (SetDeletionMark ham) ötgandan keyin fn ga oldingi sanalarda paydo bölgan minuslar beriladi
// (storage.PastShortages): masalan kirim bekor qilindi, undan keyingi kunda sotuvga qoldiq yetmay qoldi. Bu rad etiş emas.
func WithPastCheck(ctx context.Context, fn func([]*storage.ShortageError)) context.Context {
	return context.WithValue(ctx, pastCheckKey{}, fn)
}

type skipBalanceKey struct{}

// WithoutBalanceCheck - bekor qilishda `non_negative` tekshiruvi o'tkazib yuboriladi. FAQAT hujjatlarni qayta
// o'tkazish (ketma-ketlikni tiklash, api/repost.go) uchun: u navbatdagi hamma hujjatni oxiridan bekor qilib, keyin
// boshidan qayta o'tkazadi - bekor qilish bosqichida qoldiq vaqtincha manfiyga tushadi, haqiqatan yetmagan tovar
// esa qayta o'tkazishda ushlanadi (u yerda tekshiruv ishlaydi). Boshqa joyda ishlatmang (2026-12-19).
func WithoutBalanceCheck(ctx context.Context) context.Context {
	return context.WithValue(ctx, skipBalanceKey{}, true)
}

func skipBalanceCheck(ctx context.Context) bool {
	v, _ := ctx.Value(skipBalanceKey{}).(bool)
	return v
}

type laterAsSequenceKey struct{}

// WithLaterAsSequence - bekor qilishda "keyingi hujjat bor" sharti bloklamaydi: bekor qilish davom etadi, natijasi
// tartibga bog'liq registrda esa ketma-ketlik belgilanadi (internal/sequence; 1C kabi, "Ketma-ketlikni tiklash" keyingi
// hujjatlarni qayta o'tkazadi). FAQAT o'tkazilgan hujjatni tahrirlab qayta o'tkazish (api/doc_repost.go) uchun: hujjat shu zahoti
// qayta o'tkaziladi, oddiy bekor qilish esa avvalgidek bloklanadi (2026-12-20). Taqiqlash sanasi, yopilgan davr va
// non_negative tekshiruvlariga ta'sir qilmaydi.
func WithLaterAsSequence(ctx context.Context) context.Context {
	return context.WithValue(ctx, laterAsSequenceKey{}, true)
}

func laterAsSequence(ctx context.Context) bool {
	v, _ := ctx.Value(laterAsSequenceKey{}).(bool)
	return v
}

// documentDate - hujjat qatoridagi sana (`date` tizim ustuni; backend uni vaqt yoki matn qilib qaytaradi).
func documentDate(rec storage.Record) (time.Time, bool) {
	switch v := rec.Fields[metadata.DocumentDateColumn].(type) {
	case time.Time:
		return v, !v.IsZero()
	case string:
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02"} {
			if t, err := time.Parse(layout, v); err == nil {
				return t, true
			}
		}
	}
	return time.Time{}, false
}

// derivedSet - hujjatdan hosil bölgan, bekor qilişda öçiriladigan qatorlar to'plami (bitta jadval va recorder_type).
type derivedSet struct {
	table        string
	recorderType string
	recorders    []string
	locks        []storage.LockKey // nishon leder hisoblari (ötkaziş bilan bir xil kalit)
	periods      []time.Time
	rows         []map[string]any // iz (logRows) uçun
}

// checkLock - qatorlardan birortasi yopilgan davrda bölsa xato.
func (d derivedSet) checkLock(ctx context.Context, store any) error {
	if d.recorderType == metadata.CalcRecalcRecorderType {
		return storage.CheckRegistrationLock(ctx, store, d.periods...)
	}
	for _, p := range d.periods {
		if err := storage.CheckPeriodLock(ctx, store, p); err != nil {
			return err
		}
	}
	return nil
}

// schemaKey - WithSchema konteksti.
type schemaKey struct{}

// WithSchema - Unpost'ga sxemani beradi: hujjat provodkalaridan mapping orqali hosil bölgan nishon leder qatorlarini
// topiş uçun kerak (hujjat taʼrifining özi ularni bilmaydi). Berilmasa bu qatorlar öçirilmaydi (avvalgi xatti-harakat).
func WithSchema(ctx context.Context, reg *metadata.SchemaRegistry) context.Context {
	return context.WithValue(ctx, schemaKey{}, reg)
}

// RecalcLock - hisob-kitob registri tuzatişlarining qulfi (O39): qayta hisoblaş va asl yozuvni öçiradigan bekor qiliş
// navbat bilan işlaydi. Ötkaziş uni olmaydi: yangi yozuvni keyingi qayta hisoblaş hisobga oladi.
func RecalcLock(register string) storage.LockKey {
	return storage.LockKey{Register: "calc:" + register}
}

// finder - storage.Engine yoki oçiq tranzaksiya (storage.TxReader).
type finder interface {
	Find(ctx context.Context, q storage.Query) ([]storage.Record, error)
}

// derivedRows - (1) qayta hisoblaş tuzatişlari: hujjatning hisob-kitob yozuvlariga bog'langanlari (recorder_id - asl
// yozuvdan deterministik); (2) mapping natijasi: shu hujjat recorder_id'li, "mapping:<Nom>" turidagi nishon leder
// qatorlari. Ikkalasi ham izga yoziladi.
func derivedRows(ctx context.Context, store finder, doc *metadata.DocumentDef, id string, sideIDs map[string][]string) ([]derivedSet, error) {
	var out []derivedSet
	for _, cr := range doc.PostCalcRegisterDefs() {
		tbl := postgres.CalcRegisterTable(cr.Name)
		var rids []string
		for _, src := range sideIDs[tbl] {
			rids = append(rids, metadata.RecalcRecorderID(cr.Name, src))
		}
		if len(rids) == 0 {
			continue
		}
		recs, err := store.Find(ctx, storage.Query{Table: tbl, Where: []storage.Condition{
			{Column: "recorder_id", Op: storage.OpIn, Value: rids}, {Column: "recorder_type", Op: storage.OpEq, Value: metadata.CalcRecalcRecorderType},
		}})
		if err != nil {
			return nil, fmt.Errorf("%s tuzatişlarini öqişda xato: %w", tbl, err)
		}
		if len(recs) == 0 {
			continue
		}
		set := derivedSet{table: tbl, recorderType: metadata.CalcRecalcRecorderType}
		seen := map[string]bool{}
		for _, r := range recs {
			set.rows = append(set.rows, r.Fields)
			if p, ok := r.Fields["registration_period"].(time.Time); ok {
				set.periods = append(set.periods, p)
			}
			rid := fmt.Sprint(r.Fields["recorder_id"])
			if !seen[rid] {
				seen[rid] = true
				set.recorders = append(set.recorders, rid)
			}
		}
		out = append(out, set)
	}

	reg, _ := ctx.Value(schemaKey{}).(*metadata.SchemaRegistry)
	own := map[string]bool{}
	for _, ar := range doc.PostLedgerDefs() {
		own[ar.Name] = true
	}
	for _, dl := range reg.DerivedLedgers(doc) {
		if own[dl.Ledger.Name] {
			continue // hujjatning özi yozadigan leder: 4.5-qadam recorder_id böyiça hammasini öçiradi
		}
		tbl := postgres.LedgerTable(dl.Ledger.Name)
		recs, err := store.Find(ctx, storage.Query{Table: tbl, Where: []storage.Condition{
			{Column: "recorder_id", Op: storage.OpEq, Value: id}, {Column: "recorder_type", Op: storage.OpEq, Value: dl.RecorderType},
		}})
		if err != nil {
			return nil, fmt.Errorf("%s öqişda xato: %w", tbl, err)
		}
		if len(recs) == 0 {
			continue
		}
		set := derivedSet{table: tbl, recorderType: dl.RecorderType, recorders: []string{id}}
		for _, r := range recs {
			set.rows = append(set.rows, r.Fields)
			if p, ok := r.Fields["period"].(time.Time); ok {
				set.periods = append(set.periods, p)
			}
			for _, col := range []string{"debit_account", "credit_account"} {
				if r.Fields[col] == nil {
					continue // balansdan taşqari provodkaning böş tomoni
				}
				set.locks = append(set.locks, storage.LockKey{Register: ledgerLockPrefix + dl.Ledger.Name,
					Key: storage.BalanceKey{Dims: map[string]any{"account": strings.ToLower(fmt.Sprint(r.Fields[col]))}}})
			}
		}
		out = append(out, set)
	}
	return out, nil
}

// laterBlocks - şu registrda keyingi harakat bekor qilişga tösiqmi (0.59). Tartibga bog'liq registrda (partiya) - ha: undan
// keyingi hujjat aynan şu yozuvdan olgan. Oddiy qoldiqda - yöq, uni minusdan `non_negative` saqlaydi; resursda u
// yozilmagan bölsa himoya yöq, şuning uçun eski tösiq qoladi. Aylanma registrda qoldiq yöq.
func laterBlocks(rd *metadata.RegisterDef) bool {
	if rd == nil || rd.Kind != metadata.KindBalance {
		return false
	}
	if on, _ := rd.SequenceRule(); on {
		return true
	}
	return !guarded(rd)
}

// laterExpenseOnly - tösiq faqat keyingi çiqim, yaʼni şu partiyadan olgan hujjat (0.60.1). Bir partiyaga keyin tuşgan
// yana bir kirim bekor qilinayotganiga tayanmaydi, ilgari esa uni öçirişga belgilaşni ham taqiqlardi.
func laterExpenseOnly(rd *metadata.RegisterDef) bool {
	on, expenseOnly := rd.SequenceRule()
	return on && expenseOnly && guarded(rd)
}

// guarded - har resursda `non_negative` yozilgan: qoldiq minusi bekor qilişda tekşiriladi yoki muallif unga ruxsat bergan.
func guarded(rd *metadata.RegisterDef) bool {
	for _, f := range rd.Resources {
		if f.NonNegative == nil {
			return false
		}
	}
	return true
}
