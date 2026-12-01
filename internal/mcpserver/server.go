// Package mcpserver - `irmoq mcp`: MCP (Model Context Protocol) serveri, stdio transporti (B33, 2026-12-01;
// OneBase `onebase mcp` namunasi). Tashqi SI agentlar (Claude Code, Cursor va boshqa MCP mijozlari)
// konfiguratsiya yozayotganda shu orqali sxemani tekshiradi, obyektlarni ko'radi, so'rovni sinaydi va
// Tengo ma'lumotnomasini oladi.
//
// Faqat o'qiydi: fayllarni o'zgartirmaydi (agentning o'z fayl asboblari bor), bazaga yozmaydi
// (so'rov tili faqat o'qiydi, SQLite ulanishi query_only). Sxema har chaqiruvda diskdan qayta yuklanadi -
// agent faylni tahrirlagach darhol `check` qila oladi.
//
// Protokol: JSON-RPC 2.0, har xabar bitta qator (stdin/stdout); jurnal faqat stderr'ga.
package mcpserver

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/d5/tengo/v2/parser"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
	"github.com/Debetuz/irmoqdev/version"
)

// Options - server sozlamasi.
type Options struct {
	SchemaDirs []string // asos papka va (ixtiyoriy) qatlamlar - metadata.LoadDirs tartibida
	DBPath     string   // ixtiyoriy SQLite fayli: berilsa `query` so'rovni bajaradi, aks holda faqat tekshiradi
}

var protocolVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

const (
	queryMaxRows = 200
	queryTimeout = 30 * time.Second
	outputMax    = 60000
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	run         func(ctx context.Context, args json.RawMessage) (string, error)
}

// Server - bitta MCP sessiyasi.
type Server struct {
	opts  Options
	tools []tool
}

// New - server (asboblar ro'yxati bilan).
func New(opts Options) (*Server, error) {
	if len(opts.SchemaDirs) == 0 {
		return nil, errors.New("sxema papkasi ko'rsatilmagan (-schema)")
	}
	for _, d := range opts.SchemaDirs {
		if st, err := os.Stat(d); err != nil || !st.IsDir() {
			return nil, fmt.Errorf("sxema papkasi topilmadi: %s", d)
		}
	}
	if opts.DBPath != "" {
		if st, err := os.Stat(opts.DBPath); err != nil || st.IsDir() {
			return nil, fmt.Errorf("baza fayli topilmadi: %s", opts.DBPath)
		}
	}
	s := &Server{opts: opts}
	obj := func(props map[string]any, required ...string) map[string]any {
		m := map[string]any{"type": "object", "properties": props}
		if len(required) > 0 {
			m["required"] = required
		}
		return m
	}
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	s.tools = []tool{
		{Name: "check", Description: "Load the IRMOQ configuration (YAML schema + Tengo scripts) from disk and validate it. " +
			"Returns the schema version and object counts, or every validation error with its file. Run it after each edit.",
			InputSchema: obj(map[string]any{}), run: s.toolCheck},
		{Name: "describe", Description: "Without arguments: list every object of the configuration by kind. " +
			"With `source` (e.g. \"Catalog.Items\", \"Document.Sale\", \"Register.Stock\"): the queryable columns, types, references and virtual tables of that object.",
			InputSchema: obj(map[string]any{"source": str("Object name with kind prefix; omit to list everything.")}), run: s.toolDescribe},
		{Name: "query", Description: "Validate a query in the IRMOQ query language against the schema and, when the server was started with -db, " +
			"run it read-only and return up to " + fmt.Sprint(queryMaxRows) + " rows. Parameters: decimal as string, date/time as RFC3339.",
			InputSchema: obj(map[string]any{"query": str("Query text."), "params": map[string]any{"type": "object", "description": "Parameter values by name (without &)."}}, "query"),
			run:         s.toolQuery},
		{Name: "langref", Description: "Reference of the Tengo script API: globals, methods and builtins available in a script context " +
			"(posting, fill, on_change, processor, http, mapping, formula). Without `context`: everything.",
			InputSchema: obj(map[string]any{"context": str("Script context; omit for all.")}), run: s.toolLangRef},
		{Name: "check_script", Description: "Syntax check of a Tengo script (parser only: unknown names are not detected). Returns OK or the errors with line numbers.",
			InputSchema: obj(map[string]any{"code": str("Script text.")}, "code"), run: s.toolCheckScript},
	}
	return s, nil
}

// Serve - stdin'dan so'rovlarni o'qiydi, stdout'ga javob yozadi; EOF'da tugaydi.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64<<10), 16<<20)
	w := bufio.NewWriter(out)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			s.write(w, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: "parse error"}})
			continue
		}
		resp, ok := s.handle(ctx, req)
		if ok {
			s.write(w, resp)
		}
	}
	return sc.Err()
}

func (s *Server) write(w *bufio.Writer, resp rpcResponse) {
	raw, err := json.Marshal(resp)
	if err != nil {
		raw, _ = json.Marshal(rpcResponse{JSONRPC: "2.0", ID: resp.ID, Error: &rpcError{Code: -32603, Message: err.Error()}})
	}
	_, _ = w.Write(raw)
	_ = w.WriteByte('\n')
	_ = w.Flush()
}

// handle - bitta xabar; ok=false - javob kerak emas (bildirishnoma).
func (s *Server) handle(ctx context.Context, req rpcRequest) (rpcResponse, bool) {
	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	notification := len(req.ID) == 0
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		ver := protocolVersions[0]
		for _, v := range protocolVersions {
			if v == p.ProtocolVersion {
				ver = v
			}
		}
		resp.Result = map[string]any{
			"protocolVersion": ver,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "irmoq", "version": version.Version},
			"instructions": "IRMOQ configuration tools (read-only). Edit YAML/Tengo files with your own file tools, then call `check`. " +
				"Use `describe` for objects and columns, `query` to validate or run a query, `langref` for the Tengo script API.",
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": s.tools}
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			resp.Error = &rpcError{Code: -32602, Message: "invalid params"}
			break
		}
		var found *tool
		for i := range s.tools {
			if s.tools[i].Name == p.Name {
				found = &s.tools[i]
			}
		}
		if found == nil {
			resp.Error = &rpcError{Code: -32602, Message: "unknown tool: " + p.Name}
			break
		}
		if len(p.Arguments) == 0 || string(p.Arguments) == "null" {
			p.Arguments = json.RawMessage("{}")
		}
		text, err := found.run(ctx, p.Arguments)
		isErr := err != nil
		if isErr {
			text = err.Error()
		}
		if len(text) > outputMax {
			text = text[:outputMax] + "\n... (truncated)"
		}
		resp.Result = map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": isErr}
	default:
		if notification { // notifications/initialized, notifications/cancelled ...
			return resp, false
		}
		resp.Error = &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}
	return resp, !notification
}

func (s *Server) load() (*metadata.SchemaRegistry, error) {
	return metadata.LoadDirs(s.opts.SchemaDirs...)
}

func (s *Server) toolCheck(_ context.Context, _ json.RawMessage) (string, error) {
	reg, err := s.load()
	if err != nil {
		return "", err
	}
	counts := map[string]int{
		"catalogs": len(reg.Catalogs), "documents": len(reg.Documents), "registers": len(reg.Registers),
		"information_registers": len(reg.InformationRegisters), "charts_of_accounts": len(reg.ChartsOfAccounts),
		"accounting_registers": len(reg.AccountingRegisters), "reports": len(reg.Reports), "roles": len(reg.Roles),
		"processors": len(reg.Processors),
	}
	keys := make([]string, 0, len(counts))
	for k, n := range counts {
		if n > 0 {
			keys = append(keys, fmt.Sprintf("%s: %d", k, n))
		}
	}
	sort.Strings(keys)
	return fmt.Sprintf("OK. Schema version %s.\n%s", reg.Version, strings.Join(keys, "\n")), nil
}

func (s *Server) toolDescribe(_ context.Context, args json.RawMessage) (string, error) {
	var a struct {
		Source string `json:"source"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return "", errors.New("arguments are not valid JSON")
	}
	reg, err := s.load()
	if err != nil {
		return "", err
	}
	rels := query.Schema(reg).Relations
	if strings.TrimSpace(a.Source) == "" {
		var b strings.Builder
		b.WriteString("Queryable sources (use describe with `source` for columns):\n")
		for _, r := range rels {
			b.WriteString("  " + r.Name)
			if len(r.Virtual) > 0 {
				b.WriteString("  [virtual: " + strings.Join(r.Virtual, ", ") + "]")
			}
			b.WriteString("\n")
		}
		other := map[string][]string{}
		for _, x := range reg.Reports {
			other["Reports"] = append(other["Reports"], x.Name)
		}
		for _, x := range reg.Roles {
			other["Roles"] = append(other["Roles"], x.Name)
		}
		for _, x := range reg.Processors {
			other["Processors"] = append(other["Processors"], x.Name)
		}
		for _, k := range []string{"Reports", "Processors", "Roles"} {
			if len(other[k]) > 0 {
				sort.Strings(other[k])
				b.WriteString(k + ": " + strings.Join(other[k], ", ") + "\n")
			}
		}
		return b.String(), nil
	}
	want := strings.ToLower(strings.TrimSpace(a.Source))
	var b strings.Builder
	for _, r := range rels {
		name := strings.ToLower(r.Name)
		if name != want && !strings.HasPrefix(name, want+".") {
			continue
		}
		b.WriteString(r.Name + "\n")
		for _, c := range r.Columns {
			line := "  " + c.Name + ": " + c.Type
			if c.RefName != "" {
				line += " -> " + c.RefKind + " " + c.RefName
			}
			b.WriteString(line + "\n")
		}
		if len(r.Virtual) > 0 {
			b.WriteString("  virtual tables: " + strings.Join(r.Virtual, ", ") + "\n")
		}
	}
	if b.Len() == 0 {
		return "", fmt.Errorf("source %q not found; call describe without arguments for the list", a.Source)
	}
	return b.String(), nil
}

func (s *Server) toolQuery(ctx context.Context, args json.RawMessage) (string, error) {
	var a struct {
		Query  string         `json:"query"`
		Params map[string]any `json:"params"`
	}
	dec := json.NewDecoder(strings.NewReader(string(args)))
	dec.UseNumber()
	if err := dec.Decode(&a); err != nil {
		return "", errors.New("arguments are not valid JSON")
	}
	if strings.TrimSpace(a.Query) == "" {
		return "", errors.New("`query` is empty")
	}
	reg, err := s.load()
	if err != nil {
		return "", err
	}
	plan, err := query.Prepare(a.Query, reg)
	if err != nil {
		return "", err
	}
	cols := make([]string, len(plan.Columns))
	for i, c := range plan.Columns {
		cols[i] = c.Name
	}
	if s.opts.DBPath == "" {
		params := make([]string, len(plan.Params))
		for i, p := range plan.Params {
			params[i] = "&" + p.Name
		}
		return fmt.Sprintf("Query is valid (not run: the server was started without -db).\nColumns: %s\nParameters: %s",
			strings.Join(cols, ", "), strings.Join(params, ", ")), nil
	}
	for k, v := range a.Params {
		if n, ok := v.(json.Number); ok {
			a.Params[k] = n.String()
		}
	}
	eng, err := sqlite.Open(s.opts.DBPath)
	if err != nil {
		return "", fmt.Errorf("cannot open database: %v", err)
	}
	defer eng.Close()
	qctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	res, err := query.RunPlan(qctx, eng, plan, a.Params, storage.QueryOptions{MaxRows: queryMaxRows})
	if err != nil {
		if errors.Is(err, storage.ErrResultTooLarge) {
			return "", fmt.Errorf("the result has more than %d rows; aggregate or add LIMIT", queryMaxRows)
		}
		return "", err
	}
	rows := res.Rows
	if rows == nil {
		rows = [][]any{}
	}
	raw, err := json.Marshal(map[string]any{"columns": cols, "rows": rows, "row_count": len(rows)})
	return string(raw), err
}

func (s *Server) toolLangRef(_ context.Context, args json.RawMessage) (string, error) {
	var a struct {
		Context string `json:"context"`
	}
	_ = json.Unmarshal(args, &a)
	want := strings.TrimSpace(a.Context)
	var b strings.Builder
	n := 0
	for _, it := range businesslogic.LangRef {
		if want != "" && len(it.Contexts) > 0 {
			ok := false
			for _, c := range it.Contexts {
				ok = ok || c == want
			}
			if !ok {
				continue
			}
		}
		sig := it.Signature
		if sig == "" {
			sig = it.Name
		}
		if it.Owner != "" {
			sig = it.Owner + sig
		}
		fmt.Fprintf(&b, "%-8s %s", it.Kind, sig)
		if d := it.Doc["ru"]; d != "" {
			b.WriteString("  - " + d)
		}
		if want == "" && len(it.Contexts) > 0 {
			b.WriteString("  [" + strings.Join(it.Contexts, ", ") + "]")
		}
		b.WriteString("\n")
		n++
	}
	if n == 0 {
		return "", fmt.Errorf("unknown context %q (posting, fill, on_change, processor, http, mapping, formula)", want)
	}
	b.WriteString("keywords: " + strings.Join(businesslogic.TengoKeywords, " ") + "\n")
	b.WriteString("Notes: comments are // only; decimal arithmetic needs decimal(...) on the left operand; negate with .neg(); reject(msg) stops the script.\n")
	return b.String(), nil
}

func (s *Server) toolCheckScript(_ context.Context, args json.RawMessage) (string, error) {
	var a struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return "", errors.New("arguments are not valid JSON")
	}
	fs := parser.NewFileSet()
	file := fs.AddFile("script", -1, len(a.Code))
	if _, err := parser.NewParser(file, []byte(a.Code), nil).ParseFile(); err != nil {
		return "", fmt.Errorf("syntax errors:\n%v", err)
	}
	return "OK (syntax only).", nil
}
