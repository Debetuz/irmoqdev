package api

// SI yordamchi (B33, 2026-12-01; OneBase "ИИ-помощник" namunasi): baza ichidagi chat jonli ma'lumot
// bo'yicha javob beradi.
//
//	GET  /api/v1/ai/settings        sozlama (kalit hech qachon qaytarilmaydi) - admin
//	PUT  /api/v1/ai/settings        {enabled, protocol, base_url, model, api_key?, clear_key?} - admin
//	POST /api/v1/ai/settings/test   saqlangan sozlama bilan sinov so'rovi - admin
//	POST /api/v1/ai/chat            {messages: [{role, text}], lang} - `system: [ai]` ruxsati
//
// Xavfsizlik qoidalari:
//   - Standart holda SI O'CHIQ: admin yoqmaguncha va kalit (yoki lokal model manzili) bermaguncha hech qanday
//     ma'lumot tashqi xizmatga ketmaydi. Yoqilganda savol matni va model so'ragan so'rov natijalari
//     sozlangan provayderga yuboriladi.
//   - Model bazani FAQAT O'QIYDI: yagona yo'l - so'rov tili (query.Prepare + faqat o'qiydigan RunQuery).
//   - Har so'rov manbasining o'qish ruxsati foydalanuvchi rollari bo'yicha tekshiriladi (so'rov konsolidan
//     farqli: u `query` ruxsati bilan hamma narsani o'qiydi). Qator cheklovi (RLS) yoki yashirin maydoni bor
//     foydalanuvchiga ma'lumot asboblari UMUMAN berilmaydi (so'rov tili ularni aylanib o'tardi) - fail-closed.
//   - Sozlama `irmoq_settings` da (sxemaga, konfiguratsiya eksportiga va versiyalar tarixiga kirmaydi);
//     kalit API orqali qaytarilmaydi. "${env:NOM}" - kalitni muhit o'zgaruvchisidan olish.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/internal/llm"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
)

const (
	settingAIConfig = "ai_config"

	aiChatTimeout    = 5 * time.Minute
	aiMaxMessages    = 40
	aiMaxMessageLen  = 8000
	aiMaxTotalLen    = 60000
	aiQueryMaxRows   = 200   // bitta so'rov natijasidan modelga beriladigan eng ko'p qator
	aiToolOutputMax  = 40000 // asbob natijasining eng uzun matni (belgi)
	aiDescribeMaxSrc = 12    // describe_data bitta chaqiruvda nechta manba ustunlarini beradi
)

var (
	// errAIDisabled - SI sozlanmagan yoki o'chirilgan (409).
	errAIDisabled = errors.New("SI yordamchi yoqilmagan")
	// errAIProvider - provayder xatosi (502): kalit, chegara, tarmoq.
	errAIProvider = errors.New("SI xizmati xatosi")
)

// aiClientFactory - testlar soxta mijoz qo'yishi uchun (standart: llm.New).
type aiClientFactory func(llm.Config) (llm.Client, error)

func (s *Server) aiConfig(ctx context.Context) (llm.Config, error) {
	var cfg llm.Config
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		return cfg, nil
	}
	raw, found, err := ss.Setting(ctx, settingAIConfig)
	if err != nil || !found || raw == "" {
		return cfg, err
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return llm.Config{}, fmt.Errorf("SI sozlamasi noto'g'ri saqlangan: %w", err)
	}
	return cfg, nil
}

// aiEnabled - SI yoqilgan va ishlatishga tayyor (UI tugmani shunga qarab ko'rsatadi).
func (s *Server) aiEnabled(ctx context.Context) bool {
	cfg, err := s.aiConfig(ctx)
	return err == nil && cfg.Enabled && cfg.Validate() == nil
}

func aiSettingsJSON(cfg llm.Config) map[string]any {
	return map[string]any{
		"enabled": cfg.Enabled, "protocol": cfg.Protocol, "base_url": cfg.BaseURL, "model": cfg.Model,
		"has_key":       cfg.APIKey != "",
		"key_from_env":  strings.HasPrefix(cfg.APIKey, "${env:"),
		"default_model": llm.DefaultAnthropicModel,
	}
}

func (s *Server) handleAISettingsGet(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.aiConfig(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	out := aiSettingsJSON(cfg)
	_, out["supported"] = s.Store.(storage.SettingsStore)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAISettingsPut(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		writeError(w, fmt.Errorf("baza sozlamalarni saqlamaydi"))
		return
	}
	var req struct {
		Enabled  bool    `json:"enabled"`
		Protocol string  `json:"protocol"`
		BaseURL  string  `json:"base_url"`
		Model    string  `json:"model"`
		APIKey   *string `json:"api_key"`
		ClearKey bool    `json:"clear_key"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	cur, err := s.aiConfig(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	cfg := llm.Config{Enabled: req.Enabled, Protocol: strings.TrimSpace(req.Protocol), BaseURL: strings.TrimSpace(req.BaseURL),
		Model: strings.TrimSpace(req.Model), APIKey: cur.APIKey}
	switch {
	case req.ClearKey:
		cfg.APIKey = ""
	case req.APIKey != nil && strings.TrimSpace(*req.APIKey) != "":
		cfg.APIKey = strings.TrimSpace(*req.APIKey)
	}
	if err := cfg.Validate(); err != nil {
		writeError(w, err)
		return
	}
	if cfg.Enabled && (cfg.Protocol == llm.ProtocolAnthropic || cfg.Protocol == llm.ProtocolGemini) && cfg.ResolvedKey() == "" {
		writeError(w, fmt.Errorf("%s protokoli uchun API kaliti kerak", cfg.Protocol))
		return
	}
	raw, _ := json.Marshal(cfg)
	if err := ss.SetSetting(r.Context(), settingAIConfig, string(raw)); err != nil {
		writeError(w, err)
		return
	}
	slog.Info("ai settings changed", "user", principalName(r), "enabled", cfg.Enabled, "protocol", cfg.Protocol, "model", cfg.Model)
	writeJSON(w, http.StatusOK, aiSettingsJSON(cfg))
}

func (s *Server) aiClient(cfg llm.Config) (llm.Client, error) {
	if s.AIClient != nil {
		return s.AIClient(cfg)
	}
	return llm.New(cfg)
}

// POST /api/v1/ai/settings/test - saqlangan sozlama bilan qisqa sinov so'rovi (asbobsiz, baza ma'lumotisiz).
func (s *Server) handleAISettingsTest(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.aiConfig(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	if cfg.Validate() != nil {
		writeError(w, fmt.Errorf("%w: avval sozlamani saqlang", errAIDisabled))
		return
	}
	client, err := s.aiClient(cfg)
	if err != nil {
		writeError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	res, err := client.Run(ctx, llm.Request{System: "Reply with the single word: OK", Messages: []llm.Message{{Role: "user", Text: "ping"}}, MaxSteps: 1})
	if err != nil {
		writeError(w, aiProviderError(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "text": res.Text, "model": cfg.Model})
}

func aiProviderError(err error) error {
	var le *llm.Error
	if errors.As(err, &le) {
		return fmt.Errorf("%w: %s", errAIProvider, le.Message)
	}
	return fmt.Errorf("%w: %v", errAIProvider, err)
}

type aiChatRequest struct {
	Messages []llm.Message `json:"messages"`
	Lang     string        `json:"lang"`
}

type aiStepJSON struct {
	Tool    string          `json:"tool"`
	Input   json.RawMessage `json:"input"`
	Summary string          `json:"summary,omitempty"`
	Error   string          `json:"error,omitempty"`
}

func (s *Server) handleAIChat(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.aiConfig(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	if !cfg.Enabled || cfg.Validate() != nil {
		writeError(w, errAIDisabled)
		return
	}
	var req aiChatRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := validateAIMessages(req.Messages); err != nil {
		writeError(w, err)
		return
	}
	out, err := s.aiRunChat(r.Context(), cfg, principalOf(r), req.Lang, req.Messages)
	if err != nil {
		slog.Warn("ai chat failed", "user", principalName(r), "err", err)
		writeError(w, err)
		return
	}
	res, a, dataAllowed := out.res, out.session, out.dataAllowed
	steps := make([]aiStepJSON, len(res.Steps))
	for i, st := range res.Steps {
		steps[i] = aiStepJSON{Tool: st.Tool, Input: st.Input, Error: st.Error, Summary: aiStepSummary(st)}
	}
	slog.Info("ai chat", "user", principalName(r), "steps", len(res.Steps), "input_tokens", res.InputTokens, "output_tokens", res.OutputTokens)
	actions := make([]map[string]any, 0, len(a.actions))
	for _, act := range a.actions {
		actions = append(actions, aiActionJSON(act))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"text": res.Text, "steps": steps, "truncated": res.Truncated, "data_access": dataAllowed, "actions": actions,
		"usage": map[string]any{"input_tokens": res.InputTokens, "output_tokens": res.OutputTokens},
	})
}

// aiChatOut — bitta chat so'rovi natijasi (veb-chat va Telegram ходимлар boti uchun umumiy, 2026-12-08).
type aiChatOut struct {
	res         *llm.Result
	session     *aiSession
	dataAllowed bool
}

// aiRunChat — SI chati foydalanuvchi nomidan: asboblar uning ruxsatlari bo'yicha, tasdiqlanadigan amallar session'da.
func (s *Server) aiRunChat(ctx context.Context, cfg llm.Config, p *principal, lang string, msgs []llm.Message) (*aiChatOut, error) {
	dataAllowed := s.Store != nil && !p.restricted()
	a := &aiSession{s: s, p: p, lang: lang, reg: s.reg()}
	var tools []llm.Tool
	if dataAllowed {
		tools = a.tools()
	}
	client, err := s.aiClient(cfg)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, aiChatTimeout)
	defer cancel()
	res, err := client.Run(ctx, llm.Request{System: a.systemPrompt(dataAllowed, s.now()), Messages: msgs, Tools: tools})
	if err != nil {
		return nil, aiProviderError(err)
	}
	return &aiChatOut{res: res, session: a, dataAllowed: dataAllowed}, nil
}

func validateAIMessages(msgs []llm.Message) error {
	if len(msgs) == 0 {
		return fmt.Errorf("\"messages\" bo'sh")
	}
	if len(msgs) > aiMaxMessages {
		return fmt.Errorf("suhbat juda uzun (%d xabar, eng ko'pi %d) - yangi suhbat boshlang", len(msgs), aiMaxMessages)
	}
	total := 0
	for i, m := range msgs {
		if m.Role != "user" && m.Role != "assistant" {
			return fmt.Errorf("messages[%d]: rol %q noma'lum (user | assistant)", i, m.Role)
		}
		if strings.TrimSpace(m.Text) == "" {
			return fmt.Errorf("messages[%d]: matn bo'sh", i)
		}
		if n := len([]rune(m.Text)); n > aiMaxMessageLen {
			return fmt.Errorf("messages[%d]: xabar juda uzun (%d belgi, eng ko'pi %d)", i, n, aiMaxMessageLen)
		}
		total += len([]rune(m.Text))
	}
	if total > aiMaxTotalLen {
		return fmt.Errorf("suhbat juda uzun (%d belgi, eng ko'pi %d) - yangi suhbat boshlang", total, aiMaxTotalLen)
	}
	if msgs[len(msgs)-1].Role != "user" {
		return fmt.Errorf("suhbat foydalanuvchi xabari bilan tugashi kerak")
	}
	return nil
}

// aiSession - bitta chat so'rovi konteksti: kim so'rayapti va unga nima ko'rinadi.
type aiSession struct {
	s    *Server
	p    *principal
	lang string
	reg  *metadata.SchemaRegistry
	// actions - shu so'rovda tayyorlangan, tasdiq kutayotgan amallar (2026-12-08, ai_actions.go).
	actions []*aiAction
}

// aiStepSummary - qadamning foydalanuvchiga ko'rsatiladigan qisqa natijasi: qatorlar yoki manbalar soni.
func aiStepSummary(st llm.Step) string {
	if st.Error != "" {
		return ""
	}
	var out struct {
		RowCount *int              `json:"row_count"`
		Sources  []json.RawMessage `json:"sources"`
	}
	if json.Unmarshal([]byte(st.Output), &out) != nil {
		return ""
	}
	if out.RowCount != nil {
		return fmt.Sprint(*out.RowCount)
	}
	return fmt.Sprint(len(out.Sources))
}

// aiSourceGroup - so'rov tili manbasi turi -> ruxsat guruhi.
var aiSourceGroup = map[string]string{
	"catalog": metadata.PermCatalogs, "document": metadata.PermDocuments, "register": metadata.PermRegisters,
	"info_register": metadata.PermInfoRegisters, "ledger": metadata.PermAccountingRegisters, "chart": metadata.PermCharts,
}

// aiRelationRef - "Catalog.Items" / "Document.Sale.rows" -> (manba turi, obyekt nomi).
func aiRelationRef(name string) (kind, object string) {
	parts := strings.Split(name, ".")
	if len(parts) < 2 {
		return "", ""
	}
	switch parts[0] {
	case "Catalog":
		kind = "catalog"
	case "Document":
		kind = "document"
	case "Register":
		kind = "register"
	case "InfoRegister":
		kind = "info_register"
	case "Ledger":
		kind = "ledger"
	case "Chart":
		kind = "chart"
	}
	return kind, parts[1]
}

func (a *aiSession) canRead(kind, object string) bool {
	group, ok := aiSourceGroup[kind]
	return ok && a.p.can(group, object, metadata.ActionRead)
}

// title - obyektning ko'rinadigan nomi (foydalanuvchi tili -> en -> bo'sh).
func (a *aiSession) title(kind, object string) string {
	var syn metadata.LocalizedString
	switch kind {
	case "catalog":
		for _, c := range a.reg.Catalogs {
			if strings.EqualFold(c.Name, object) {
				syn = c.Synonyms
			}
		}
	case "document":
		for _, d := range a.reg.Documents {
			if strings.EqualFold(d.Name, object) {
				syn = d.Synonyms
			}
		}
	case "register":
		if x, ok := a.reg.Register(object); ok {
			syn = x.Synonyms
		}
	case "info_register":
		if x, ok := a.reg.InformationRegister(object); ok {
			syn = x.Synonyms
		}
	case "ledger":
		if x, ok := a.reg.AccountingRegister(object); ok {
			syn = x.Synonyms
		}
	case "chart":
		for _, c := range a.reg.ChartsOfAccounts {
			if strings.EqualFold(c.Name, object) {
				syn = c.Synonyms
			}
		}
	}
	return syn.Get(a.lang)
}

// relations - foydalanuvchi o'qiy oladigan so'rov tili manbalari.
func (a *aiSession) relations() []query.RelationInfo {
	var out []query.RelationInfo
	for _, rel := range query.Schema(a.reg).Relations {
		if kind, object := aiRelationRef(rel.Name); a.canRead(kind, object) {
			out = append(out, rel)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (a *aiSession) tools() []llm.Tool {
	out := a.baseTools()
	out = append(out, a.aiProcessorTools()...)
	if t := a.draftTool(); t != nil {
		out = append(out, *t)
	}
	return out
}

func (a *aiSession) baseTools() []llm.Tool {
	return []llm.Tool{
		{
			Name: "describe_data",
			Description: "List the data sources of this database that can be queried, or return the columns of specific sources. " +
				"Call without arguments to get every source with its title; call with `sources` (exact names from the list, " +
				"e.g. [\"Catalog.Items\", \"Document.Sale.rows\"]) to get column names, types and references before writing a query.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"sources": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Exact source names; omit to list all sources."},
			}},
			Run: a.describeData,
		},
		{
			Name: "run_query",
			Description: "Run one read-only query in the IRMOQ query language (see the system prompt) and return the rows as JSON. " +
				"At most " + fmt.Sprint(aiQueryMaxRows) + " rows are returned: aggregate (SUM, COUNT, GROUP BY) or use LIMIT for large data. " +
				"Pass values through parameters (&Name in the query, value in `params`): decimal as a string (\"1500.50\"), " +
				"date/time as RFC3339 (\"2026-12-01T00:00:00Z\"), references as the id string, a list for `IN (&Ids)` as an array, a table for `FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS r` as an array of objects. An error message means the query was not run - fix it and try again.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"query":  map[string]any{"type": "string", "description": "Query text."},
				"params": map[string]any{"type": "object", "description": "Parameter values by name (without &)."},
			}, "required": []string{"query"}},
			Run: a.runQuery,
		},
	}
}

func (a *aiSession) describeData(_ context.Context, in json.RawMessage) (string, error) {
	var args struct {
		Sources []string `json:"sources"`
	}
	if err := json.Unmarshal(in, &args); err != nil {
		return "", fmt.Errorf("arguments are not valid JSON: %v", err)
	}
	rels := a.relations()
	if len(args.Sources) == 0 {
		type src struct {
			Name    string   `json:"name"`
			Title   string   `json:"title,omitempty"`
			Virtual []string `json:"virtual_tables,omitempty"`
		}
		out := make([]src, len(rels))
		for i, rel := range rels {
			kind, object := aiRelationRef(rel.Name)
			out[i] = src{Name: rel.Name, Title: a.title(kind, object), Virtual: rel.Virtual}
		}
		return aiJSON(map[string]any{"sources": out})
	}
	if len(args.Sources) > aiDescribeMaxSrc {
		return "", fmt.Errorf("too many sources in one call (%d, max %d)", len(args.Sources), aiDescribeMaxSrc)
	}
	byName := map[string]query.RelationInfo{}
	for _, rel := range rels {
		byName[strings.ToLower(rel.Name)] = rel
	}
	type col struct {
		Name string `json:"name"`
		Type string `json:"type"`
		Ref  string `json:"ref,omitempty"`
	}
	type desc struct {
		Name    string   `json:"name"`
		Title   string   `json:"title,omitempty"`
		Columns []col    `json:"columns"`
		Virtual []string `json:"virtual_tables,omitempty"`
	}
	var out []desc
	for _, name := range args.Sources {
		rel, ok := byName[strings.ToLower(strings.TrimSpace(name))]
		if !ok {
			return "", fmt.Errorf("source %q does not exist or is not available to this user; call describe_data without arguments for the list", name)
		}
		kind, object := aiRelationRef(rel.Name)
		d := desc{Name: rel.Name, Title: a.title(kind, object), Virtual: rel.Virtual}
		for _, c := range rel.Columns {
			cc := col{Name: c.Name, Type: c.Type}
			if c.RefName != "" {
				cc.Ref = refPrefix(c.RefKind) + c.RefName
			}
			d.Columns = append(d.Columns, cc)
		}
		out = append(out, d)
	}
	return aiJSON(map[string]any{"sources": out})
}

func refPrefix(kind string) string {
	switch kind {
	case "catalog":
		return "Catalog."
	case "document":
		return "Document."
	case "chart":
		return "Chart."
	}
	return ""
}

func (a *aiSession) runQuery(ctx context.Context, in json.RawMessage) (string, error) {
	var args struct {
		Query  string         `json:"query"`
		Params map[string]any `json:"params"`
	}
	dec := json.NewDecoder(strings.NewReader(string(in)))
	dec.UseNumber()
	if err := dec.Decode(&args); err != nil {
		return "", fmt.Errorf("arguments are not valid JSON: %v", err)
	}
	if strings.TrimSpace(args.Query) == "" {
		return "", fmt.Errorf("`query` is empty")
	}
	plan, err := query.Prepare(args.Query, a.reg)
	if err != nil {
		return "", err
	}
	// Har manbaning o'qish ruxsati (yashirin JOIN va ichki so'rovlar ham - storage.PlanSources).
	for _, src := range storage.PlanSources(plan) {
		if !a.canRead(src.Kind, src.Name) {
			return "", fmt.Errorf("access denied: this user has no read permission for %s %q", src.Kind, src.Name)
		}
	}
	query.JSONArgs(args.Params) // JSON son (float) decimal aniqligini buzmasin: matn sifatida beriladi
	qctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	res, err := query.RunPlan(qctx, a.s.Store, plan, args.Params, storage.QueryOptions{MaxRows: aiQueryMaxRows})
	if err != nil {
		if errors.Is(err, storage.ErrResultTooLarge) {
			return "", fmt.Errorf("the result has more than %d rows; aggregate (GROUP BY, SUM, COUNT) or add LIMIT", aiQueryMaxRows)
		}
		return "", err
	}
	cols := make([]string, len(res.Columns))
	for i, c := range res.Columns {
		cols[i] = c.Name
	}
	rows := res.Rows
	if rows == nil {
		rows = [][]any{}
	}
	return aiJSON(map[string]any{"columns": cols, "rows": rows, "row_count": len(rows)})
}

func aiJSON(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	if len(raw) > aiToolOutputMax {
		return "", fmt.Errorf("the result is too large (%d bytes); select fewer columns, aggregate or add LIMIT", len(raw))
	}
	return string(raw), nil
}

var aiLangNames = map[string]string{"ru": "Russian", "en": "English", "uz-Cyrl": "Uzbek (Cyrillic script)", "uz-Latn": "Uzbek (Latin script)"}

// systemPrompt - model uchun ko'rsatma: rol, til, so'rov tili qisqa ma'lumotnomasi, sahifa havolalari.
func (a *aiSession) systemPrompt(dataAllowed bool, now time.Time) string {
	app := "IRMOQ"
	if a.reg.App != nil {
		if t := a.reg.App.Synonyms.Get(a.lang); t != "" {
			app = t
		}
	}
	lang := aiLangNames[a.lang]
	if lang == "" {
		lang = "the language of the user's question"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "You are the built-in assistant of the business application %q (accounting, trade and inventory, built on the IRMOQ platform). ", app)
	fmt.Fprintf(&b, "You help an accountant or manager understand their own data. Today is %s.\n\n", now.Format("2006-01-02"))
	fmt.Fprintf(&b, "Answer in %s. Be concise and concrete: lead with the answer, then the figures that support it. ", lang)
	b.WriteString("Show money and quantities exactly as returned by queries - never estimate, round or invent numbers. " +
		"If the data does not answer the question, say what is missing instead of guessing.\n\n")
	if !dataAllowed {
		b.WriteString("You have NO access to the database for this user (their role has row-level or field restrictions). " +
			"Explain that data questions cannot be answered for them and that an administrator can grant access; you can still explain how to use the application.\n")
		return b.String()
	}
	b.WriteString("You can read the database (read-only) with two tools: `describe_data` (sources and columns) and `run_query`. " +
		"Always check column names with `describe_data` before the first query on a source. ")
	if len(a.tools()) > 2 {
		b.WriteString("Other tools are application functions (calculations, analyses) - prefer them over your own arithmetic when one fits the question. " +
			"Tools that change data (create_draft and tools described as preparing an action) never write by themselves: they prepare an action " +
			"and the user confirms it with a button under your answer. Never claim that something was saved before the user confirms.\n\n")
	} else {
		b.WriteString("You cannot create, change or post anything; if asked to, explain where in the application the user can do it.\n\n")
	}
	b.WriteString(aiQueryGuide)
	b.WriteString("\nLinks: you may point the user to a page with a markdown link whose target starts with `#/` - " +
		"`#/catalog/<Name>`, `#/document/<Name>` (list), `#/document/<Name>/<id>` (one document), `#/register/<Name>`, `#/report/<Name>`, `#/ledger/<Name>`. " +
		"Use only object names that exist in `describe_data`. Do not use other markdown features except short lists and **bold**.\n")
	return b.String()
}

// aiQueryGuide - so'rov tilining model uchun qisqa ma'lumotnomasi (to'liq: docs/query_language.md).
const aiQueryGuide = `Query language (SQL-like, read-only, identifiers are English names from describe_data):

SELECT [DISTINCT] expr [AS name], ... FROM Source [AS alias]
  [[LEFT|RIGHT|FULL|INNER] JOIN Source AS alias ON cond]
  [WHERE cond] [GROUP BY expr, ...] [HAVING cond] [ORDER BY expr [ASC|DESC], ...] [LIMIT n] [OFFSET n]
  [UNION [ALL] SELECT ...]

Sources: Catalog.<Name>, Document.<Name> (header: id, number, posted, deleted, created_at + fields),
Document.<Name>.<section> (rows: doc_id, line_no + fields), Register.<Name> (movements: period, movement_kind
'receipt'|'expense', recorder_id, dimensions, resources), InfoRegister.<Name>, Ledger.<Name>, Chart.<Name>.

Reference navigation: a reference column can be followed with a dot - r.item.title, r.doc_id.customer.title
(an implicit LEFT JOIN). Prefer it over manual joins to show names instead of ids.

Virtual tables (date arguments are parameters or NULL, never literals):
  Register.<Name>.Balance(&AsOf)                       -> dimensions + <resource>_balance   (NULL = now)
  Register.<Name>.Turnover(&From, &To [, month])       -> [period,] dimensions + <resource>_receipt, _expense, _turnover
  Register.<Name>.BalanceAndTurnover(&From, &To [, month]) -> [period,] dimensions + <resource>_opening, _receipt, _expense, _closing
  InfoRegister.<Name>.SliceLast(&AsOf)                 -> latest value per dimension key
  Ledger.<Name>.Balance(&AsOf) / .Turnover(&From, &To) -> account + <resource>_debit, _credit, _balance | _turnover
  Ledger.<Name>.TurnoverDrCr(&From, &To [, month]) -> [period,] debit_account, credit_account + <resource>_turnover (account correspondence)
  Ledger.<Name>.BalanceAndTurnover(&From, &To [, Subconto...] [, cond]) -> account [+ subconto] + <resource>_opening, _opening_dt, _opening_ct,
      _debit, _credit, _closing, _closing_dt, _closing_ct (trial balance; _dt/_ct = net balance split by sign)
  Off-balance accounts (off_balance: true in the chart) are in the same tables: exclude them with b.account.off_balance = FALSE
      (the column exists only when the chart has such accounts); in TurnoverDrCr one side of their row may be NULL.
  Ledger virtual tables accept subconto type names after the dates (e.g. Counterparties) to break down by subconto.
  A parameter compared with a reference column (&C = s.customer) becomes a catalog picker in a query report.
  Period keyword: day | week | month | quarter | year.

Expressions: + - * /, = <> < <= > >=, AND OR NOT, IN (...), BETWEEN, LIKE, IS [NOT] NULL, CASE WHEN ... THEN ... ELSE ... END,
SUM COUNT MIN MAX AVG, COALESCE ROUND ABS LOWER UPPER TRIM LENGTH SUBSTRING REPLACE STRPOS YEAR MONTH DAY, BEGINOFPERIOD(t,'month') ENDOFPERIOD DATEADD(t,'day',n) DATEDIFF(a,b,'day'), CAST(x AS decimal(p,s)).
Window functions (SELECT list only): SUM/COUNT/MIN/MAX/AVG(x) OVER (PARTITION BY ... ORDER BY ...), ROW_NUMBER() / RANK() /
DENSE_RANK() / LAG(x[,n[,default]]) / LEAD(...) OVER (... ORDER BY ...) - running totals, shares, previous value, top-N via a subquery.
Literals: 'text', 123, 10.50, TRUE, FALSE, NULL. There are no date literals: pass dates as parameters (&From) with an
RFC3339 value in params. In a register's raw movements a resource is unsigned; use Balance/Turnover virtual tables for totals.

Examples (object names are illustrative - use the ones from describe_data):
  SELECT i.title, b.quantity_balance FROM Register.Stock.Balance(NULL) AS b JOIN Catalog.Items AS i ON i.id = b.item ORDER BY i.title
  SELECT r.item.title AS item, SUM(r.quantity * r.price) AS amount FROM Document.Sale.rows AS r
    WHERE r.doc_id.posted = TRUE GROUP BY r.item.title ORDER BY amount DESC LIMIT 10
`
