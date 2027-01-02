package api

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/internal/textenc"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Ishlov (Processor, 2026-10-02): POST /api/v1/processors/{name}/run {"params": {...}} — Tengo skriptini
// bajaradi (qarang businesslogic/processor.go). Skript yaratmoqchi bo'lgan ma'lumotnoma elementlari va
// hujjatlar (2026-12-07) ishlov TUGAGACH BITTA tranzaksiyada yoziladi (biri yiqilsa — hech biri; avval
// elementlar, keyin hujjatlar - hujjat shu ishlovda yaratilgan elementga havola qila oladi). `post: true`
// hujjatlar commit'dan keyin bittadan odatdagi o'tkazish bilan o'tkaziladi (qulf, Smart Retry, qoldiq nazorati):
// o'tkazilmagani qoralama bo'lib qoladi va javobda sababi bilan ko'rsatiladi. Javob: {"log": [...], "created": N,
// "updated": N, "posted": N, "not_posted": N, "items": [{"catalog"|"document": "...", "id": "...", "posted",
// "post_error"}]}. Parametrlar sxemadagi `params:` bo'yicha (`optional: true` siz majburiy; decimal — MATN). Ruxsat: rolning
// `processors: {Nom: [run]}` (ishlov - sxema kodi, ishonchli: yaratilayotgan obyektlar huquqi va `before_write`
// tekshirilmaydi, HTTP servis kabi).

type processorRunRequest struct {
	Params map[string]any `json:"params"`
	// Natija jadvali (2026-12-08): Mode "preview" - faqat o'qish; Selected - bajarishda belgilangan kalitlar.
	Mode     string
	Selected map[string]bool
}

// processorFileMax — `type: file` parametrining eng katta hajmi (dekodlangan baytlar).
const processorFileMax = 8 << 20

func (s *Server) handleProcessorRun(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	p, ok := s.reg().Processor(name)
	if !ok {
		writeError(w, fmt.Errorf("%w: processor %q sxemada yo'q", storage.ErrNotFound, name))
		return
	}
	if b := s.reg().BotOfHandler(p.Name); b != nil {
		writeError(w, fmt.Errorf("işlov %q - Telegram boti %q ishlovçisi: u botga xabar kelganda özi işga tuşadi, qöl bilan işga tuşirilmaydi (botni sozlaş: Система -> Telegram)", p.Name, b.Name))
		return
	}
	if l := s.reg().PhoneLineOf(p.Name); l != nil {
		writeError(w, fmt.Errorf("işlov %q telefon liniyasi %q niki: u faqat suhbat paytida bajariladi, qöl bilan işga tuşirilmaydi", p.Name, l.Name))
		return
	}
	// Fayl parametri base64 bilan keladi (8 MB fayl ~ 10.7 MB matn).
	r.Body = http.MaxBytesReader(w, r.Body, processorFileMax*4/3+1<<20)
	body, err := decodeJSONFields(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var req processorRunRequest
	if raw, ok := body["params"]; ok {
		m, isMap := raw.(map[string]any)
		if !isMap {
			writeError(w, fmt.Errorf("\"params\" JSON obyekt bo'lishi kerak"))
			return
		}
		req.Params = m
	}
	if err := parseResultRequest(p, body, &req); err != nil {
		writeError(w, err)
		return
	}
	if req.Mode == "preview" {
		out, err := s.previewProcessor(r.Context(), p, req.Params)
		if err != nil {
			writeError(w, err)
			return
		}
		s.grantImages(r, imageNamesOf(p.Result), out["rows"], req.Params)
		writeJSON(w, http.StatusOK, out)
		return
	}
	if p.Background {
		// 2026-12-07: fon ishi - parametrlar shu yerda tekshiriladi (xato darhol 400), skript alohida bajariladi.
		params, err := processorParams(p, req.Params)
		if err != nil {
			writeError(w, err)
			return
		}
		j, err := s.startProcessorJob(r, p, params)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"job": j.ID})
		return
	}
	out, err := s.execProcessorSelected(noGateWait(r.Context()), p, req.Params, req.Selected)
	if msgs, ok := out["messages"].([]string); ok && err == nil {
		addUserMessages(r.Context(), msgs)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// execProcessor — ishlovni bajaradi (HTTP so'rovi va reglament ishi uchun umumiy, B28): parametrlar
// tekshiriladi va kanonik shaklga keltiriladi, skript ishlaydi, yaratilgan ma'lumotnoma elementlari bitta
// tranzaksiyada yoziladi. Natija: {"log", "created", "items"}.
func (s *Server) execProcessor(ctx context.Context, p *metadata.ProcessorDef, raw map[string]any) (map[string]any, error) {
	return s.execProcessorSelected(ctx, p, raw, nil)
}

// execProcessorSelected — execProcessor, natija jadvali bor ishlovda belgilangan qatorlar bilan (2026-12-08).
// Natija jadvali bor ishlov belgilanmagan holda (reglament ishi, yangilash ishlovchisi) bajarilmaydi.
func (s *Server) execProcessorSelected(ctx context.Context, p *metadata.ProcessorDef, raw map[string]any, selected map[string]bool) (map[string]any, error) {
	if len(p.Result) > 0 && len(selected) == 0 {
		return nil, fmt.Errorf("Processor.%s natija jadvali bilan ishlaydi: avval o'qing (mode: preview) va qatorlarni belgilang (selected)", p.Name)
	}
	params, err := processorParams(p, raw)
	if err != nil {
		return nil, err
	}
	ctx = withSelected(ctx, selected)
	return s.runProcessor(ctx, p, params, nil)
}

// parseResultRequest — `mode` va `selected` (faqat `result:` e'lon qilingan ishlovda).
func parseResultRequest(p *metadata.ProcessorDef, body map[string]any, req *processorRunRequest) error {
	mode, hasMode := body["mode"]
	sel, hasSel := body["selected"]
	if len(p.Result) == 0 {
		if hasMode || hasSel {
			return fmt.Errorf("Processor.%s natija jadvalisiz (result:) - mode va selected berilmaydi", p.Name)
		}
		return nil
	}
	if hasMode {
		m, ok := mode.(string)
		if !ok || m != "preview" {
			return fmt.Errorf("mode faqat \"preview\" bo'lishi mumkin")
		}
		if hasSel {
			return fmt.Errorf("mode: preview bilan selected berilmaydi")
		}
		req.Mode = m
		return nil
	}
	list, ok := sel.([]any)
	if !hasSel || !ok {
		return fmt.Errorf("Processor.%s: belgilangan qatorlar (selected: [kalit, ...]) yoki mode: \"preview\" kerak", p.Name)
	}
	if len(list) == 0 {
		return fmt.Errorf("hech bir qator belgilanmagan")
	}
	req.Selected = make(map[string]bool, len(list))
	for _, x := range list {
		k, ok := x.(string)
		if !ok || k == "" {
			return fmt.Errorf("selected: kalitlar bo'sh bo'lmagan matn bo'lishi kerak")
		}
		req.Selected[k] = true
	}
	return nil
}

type selectedKey struct{}

func withSelected(ctx context.Context, sel map[string]bool) context.Context {
	if sel == nil {
		return ctx
	}
	return context.WithValue(ctx, selectedKey{}, sel)
}

// previewProcessor — "o'qish" bosqichi: skript bajariladi, natija jadvali qaytariladi, HECH NARSA yozilmaydi
// (yaratish, yangilash, hujjatlar, xabarnomalar buferi tashlab yuboriladi).
func (s *Server) previewProcessor(ctx context.Context, p *metadata.ProcessorDef, raw map[string]any) (map[string]any, error) {
	params, err := processorParams(p, raw)
	if err != nil {
		return nil, err
	}
	consts, err := posting.LoadConstants(ctx, s.reg(), s.Store)
	if err != nil {
		return nil, err
	}
	res, err := businesslogic.RunProcessor(s.reg(), businesslogic.ProcessorContext{Ctx: context.WithoutCancel(ctx), Processor: p, Params: params, Query: s.scriptQuery(ctx), QueryPrivileged: s.scriptQueryPrivileged(ctx),
		Constants: consts, OneC: s.scriptOneC(ctx), Endpoints: s.scriptEndpoints(ctx), Mail: s.scriptMail(ctx), AI: s.scriptAI(ctx), Print: s.scriptPrint(ctx), Preview: true})
	if err != nil {
		return nil, err
	}
	log := res.Log
	if log == nil {
		log = []string{}
	}
	return map[string]any{"rows": res.Rows, "log": log, "messages": res.Messages}, nil
}

// processorParams — kirish parametrlari: `optional: true` bölmaganlari majburiy, FieldDef turlariga keltiriladi.
// Berilmagan ixtiyoriy parametr: matn - böş matn (forma ham şuni yuboradi), boşqasi - undefined (C-F47). `type: file`
// parametri {name, data: base64} ko'rinishida keladi va skriptga {name, size, text, encoding, bytes} bo'lib
// beriladi (text - UTF-8 yoki Windows-1251 avtomatik aniqlanadi).
func processorParams(p *metadata.ProcessorDef, raw map[string]any) (map[string]any, error) {
	absent := map[string]any{}
	for _, f := range p.Params {
		if v, ok := raw[f.Name]; f.Optional && (!ok || v == nil) {
			absent[f.Name] = nil
			if f.Type == metadata.TypeString && f.Format != metadata.FormatFile {
				absent[f.Name] = ""
			}
			continue
		} else if !ok {
			return nil, &document.FieldError{Group: metadata.PermProcessors, Object: p.Name, Field: f.Name, Reason: document.ReasonRequired, Err: fmt.Errorf("parametr %q berilmagan", f.Name)}
		}
	}
	var plain []metadata.FieldDef
	files := map[string]any{}
	rest := make(map[string]any, len(raw))
	for k, v := range raw {
		if _, skip := absent[k]; !skip {
			rest[k] = v
		}
	}
	for _, f := range p.Params {
		if _, skip := absent[f.Name]; skip {
			continue
		}
		if f.Format != metadata.FormatFile {
			plain = append(plain, f)
			continue
		}
		fv, err := decodeFileParam(f.Name, raw[f.Name])
		if err != nil {
			return nil, err
		}
		files[f.Name] = fv
		delete(rest, f.Name)
	}
	out, err := coerceParams(fieldMap(plain), rest)
	if err != nil {
		return nil, document.AtObject(err, metadata.PermProcessors, p.Name)
	}
	for k, v := range files {
		out[k] = v
	}
	for k, v := range absent {
		out[k] = v
	}
	return out, nil
}

// decodeFileParam — {name: "ko'chirma.txt", data: "<base64>"} -> skript qiymati.
func decodeFileParam(name string, v any) (map[string]any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("parametr %q: fayl {name, data (base64)} obyekti bo'lishi kerak", name)
	}
	fname, _ := m["name"].(string)
	data, ok := m["data"].(string)
	if !ok {
		return nil, fmt.Errorf("parametr %q: fayl mazmuni (data, base64) berilmagan", name)
	}
	if base64.StdEncoding.DecodedLen(len(data)) > processorFileMax+3 {
		return nil, fmt.Errorf("parametr %q: fayl %d MB dan katta", name, processorFileMax>>20)
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, fmt.Errorf("parametr %q: fayl mazmuni base64 emas: %w", name, err)
	}
	if len(b) > processorFileMax {
		return nil, fmt.Errorf("parametr %q: fayl %d MB dan katta", name, processorFileMax>>20)
	}
	text, enc := textenc.Auto(b)
	return map[string]any{"name": fname, "size": int64(len(b)), "text": text, "encoding": enc, "bytes": b}, nil
}

// runProcessor — skript va natijani yozish. job berilsa (fon ishi): ctx bekor qilinishi skriptni to'xtatadi,
// vaqt chegarasi ishlovning `timeout`i, `progress(...)` ishga yoziladi; natija YOZILISHI boshlangach bekor
// qilish e'tiborsiz (tranzaksiya oxirigacha boradi, aks holda yarim natija bo'lardi).
func (s *Server) runProcessor(ctx context.Context, p *metadata.ProcessorDef, params map[string]any, j *bgJob) (map[string]any, error) {
	name := p.Name
	ctx, once := takeOneTime(ctx)
	consts, err := posting.LoadConstants(ctx, s.reg(), s.Store)
	if err != nil {
		return nil, err
	}
	narrowed := "" // qator çeklovi bilan öqilgan birinçi manba
	pc := businesslogic.ProcessorContext{Ctx: context.WithoutCancel(ctx), Processor: p, Params: params, Query: s.scriptQueryNoting(ctx, &narrowed), QueryPrivileged: s.scriptQueryPrivileged(ctx), Constants: consts, OneC: s.scriptOneC(ctx), Endpoints: s.scriptEndpoints(ctx), Mail: s.scriptMail(ctx), AI: s.scriptAI(ctx)}
	if sel, ok := ctx.Value(selectedKey{}).(map[string]bool); ok {
		pc.Selected = sel
	}
	pc.Approved, _ = ctx.Value(approvedExternalKey{}).(string)
	pc.Telegram = s.scriptTelegram(ctx)
	pc.Print = s.scriptPrint(ctx)
	if bm, ok := ctx.Value(botMsgKey{}).(*businesslogic.BotMessage); ok {
		pc.Bot = bm // 2026-12-08: Telegram bot ishlovchisi (telegram.go)
	}
	if j != nil {
		pc.Ctx, pc.Timeout, pc.Progress = ctx, p.RunTimeout(), j.progress
	} else if p.Background {
		pc.Ctx, pc.Timeout = ctx, p.RunTimeout() // reglament ishi (B28) fon ishlovini o'z vaqt chegarasi bilan bajaradi
	} else if ctx.Value(jobCtxKey{}) != nil {
		pc.Ctx = ctx // oddiy işlov ham reglament işida töxtatiladi (dastur yopilişi, shutdown.go); vaqt çegarasi odatdagi
	}
	phone := phoneRunFrom(ctx)
	if phone != nil {
		s.phoneContext(ctx, phone, &pc)
	}
	res, err := businesslogic.RunProcessor(s.reg(), pc)
	if err != nil {
		return nil, err
	}
	if len(res.Datasets) > 0 && narrowed != "" {
		// Nusxa hamma foydalanuvçi uçun bitta: çeklangan foydalanuvçining qatorlari bilan almaştirilsa, boşqalar ham çala
		// hisobot körardi. Heç narsa yozilmasdan rad etiladi.
		return nil, fmt.Errorf("processor %q: Dataset.%s yangilanmadi: %s dan faqat sizga ruxsat etilgan qatorlar öqildi, nusxa esa hamma uçun bitta. Işlovni çeklovsiz foydalanuvçi yoki reglament işi bajarsin (yoki skriptda query.privileged işlating)",
			name, res.Datasets[0].Name, narrowed)
	}
	items := make([]map[string]any, 0, len(res.Creates)+len(res.Documents))
	docs, err := s.coerceScriptDocuments(res.Documents)
	if err != nil {
		return nil, fmt.Errorf("processor %q: %w", name, err)
	}
	if phone != nil {
		if phone.tool != nil && phone.tool.NeedsOffer && phone.call.Offer != nil {
			return map[string]any{"items": items}, nil // narx özgardi: yangi taklif aytiladi, heç narsa yozilmaydi
		}
		if err := s.phoneWrites(ctx, phone, res, docs); err != nil {
			return nil, fmt.Errorf("processor %q: %w", name, err)
		}
		if err := ctx.Err(); err != nil { // mijoz gapni böldi yoki vaqt tugadi
			return nil, err
		}
	}
	// Hujjat ötkazadigan işlov: qayta ötkaziş tugaşi yozişdan OLDIN kutiladi (foydalanuvçi işga tuşirgani esa heç narsa
	// yozmasdan rad etiladi), aks holda hujjatlar yaratilib, ötkazilmay qolardi.
	if slices.ContainsFunc(docs, func(d scriptDoc) bool { return d.post }) {
		var release func()
		if ctx, release, err = s.gate.enter(ctx); err != nil {
			return nil, fmt.Errorf("processor %q: %w", name, err)
		}
		defer release()
	}
	// Telegram xabarlari (2026-12-08): bog'langan chatlarga - yozuvlar bilan BITTA tranzaksiyada outbox'ga.
	tgMsgs, tgNotes, err := s.tgOutbox(ctx, res.Telegram, "processor", name)
	if err != nil {
		return nil, fmt.Errorf("processor %q: %w", name, err)
	}
	res.Log = append(res.Log, tgNotes...)
	// Ommaviy yuboriş (0.30): xabarlar yozuvlar bilan bir tranzaksiyada, yuboriş yozuvi - keyin.
	type bcast struct {
		rec  *tgBroadcast
		file *tgBcFile
	}
	var bcasts []bcast
	for _, b := range res.Broadcasts {
		msgs, rec, file, err := s.tgBroadcastPlan(ctx, b, "processor "+name)
		if err != nil {
			return nil, fmt.Errorf("processor %q: %w", name, err)
		}
		tgMsgs = append(tgMsgs, msgs...)
		bcasts = append(bcasts, bcast{rec, file})
	}
	if len(tgMsgs) > 0 {
		ob, ok := s.Store.(storage.OutboxStore)
		if !ok {
			return nil, fmt.Errorf("processor %q: baza xabar navbatini qo'llamaydi", name)
		}
		if err := ob.EnsureOutbox(ctx); err != nil {
			return nil, err
		}
	}
	// Şu yerdan keyin sörov uzilsa ham oxirigaça boriladi: aks holda yaratilgan hujjat ötkazilmay, qoralamada qolardi. Fon işi
	// ham şu yergaça (qayta ötkazişni kutayotganda ham) bekor böladi.
	if j != nil {
		err = j.enterWrite(ctx)
	} else {
		err = ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	ctx = context.WithoutCancel(ctx)
	if phone != nil { // baza qulfi uzoq kutilsa suhbat ham, liniya ham yopilmay qolardi
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, phone.limit)
		defer cancel()
	}
	putDatasets := func(store any) (put []string, _ error) { // BI-1: dataset.put
		for _, dp := range res.Datasets {
			ds, ok := s.reg().Datasets[dp.Name]
			if !ok || ds.Source != "script" {
				res.Log = append(res.Log, fmt.Sprintf("dataset.put: Dataset.%s yo'q yoki source: script emas", dp.Name))
				continue
			}
			meta, err := s.refreshDatasetIn(ctx, store, ds, &biInput{Rows: dp.Rows}, "processor "+name)
			if err != nil {
				if once != nil && noReply(err) {
					return nil, fmt.Errorf("dataset.put: %w", err)
				}
				res.Log = append(res.Log, fmt.Sprintf("dataset.put: %v", err))
				continue
			}
			put = append(put, ds.Name)
			res.Log = append(res.Log, fmt.Sprintf("Dataset.%s: %d qator yuklandi", ds.Name, meta.Rows))
		}
		return put, nil
	}
	if len(docs) > 0 {
		if err := s.prepareEvents(ctx); err != nil {
			return nil, err
		}
	}
	user := storage.AuditUser(ctx)
	var put []string // yangilangan nusxalar
	if len(res.Creates) > 0 || len(res.Updates) > 0 || len(docs) > 0 || len(tgMsgs) > 0 || once != nil {
		recs := make([]storage.Record, len(res.Creates))
		for i, c := range res.Creates {
			id, err := scriptRecordID(c.ID)
			if err != nil {
				return nil, err
			}
			recs[i] = storage.Record{Table: postgres.CatalogTable(c.Catalog), ID: id, Fields: c.Fields}
			items = append(items, map[string]any{"catalog": c.Catalog, "id": id})
		}
		ups := make([]storage.Record, len(res.Updates))
		for i, u := range res.Updates {
			ups[i] = storage.Record{Table: postgres.CatalogTable(u.Catalog), ID: u.ID, Fields: u.Fields}
		}
		err := s.inTx(ctx, func(tx storage.Tx) error {
			if err := s.writeAllTx(ctx, tx, recs, ups); err != nil {
				return err
			}
			for i := range docs {
				id, err := createScriptDocument(ctx, tx, docs[i])
				if err != nil {
					return fmt.Errorf("documents.%s.add: %w", docs[i].doc.Name, err)
				}
				docs[i].id = id
				if err := eventInTx(ctx, tx, storage.ObjectEvent{Kind: "document", Object: docs[i].doc.Name, ObjectID: id, Action: "create", User: user, Detail: "processor " + name,
					Scope: s.scopeOf(metadata.PermDocuments, docs[i].doc.Name, docs[i].header)}); err != nil {
					return err
				}
			}
			if len(tgMsgs) > 0 {
				otx, ok := tx.(storage.OutboxTx)
				if !ok {
					return fmt.Errorf("baza xabar navbatini qo'llamaydi")
				}
				if _, err := otx.PutOutbox(ctx, tgMsgs); err != nil {
					return err
				}
			}
			if once != nil { // nusxa ham belgi bilan bitta tranzaksiyada: yo ikkalasi bor, yo işlovçi takrorlanadi
				if put, err = putDatasets(tx); err != nil {
					return err
				}
				return once.commit(ctx, tx, docs)
			}
			if phone != nil {
				phone.wrote = true // şundan oldingi xato aniq yozilmagan, COMMIT niki esa nomaʼlum
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("processor %q: natijani yozishda xato: %w", name, err)
		}
	}
	if once == nil {
		put, _ = putDatasets(s.Store) // xatosi natija matnida
	}
	for _, n := range put {
		s.datasetChanged(n)
	}
	for _, b := range bcasts {
		if err := s.tgBroadcastSave(ctx, b.rec, b.file); err != nil {
			res.Log = append(res.Log, fmt.Sprintf("Telegram: ommaviy yuboriş %s yozuvi saqlanmadi: %v", b.rec.ID, err))
			continue
		}
		res.Log = append(res.Log, fmt.Sprintf("Telegram (%s): ommaviy yuboriş %s - %d ta chat navbatda", b.rec.Bot, b.rec.ID, b.rec.Queued))
	}
	posted, notPosted := 0, 0
	postedDocs := map[string]*metadata.DocumentDef{}
	for _, d := range docs {
		item := map[string]any{"document": d.doc.Name, "id": d.id}
		if d.post {
			pctx, past := withPastCheck(ctx)
			perr := requirePostable(d.doc)
			if perr == nil {
				if d.pending != nil {
					pctx = withPostTx(pctx, d.pending.drop)
				}
				if pctx, _, perr = s.trackEvent(pctx, storage.ObjectEvent{Kind: "document", Object: d.doc.Name, ObjectID: d.id, Action: "post", User: user}); perr == nil {
					_, perr = s.postStoredCtx(pctx, user, d.doc, d.id)
				}
			}
			if perr != nil {
				if d.pending != nil && !noReply(perr) { // hujjat rad etildi; baza javob bermagan bölsa yozuv qoladi va hujjat keyin ötadi
					if err := s.inTx(ctx, func(tx storage.Tx) error { return d.pending.drop(ctx, tx) }); err != nil {
						slog.Warn("işlov hujjatining tiklaş yozuvi öçirilmadi", "object", d.doc.Name, "id", d.id, "err", err)
					}
				}
				item["posted"], item["post_error"] = false, s.causeText(ctx, perr)
				notPosted++
			} else {
				item["posted"] = true
				if warns := s.pastWarnings(ctx, *past); len(warns) > 0 {
					item["warnings"] = warns
				}
				posted++
				postedDocs[d.doc.Name] = d.doc
			}
		}
		items = append(items, item)
	}
	// B72: ro'yxatlar yangilansin va notify(...) yuborilsin - faqat muvaffaqiyatli yozuvdan keyin.
	changed := map[string]bool{}
	for _, c := range res.Creates {
		changed[c.Catalog] = true
	}
	for _, u := range res.Updates {
		changed[u.Catalog] = true
	}
	for _, c := range slices.Sorted(maps.Keys(changed)) {
		s.publishChange("catalog", c, "", "processor", "")
	}
	docNames := map[string]bool{}
	for _, d := range docs {
		docNames[d.doc.Name] = true
	}
	for _, n := range slices.Sorted(maps.Keys(docNames)) {
		s.publishChange("document", n, "", "processor", "")
	}
	for _, n := range slices.Sorted(maps.Keys(postedDocs)) {
		s.publishPosting(postedDocs[n], "")
	}
	s.publishNotifications(res.Notifications, storage.AuditUser(ctx))
	if len(tgMsgs) > 0 {
		s.StartOutbox(s.tgRoot())
		s.wakeOutbox()
	}
	log := res.Log
	if log == nil {
		log = []string{}
	}
	return map[string]any{"log": log, "messages": res.Messages, "created": len(items), "updated": len(res.Updates), "posted": posted, "not_posted": notPosted, "items": items, "open": openLinksJSON(res.Open)}, nil
}

// scriptDoc — skript buferidagi hujjat, yozishga tayyor (qiymatlar FieldDef turlariga keltirilgan).
type scriptDoc struct {
	doc      *metadata.DocumentDef
	id       string
	header   map[string]any
	sections map[string][]map[string]any
	post     bool
	pending  *unpostedDoc // bir martalik işlov (oneTimeRun): ötkaziş uzilsa hujjat şu yozuvdan tiklanadi
}

// coerceScriptDocuments — `documents.X.add` buferini qo'lda saqlash bilan bir xil tekshiruvdan o'tkazadi
// (HTTP servis va ishlov uchun umumiy). Tranzaksiyadan OLDIN: xato bo'lsa hech narsa yozilmaydi.
func (s *Server) coerceScriptDocuments(list []businesslogic.DocumentCreate) ([]scriptDoc, error) {
	out := make([]scriptDoc, len(list))
	for i, dc := range list {
		doc, ok := s.reg().Document(dc.Document)
		if !ok {
			return nil, fmt.Errorf("documents.%s.add: sxemada bunday hujjat yo'q", dc.Document)
		}
		h, err := coerceDocumentHeader(doc, jsonNumbersForCoerce(dc.Header).(map[string]any))
		if err != nil {
			return nil, fmt.Errorf("documents.%s.add: %w", dc.Document, err)
		}
		raw := map[string][]map[string]any{}
		for sec, v := range dc.Sections {
			list, ok := v.([]any)
			if !ok {
				return nil, fmt.Errorf("documents.%s.add: sections.%s massiv bo'lishi kerak", dc.Document, sec)
			}
			rows := make([]map[string]any, len(list))
			for j, e := range list {
				m, ok := jsonNumbersForCoerce(e).(map[string]any)
				if !ok {
					return nil, fmt.Errorf("documents.%s.add: sections.%s[%d] map bo'lishi kerak", dc.Document, sec, j)
				}
				rows[j] = m
			}
			raw[sec] = rows
		}
		secs, err := coerceDocumentSections(doc, raw)
		if err != nil {
			return nil, fmt.Errorf("documents.%s.add: %w", dc.Document, err)
		}
		out[i] = scriptDoc{doc: doc, id: dc.ID, header: h, sections: secs, post: dc.Post}
	}
	return out, nil
}

// createScriptDocument — skript bergan id bilan (bo'lmasa yangi) hujjat yaratadi.
func createScriptDocument(ctx context.Context, tx storage.Tx, d scriptDoc) (string, error) {
	if d.id == "" {
		return document.CreateTx(ctx, tx, d.doc, d.header, d.sections)
	}
	return document.CreateTxWithID(ctx, tx, d.doc, d.id, d.header, d.sections)
}

// scriptRecordID — skript add() da bergan id (bo'lmasa yangi UUIDv7).
func scriptRecordID(id string) (string, error) {
	if id != "" {
		return id, nil
	}
	u, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// insertAll — yozuvlarni bitta tranzaksiyada qo'shadi (jadval bo'yicha guruhlab BulkInsert).
func (s *Server) insertAll(r *http.Request, recs []storage.Record) error {
	return s.insertAllCtx(r.Context(), recs)
}

func (s *Server) insertAllCtx(ctx context.Context, recs []storage.Record) error {
	return s.writeAllCtx(ctx, recs, nil)
}

// writeAllCtx - yangi yozuvlar (BulkInsert) va mavjud yozuvlarning qisman o'zgarishi (Update, versiya
// tekshiruvisiz; yo'q id - xato) BITTA tranzaksiyada.
func (s *Server) writeAllCtx(ctx context.Context, recs, updates []storage.Record) error {
	tx, err := s.Store.BeginTx(ctx)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()
	if err := s.writeAllTx(ctx, tx, recs, updates); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	committed = true
	return nil
}

// writeAllTx - yozuvlar (jadval bo'yicha BulkInsert, berilgan tartibda) va yangilashlar - berilgan tranzaksiyada.
// Tranzaksiyaning birinçi yozuvi bölişi kerak: guruhlar daraxtining qulfi boşqa qulflardan oldin olinadi (treeMoves).
func (s *Server) writeAllTx(ctx context.Context, tx storage.Tx, recs, updates []storage.Record) error {
	byTable := map[string][]storage.Record{}
	var order []string
	for _, rec := range recs {
		if _, ok := byTable[rec.Table]; !ok {
			order = append(order, rec.Table)
		}
		byTable[rec.Table] = append(byTable[rec.Table], rec)
	}
	trees := map[string]*metadata.CatalogDef{}
	for _, c := range s.reg().Catalogs {
		if c.Hierarchical {
			trees[postgres.CatalogTable(c.Name)] = c
		}
	}
	moves := treeMoves{}
	for _, u := range updates { // yangi element aylana bermaydi: unga hali heç kim havola qilmagan
		if c := trees[u.Table]; c != nil {
			moves.add(c, u.ID, u.Fields)
		}
	}
	return moves.write(ctx, tx, func() error {
		for _, t := range order {
			if err := tx.BulkInsert(ctx, t, byTable[t]); err != nil {
				return err
			}
		}
		for _, u := range updates {
			if err := tx.Update(ctx, u.Table, u.ID, u.Fields, -1); err != nil {
				return fmt.Errorf("%s %s: %w", u.Table, u.ID, err)
			}
		}
		return nil
	})
}

// processorsJSON — /metadata uchun.
func (s *Server) processorsJSON() []map[string]any {
	out := make([]map[string]any, 0, len(s.reg().Processors))
	for _, n := range slices.Sorted(maps.Keys(s.reg().Processors)) {
		p := s.reg().Processors[n]
		if s.reg().BotOfHandler(p.Name) != nil {
			continue // Telegram boti ishlovçisi: menyuda emas, qöl bilan işga tuşirilmaydi (0.35.1)
		}
		if s.reg().PhoneLineOf(p.Name) != nil {
			continue // telefon suhbati işlovi (O148)
		}
		pm := map[string]any{"name": p.Name, "synonyms": synJSON(p.Synonyms), "fields": fieldsJSON(p.Params), "background": p.Background}
		if len(p.Result) > 0 {
			pm["result"] = fieldsJSON(p.Result) // 2026-12-08: natija jadvali ustunlari
		}
		out = append(out, pm)
	}
	return out
}

// openLinksJSON - `open_list / open_report / open_form` (2026-12-18): işlov tugagaç foydalanuvçida oçiladigan sahifalar.
func openLinksJSON(list []businesslogic.OpenLink) []string {
	out := make([]string, 0, len(list))
	for _, l := range list {
		out = append(out, l.Href)
	}
	return out
}
