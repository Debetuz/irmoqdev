package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/internal/onec"
	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// BI-1 (0.30, docs/bi.md): dataset nusxasi. Manba (1C OData, http manzil, Excel/CSV fayl, işlov skripti) -> e'lon
// qilingan ustunlar böyiça tekşirilgan qatorlar -> `bi_<nom>` jadvali (eski nusxa bitta tranzaksiyada almaşadi).
// Biror qator xato bo'lsa nusxa almaşmaydi (eski qoladi), xato holatda saqlanadi.
//
//	POST /api/v1/bi/datasets/{name}/refresh   {file: {name, data}} (Excel/CSV uçun)   - faqat admin
//
// Holat irmoq_settings `bi_snapshot/<nom>`: yuklangan vaqt, qatorlar soni, davomiylik, ustunlar imzosi (ustunlar
// özgarsa - "yangilang"), oxirgi xato.

const (
	settingBISnapshot = "bi_snapshot/"
	biMaxRows         = 500000
	biMaxCells        = 10_000_000 // Excel/CSV manbasidagi qator x ustun
	biRefreshTimeout  = 10 * time.Minute
)

var errNoSnapshot = errors.New("dataset nusxasi yo'q")

type biSnapshotMeta struct {
	LoadedAt  time.Time  `json:"loaded_at"`
	Rows      int        `json:"rows"`
	Ms        int64      `json:"ms"`
	Sig       string     `json:"sig"`
	By        string     `json:"by,omitempty"`
	Unmatched int        `json:"unmatched,omitempty"` // lookup: onec - IRMOQ'da topilmagan 1C havolalari
	Error     string     `json:"error,omitempty"`
	ErrorAt   *time.Time `json:"error_at,omitempty"`
	Stale     bool       `json:"stale,omitempty"` // ustunlar özgargan - yangilaş kerak (javobda hisoblanadi)
}

// datasetSig — ustunlar imzosi (nom, tur, aniqlik): özgarsa eski jadval yaroqsiz.
func datasetSig(ds *metadata.DatasetDef) string {
	h := sha256.New()
	for _, f := range ds.Fields() {
		fmt.Fprintf(h, "%s|%s|%d|%d|%d\n", f.Name, f.Type, f.Length, f.Precision, f.Scale)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func (s *Server) biMeta(ctx context.Context, ds *metadata.DatasetDef) (*biSnapshotMeta, error) {
	return biMetaIn(ctx, s.Store, ds)
}

func biMetaIn(ctx context.Context, store any, ds *metadata.DatasetDef) (*biSnapshotMeta, error) {
	ss, ok := store.(storage.SettingsStore)
	if !ok {
		return nil, nil
	}
	v, found, err := ss.Setting(ctx, settingBISnapshot+ds.Name)
	if err != nil || !found || v == "" {
		return nil, err
	}
	var m biSnapshotMeta
	if err := json.Unmarshal([]byte(v), &m); err != nil {
		return nil, err
	}
	m.Stale = !m.LoadedAt.IsZero() && m.Sig != datasetSig(ds)
	return &m, nil
}

func biSaveMeta(ctx context.Context, store any, name string, m *biSnapshotMeta) error {
	ss, ok := store.(storage.SettingsStore)
	if !ok {
		return fmt.Errorf("baza sozlamalarni qo'llamaydi")
	}
	m.Stale = false
	raw, _ := json.Marshal(m)
	return ss.SetSetting(ctx, settingBISnapshot+name, string(raw))
}

// ensureSnapshot — nusxa dataset'da maʼlumot yuklangan va ustunlar mos.
func (s *Server) ensureSnapshot(ctx context.Context, ds *metadata.DatasetDef) error {
	if !ds.Snapshot() {
		return nil
	}
	m, err := s.biMeta(ctx, ds)
	if err != nil {
		return err
	}
	switch {
	case m == nil || m.LoadedAt.IsZero():
		return fmt.Errorf("%w: Dataset.%s hali yuklanmagan - \"Обновить\" (yoki manba: Excel fayl, işlov)", errNoSnapshot, ds.Name)
	case m.Stale:
		return fmt.Errorf("%w: Dataset.%s ustunlari özgardi - nusxani yangilang", errNoSnapshot, ds.Name)
	}
	return nil
}

// biInput — yangilaşning kirişi: Excel/CSV fayl yoki skript qatorlari.
type biInput struct {
	FileName string
	File     []byte
	Rows     []map[string]any
}

type biRefreshState struct {
	mu      sync.Mutex
	running map[string]bool
}

var biRefreshing = &biRefreshState{running: map[string]bool{}}

var errBIBusy = errors.New("dataset hozir yangilanmoqda")

// refreshDataset — nusxani yangilaş (bir dataset bir vaqtda bitta).
func (s *Server) refreshDataset(ctx context.Context, ds *metadata.DatasetDef, in *biInput, by string) (*biSnapshotMeta, error) {
	meta, err := s.refreshDatasetIn(ctx, s.Store, ds, in, by)
	if err == nil {
		s.datasetChanged(ds.Name)
	}
	return meta, err
}

func (s *Server) datasetChanged(name string) { s.publishChange("dataset", name, "", "refresh", "") }

// refreshDatasetIn - store: ombor yoki oçiq tranzaksiya. Tranzaksiyada uning özi yozgan elementlar ham körinadi va nusxa u bilan
// birga saqlanadi; datasetChanged ni Commit'dan keyin çaqiruvçi yuboradi.
func (s *Server) refreshDatasetIn(ctx context.Context, store any, ds *metadata.DatasetDef, in *biInput, by string) (*biSnapshotMeta, error) {
	key := fmt.Sprintf("%p/%s", s, ds.Name)
	biRefreshing.mu.Lock()
	if biRefreshing.running[key] {
		biRefreshing.mu.Unlock()
		return nil, fmt.Errorf("%w: Dataset.%s", errBIBusy, ds.Name)
	}
	biRefreshing.running[key] = true
	biRefreshing.mu.Unlock()
	defer func() {
		biRefreshing.mu.Lock()
		delete(biRefreshing.running, key)
		biRefreshing.mu.Unlock()
	}()

	start := time.Now()
	prev, prevErr := biMetaIn(ctx, store, ds)
	meta := &biSnapshotMeta{}
	fail := func(err error) (*biSnapshotMeta, error) {
		if prevErr != nil { // masalan bekor bölgan: bilmasdan yozilsa "yuklangan" belgisi öçardi, qatorlar esa joyida
			prev, prevErr = biMetaIn(context.WithoutCancel(ctx), store, ds)
		}
		if prevErr != nil {
			log.Printf("dataset %s: nusxa maʼlumotini öqib bölmadi, xato yozilmadi (%v): %v", ds.Name, err, prevErr)
			return nil, err
		}
		if prev != nil {
			*meta = *prev
		}
		now := s.now().UTC()
		meta.Error, meta.ErrorAt = err.Error(), &now
		_ = biSaveMeta(context.WithoutCancel(ctx), store, ds.Name, meta)
		return nil, err
	}
	raw, err := s.loadDatasetRows(ctx, ds, in)
	if err != nil {
		return fail(err)
	}
	if len(raw) > biMaxRows {
		return fail(fmt.Errorf("Dataset.%s: %d qatordan ko'p", ds.Name, biMaxRows))
	}
	rows, unmatched, err := s.convertDatasetRows(ctx, store, ds, raw)
	if err != nil {
		return fail(err)
	}
	snap, ok := store.(storage.SnapshotStore)
	if !ok {
		return fail(fmt.Errorf("baza nusxa jadvallarini qo'llamaydi"))
	}
	if err := snap.ReplaceSnapshot(ctx, postgres.DatasetTable(ds.Name), ds.Fields(), rows); err != nil {
		return fail(err)
	}
	*meta = biSnapshotMeta{LoadedAt: s.now().UTC(), Rows: len(rows), Ms: time.Since(start).Milliseconds(), Sig: datasetSig(ds), By: by, Unmatched: unmatched}
	if err := biSaveMeta(context.WithoutCancel(ctx), store, ds.Name, meta); err != nil { // qatorlar yozildi: maʼlumoti ham yozilsin
		return nil, err
	}
	return meta, nil
}

// loadDatasetRows — manbadan xom qatorlar (ustun nomi: manbadagi nom `from`).
func (s *Server) loadDatasetRows(ctx context.Context, ds *metadata.DatasetDef, in *biInput) ([]map[string]any, error) {
	switch ds.Source {
	case "onec":
		cl, err := s.oneCClient(ctx, ds.OneC.Source)
		if err != nil {
			return nil, err
		}
		var sel []string
		seen := map[string]bool{}
		for _, c := range ds.Columns {
			top := strings.SplitN(c.From, "/", 2)[0]
			if !seen[top] {
				seen[top] = true
				sel = append(sel, top)
			}
		}
		return cl.List(ctx, ds.OneC.Object, onec.ListOptions{Filter: ds.OneC.Filter, Select: strings.Join(sel, ","), OrderBy: ds.OneC.OrderBy, All: true, MaxRows: biMaxRows})
	case "http":
		status, body, err := endpointCaller{s: s, ctx: ctx}.Call(ds.HTTP.Endpoint, http.MethodGet, ds.HTTP.Path, "", nil)
		if err != nil {
			return nil, err
		}
		if status < 200 || status > 299 {
			return nil, fmt.Errorf("%s: javob %d", ds.HTTP.Endpoint, status)
		}
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.UseNumber()
		var doc any
		if err := dec.Decode(&doc); err != nil {
			return nil, fmt.Errorf("%s: JSON emas: %w", ds.HTTP.Endpoint, err)
		}
		if ds.HTTP.Rows != "" {
			doc = jsonPath(doc, ds.HTTP.Rows)
		}
		arr, ok := doc.([]any)
		if !ok {
			return nil, fmt.Errorf("%s: %q yölida qatorlar massivi yo'q", ds.HTTP.Endpoint, ds.HTTP.Rows)
		}
		out := make([]map[string]any, 0, len(arr))
		for i, it := range arr {
			m, ok := it.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("%s: %d-qator obyekt emas", ds.HTTP.Endpoint, i+1)
			}
			out = append(out, m)
		}
		return out, nil
	case "excel":
		if in == nil || len(in.File) == 0 {
			return nil, fmt.Errorf("Dataset.%s: Excel yoki CSV fayl yuboring", ds.Name)
		}
		return excelRows(ds, in.FileName, in.File)
	case "script":
		if in == nil || in.Rows == nil {
			return nil, fmt.Errorf("Dataset.%s işlov skriptidan to'ldiriladi: dataset.put(%q, qatorlar)", ds.Name, ds.Name)
		}
		return in.Rows, nil
	}
	return nil, fmt.Errorf("Dataset.%s: source %q nusxa emas", ds.Name, ds.Source)
}

// jsonPath — "data.items" yöli (nuqta bilan); 1C xossasi "a/b" ham.
func jsonPath(v any, path string) any {
	for _, p := range strings.FieldsFunc(path, func(r rune) bool { return r == '.' || r == '/' }) {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[p]
	}
	return v
}

// excelRows — birinçi qator sarlavha; ustun from / nomi / sinonimi böyiça topiladi (katta-kiçik harf farqlanmaydi).
func excelRows(ds *metadata.DatasetDef, name string, data []byte) ([]map[string]any, error) {
	var grid [][]string
	var err error
	if strings.HasSuffix(strings.ToLower(name), ".csv") || !bytes.HasPrefix(data, []byte("PK")) {
		grid, err = xlsx.ReadCSVLimit(data, biMaxRows+1, biMaxCells)
	} else {
		grid, err = xlsx.ReadLimit(data, biMaxRows+1, biMaxCells)
	}
	if err != nil {
		return nil, err
	}
	if len(grid) == 0 {
		return nil, fmt.Errorf("fayl bo'ş")
	}
	norm := func(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
	head := map[string]int{}
	for i, h := range grid[0] {
		head[norm(h)] = i
	}
	idx := map[string]int{}
	var missing []string
	for _, c := range ds.Columns {
		f, _ := ds.Field(c.Field)
		cands := []string{c.From, c.Field}
		for _, syn := range f.Synonyms {
			cands = append(cands, syn)
		}
		found := false
		for _, cand := range cands {
			if j, ok := head[norm(cand)]; ok && cand != "" {
				idx[c.From], found = j, true
				break
			}
		}
		if !found {
			missing = append(missing, c.From)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("faylda sarlavha topilmadi: %s", strings.Join(missing, ", "))
	}
	var out []map[string]any
	for _, row := range grid[1:] {
		empty := true
		m := map[string]any{}
		for from, j := range idx {
			v := ""
			if j < len(row) {
				v = strings.TrimSpace(row[j])
			}
			if v != "" {
				empty = false
			}
			m[from] = v
		}
		if !empty {
			out = append(out, m)
		}
	}
	return out, nil
}

var guidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

const emptyGUID = "00000000-0000-0000-0000-000000000000"

// convertDatasetRows — xom qiymatlar e'lon qilingan turlarga (decimal aniq, sana "devor soati"); lookup: onec.
func (s *Server) convertDatasetRows(ctx context.Context, store any, ds *metadata.DatasetDef, raw []map[string]any) ([]map[string]any, int, error) {
	lookups := map[string]map[string]string{}
	for _, c := range ds.Columns {
		if !c.Lookup {
			continue
		}
		f, _ := ds.Field(c.Field)
		cat := s.reg().Catalogs[strings.TrimPrefix(f.RefTarget, "Catalog.")]
		if cat == nil || cat.OneC == nil {
			return nil, 0, fmt.Errorf("Dataset.%s: %s da onec: kaliti yo'q", ds.Name, f.RefTarget)
		}
		rd, ok := store.(interface {
			Find(context.Context, storage.Query) ([]storage.Record, error)
		})
		if !ok {
			return nil, 0, fmt.Errorf("Dataset.%s: %s elementlari öqilmadi: %T", ds.Name, f.RefTarget, store)
		}
		recs, err := rd.Find(ctx, storage.Query{Table: postgres.CatalogTable(cat.Name)})
		if err != nil {
			return nil, 0, err
		}
		m := map[string]string{}
		for _, r := range recs {
			if k, ok := r.Fields[cat.OneC.Key].(string); ok && k != "" {
				m[strings.ToLower(k)] = r.ID
			}
		}
		lookups[c.Field] = m
	}
	var errs []string
	unmatched := 0
	out := make([]map[string]any, 0, len(raw))
	for i, r := range raw {
		row := map[string]any{}
		for _, c := range ds.Columns {
			f, _ := ds.Field(c.Field)
			v := r[c.From]
			if strings.ContainsAny(c.From, "./") {
				v = jsonPath(map[string]any(r), c.From)
			}
			cv, err := biValue(f, v)
			if err == nil && c.Lookup && cv != nil {
				id, ok := lookups[c.Field][strings.ToLower(cv.(string))]
				if ok {
					cv = id
				} else {
					cv = nil
					unmatched++
				}
			}
			if err != nil {
				if len(errs) < 10 {
					errs = append(errs, fmt.Sprintf("%d-qator, %s: %v", i+1, c.Field, err))
				}
				continue
			}
			row[c.Field] = cv
		}
		out = append(out, row)
	}
	if len(errs) > 0 {
		return nil, 0, fmt.Errorf("Dataset.%s: qiymatlar mos emas: %s", ds.Name, strings.Join(errs, "; "))
	}
	return out, unmatched, nil
}

func biText(v any) (string, bool) {
	switch x := v.(type) {
	case nil:
		return "", false
	case string:
		return strings.TrimSpace(x), strings.TrimSpace(x) != ""
	case json.Number:
		return x.String(), true
	case bool:
		return strconv.FormatBool(x), true
	case int64:
		return strconv.FormatInt(x, 10), true
	case int:
		return strconv.Itoa(x), true
	case time.Time:
		return x.UTC().Format(time.RFC3339Nano), true
	case decimal.Decimal:
		return x.String(), true
	case float64:
		return "", false // float pul uçun ishlatilmaydi (manba matn yoki json.Number berishi kerak)
	}
	return fmt.Sprint(v), true
}

var biTimeLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02", "02.01.2006 15:04:05", "02.01.2006 15:04", "02.01.2006"}

// biValue — bitta qiymat. Bo'ş qiymat - NULL.
func biValue(f metadata.FieldDef, v any) (any, error) {
	if _, isFloat := v.(float64); isFloat {
		return nil, fmt.Errorf("son float bo'lib keldi - matn kerak")
	}
	s, ok := biText(v)
	if !ok {
		return nil, nil
	}
	switch f.Type {
	case metadata.TypeDecimal:
		d, err := decimal.NewFromString(strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), ",", "."))
		if err != nil {
			return nil, fmt.Errorf("%q son emas", s)
		}
		r := d.Round(int32(f.Scale))
		if f.Precision > 0 && len(r.Abs().Truncate(0).String()) > f.Precision-f.Scale {
			return nil, fmt.Errorf("%s decimal(%d,%d) ga sig'maydi", s, f.Precision, f.Scale)
		}
		return r.StringFixed(int32(f.Scale)), nil
	case metadata.TypeInt64:
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%q butun son emas", s)
		}
		return n, nil
	case metadata.TypeBool:
		switch strings.ToLower(s) {
		case "true", "1", "да", "ha", "yes":
			return true, nil
		case "false", "0", "нет", "yo'q", "no":
			return false, nil
		}
		return nil, fmt.Errorf("%q mantiqiy qiymat emas", s)
	case metadata.TypeTimestamp:
		if strings.HasPrefix(s, "0001-01-01") {
			return nil, nil // 1C bo'ş sanasi
		}
		for _, l := range biTimeLayouts {
			if t, err := time.Parse(l, s); err == nil {
				return t.UTC(), nil
			}
		}
		return nil, fmt.Errorf("%q sana emas", s)
	case metadata.TypeUUID, metadata.TypeRef:
		if s == emptyGUID {
			return nil, nil
		}
		if !guidRe.MatchString(s) {
			return nil, fmt.Errorf("%q GUID emas", s)
		}
		return strings.ToLower(s), nil
	case metadata.TypeEnum:
		for _, x := range f.Values {
			if x == s {
				return s, nil
			}
		}
		return nil, fmt.Errorf("%q ruxsat etilgan qiymat emas (%s)", s, strings.Join(f.Values, ", "))
	}
	if f.Length > 0 && utf8.RuneCountInString(s) > f.Length {
		return nil, fmt.Errorf("matn %d belgidan uzun", f.Length)
	}
	return s, nil
}

// ---- API ----

func (s *Server) handleBIRefresh(w http.ResponseWriter, r *http.Request) {
	ds, err := s.lookupDataset(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	if !ds.Snapshot() {
		writeError(w, fmt.Errorf("Dataset.%s jonli (source: query) - yangilaş kerak emas", ds.Name))
		return
	}
	if ds.Source == "script" {
		writeError(w, fmt.Errorf("Dataset.%s işlov skriptidan to'ldiriladi (dataset.put)", ds.Name))
		return
	}
	var body struct {
		File *struct {
			Name string `json:"name"`
			Data string `json:"data"`
		} `json:"file"`
	}
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, err)
			return
		}
	}
	in := &biInput{}
	if body.File != nil {
		data, err := base64.StdEncoding.DecodeString(body.File.Data)
		if err != nil {
			writeError(w, fmt.Errorf("fayl base64 emas"))
			return
		}
		if len(data) > 50<<20 {
			writeError(w, fmt.Errorf("fayl 50 MB dan katta"))
			return
		}
		in.FileName, in.File = body.File.Name, data
	}
	jctx, end, err := s.jobs().begin(context.WithoutCancel(r.Context()), "dataset:"+ds.Name) // yopilişda kutiladi (shutdown.go)
	if errors.Is(err, errJobRunning) {
		err = fmt.Errorf("%w: Dataset.%s", errBIBusy, ds.Name)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	defer end()
	ctx, cancel := context.WithTimeout(jctx, biRefreshTimeout)
	defer cancel()
	meta, err := s.refreshDataset(ctx, ds, in, principalName(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, meta)
}

// tickDatasets — reglament böyiça yangilanadigan dataset'lar (refresh: cron), reglament ishlari bilan bir tickda.
func (s *Server) tickDatasets(ctx context.Context, now time.Time, wg *sync.WaitGroup) {
	minute := now.Format("2006-01-02T15:04")
	for _, ds := range s.reg().Datasets {
		if ds.Cron == nil || !ds.Cron.Match(now) {
			continue
		}
		if last, _ := s.jobSetting(ctx, "bi_last:"+ds.Name); last == minute {
			continue
		}
		if ctx.Err() != nil { // yopiliş boşlandi (tickJobs dagi kabi)
			return
		}
		jctx, end, berr := s.jobs().begin(context.WithoutCancel(ctx), "dataset:"+ds.Name) // yopilişda kutiladi (shutdown.go)
		if errors.Is(berr, errJobsStopping) {
			return
		}
		if err := s.setJobSetting(context.WithoutCancel(ctx), "bi_last:"+ds.Name, minute); err != nil {
			log.Printf("dataset %s: %v", ds.Name, err)
			if berr == nil {
				end()
			}
			continue
		}
		if berr != nil {
			log.Printf("dataset %s: %v", ds.Name, berr)
			continue
		}
		wg.Add(1)
		go func(ds *metadata.DatasetDef) {
			defer wg.Done()
			defer end()
			c, cancel := context.WithTimeout(jctx, biRefreshTimeout)
			defer cancel()
			m, err := func() (m *biSnapshotMeta, err error) {
				defer recoverJob("dataset "+ds.Name, &err)
				return s.refreshDataset(c, ds, nil, "schedule")
			}()
			if err != nil {
				log.Printf("dataset %s: yangilaş xatosi: %v", ds.Name, err)
			} else {
				log.Printf("dataset %s: yangilandi (%d qator, %d ms)", ds.Name, m.Rows, m.Ms)
			}
		}(ds)
	}
}
