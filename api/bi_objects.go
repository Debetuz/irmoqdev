package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// BI-3 (0.30, docs/bi.md): dasturda yasalgan diagramma va dashbordlar - bazada (irmoq_settings, yangi jadval yo'q).
//
//	GET    /api/v1/bi/catalog                         - sxemadagi va bazadagi diagramma/dashbordlar (ko'rinadiganlari)
//	GET    /api/v1/bi/objects/{kind}/{name}           - kind: chart | dashboard; spetsifikatsiya muharrir uçun
//	PUT    /api/v1/bi/objects/{kind}/{name}           - {spec, shared, version}: yaratiş/tahrir (bi_author - o'z obyekti, admin - hammasi)
//	DELETE /api/v1/bi/objects/{kind}/{name}
//	POST   /api/v1/bi/objects/{kind}/{name}/publish   - admin: YAML fayl (bi_charts/, dashboards/) + sxemani qayta yuklaş
//	GET    /api/v1/bi/dashboards/{name}               - dashbord (sxemadagi yoki bazadagi) UI şaklida
//
// Ko'riniş: shared - hamma (diagramma ma'lumoti baribir dataset o'qiş huquqi bilan), aks holda egasi va admin.
// Spetsifikatsiya YAML kalitlari bilan bir xil JSON: sxemadagi kabi tekşiriladi va naşrda o'zgarişsiz faylga yoziladi.

const settingBIObjectPrefix = "bi_object/"

var errBIConflict = errors.New("bi obyekt")

type biObject struct {
	Kind      string          `json:"kind"`
	Name      string          `json:"name"`
	Owner     string          `json:"owner"`
	OwnerID   string          `json:"owner_id,omitempty"` // UserEntry.ID; API javobida yöq (biObjectJSON)
	Shared    bool            `json:"shared"`
	Spec      json.RawMessage `json:"spec"`
	UpdatedAt time.Time       `json:"updated_at"`
	Version   int             `json:"version"`
}

func biObjKey(kind, name string) string { return settingBIObjectPrefix + kind + "/" + name }

func (s *Server) biSettings() (storage.SettingsStore, error) {
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok || s.Store == nil {
		return nil, fmt.Errorf("baza sozlamalarni saqlamaydi")
	}
	return ss, nil
}

func (s *Server) loadBIObject(ctx context.Context, kind, name string) (*biObject, error) {
	ss, err := s.biSettings()
	if err != nil {
		return nil, err
	}
	v, ok, err := ss.Setting(ctx, biObjKey(kind, name))
	if err != nil || !ok || v == "" {
		return nil, err
	}
	var o biObject
	if err := json.Unmarshal([]byte(v), &o); err != nil {
		return nil, fmt.Errorf("bi obyekt %s/%s buzilgan: %w", kind, name, err)
	}
	return &o, nil
}

func (s *Server) listBIObjects(ctx context.Context, kind string) ([]*biObject, error) {
	sl, ok := s.Store.(storage.SettingsLister)
	if !ok || s.Store == nil {
		return nil, nil
	}
	all, err := sl.AllSettings(ctx)
	if err != nil {
		return nil, err
	}
	var out []*biObject
	pre := settingBIObjectPrefix + kind + "/"
	for _, k := range slices.Sorted(maps.Keys(all)) {
		if !strings.HasPrefix(k, pre) || all[k] == "" {
			continue
		}
		var o biObject
		if json.Unmarshal([]byte(all[k]), &o) == nil {
			out = append(out, &o)
		}
	}
	return out, nil
}

func (s *Server) saveBIObject(ctx context.Context, o *biObject) error {
	ss, err := s.biSettings()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(o)
	if err != nil {
		return err
	}
	return ss.SetSetting(ctx, biObjKey(o.Kind, o.Name), string(raw))
}

func (s *Server) deleteBIObject(ctx context.Context, kind, name string) error {
	ss, err := s.biSettings()
	if err != nil {
		return err
	}
	return ss.SetSetting(ctx, biObjKey(kind, name), "")
}

func (o *biObject) mine(p *principal) bool { return p.isAccount(o.Owner, o.OwnerID) }

func canSeeBI(p *principal, o *biObject) bool {
	return p == nil || p.Admin || o.Shared || o.mine(p)
}

func canEditBI(p *principal, o *biObject) bool {
	return p == nil || p.Admin || (o.mine(p) && p.canSystem(metadata.SystemBIAuthor))
}

// specWithName — spetsifikatsiyaga name (va kind) qo'yiladi: nom URL'dan, spec'dagisi e'tiborsiz.
func specWithName(spec json.RawMessage, kind, name string) ([]byte, map[string]any, error) {
	m := map[string]any{}
	if len(spec) > 0 {
		dec := json.NewDecoder(bytes.NewReader(spec))
		dec.UseNumber()
		if err := dec.Decode(&m); err != nil {
			return nil, nil, fmt.Errorf("spec - JSON obyekt: %w", err)
		}
	}
	m["name"], m["kind"] = name, kind
	raw, err := json.Marshal(m)
	return raw, m, err
}

func (s *Server) dbChartDef(o *biObject) (*metadata.ChartDef, error) {
	raw, _, err := specWithName(o.Spec, "chart", o.Name)
	if err != nil {
		return nil, err
	}
	return metadata.ParseChartSpec(s.reg(), raw)
}

// chartResolver — diagramma nomi böyiça: sxemadagi, aks holda foydalanuvçiga ko'rinadigan bazadagi.
func (s *Server) chartResolver(r *http.Request) func(string) *metadata.ChartDef {
	cache := map[string]*metadata.ChartDef{}
	return func(name string) *metadata.ChartDef {
		if c, ok := s.reg().Charts[name]; ok {
			return c
		}
		if c, ok := cache[name]; ok {
			return c
		}
		var c *metadata.ChartDef
		if o, err := s.loadBIObject(r.Context(), "chart", name); err == nil && o != nil && canSeeBI(principalOf(r), o) {
			c, _ = s.dbChartDef(o)
		}
		cache[name] = c
		return c
	}
}

func (s *Server) dbDashboardDef(r *http.Request, o *biObject) (*metadata.DashboardDef, error) {
	raw, _, err := specWithName(o.Spec, "dashboard", o.Name)
	if err != nil {
		return nil, err
	}
	return metadata.ParseDashboardSpec(s.reg(), raw, s.chartResolver(r))
}

func biKind(r *http.Request) (string, error) {
	k := r.PathValue("kind")
	if k != "chart" && k != "dashboard" {
		return "", fmt.Errorf("%w: bi obyekt turi %q (chart yoki dashboard)", storage.ErrNotFound, k)
	}
	return k, nil
}

func biObjectJSON(p *principal, o *biObject) map[string]any {
	return map[string]any{"kind": o.Kind, "name": o.Name, "owner": o.Owner, "shared": o.Shared, "spec": o.Spec,
		"version": o.Version, "updated_at": o.UpdatedAt, "editable": canEditBI(p, o), "source": "db"}
}

func (s *Server) handleBICatalog(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	reg := s.reg()
	charts, dashes := []map[string]any{}, []map[string]any{}
	for _, n := range slices.Sorted(maps.Keys(reg.Charts)) {
		if c := reg.Charts[n]; p.can(metadata.PermDatasets, c.Dataset, metadata.ActionRead) {
			m := chartJSON(c)
			m["source"] = "config"
			charts = append(charts, m)
		}
	}
	dbCharts, err := s.listBIObjects(r.Context(), "chart")
	if err != nil {
		writeError(w, err)
		return
	}
	for _, o := range dbCharts {
		if !canSeeBI(p, o) {
			continue
		}
		m := map[string]any{"name": o.Name}
		if c, err := s.dbChartDef(o); err != nil {
			m["error"] = err.Error()
		} else {
			if !p.can(metadata.PermDatasets, c.Dataset, metadata.ActionRead) && !canEditBI(p, o) {
				continue
			}
			m = chartJSON(c)
		}
		maps.Copy(m, map[string]any{"source": "db", "owner": o.Owner, "shared": o.Shared, "editable": canEditBI(p, o), "updated_at": o.UpdatedAt})
		charts = append(charts, m)
	}
	for _, n := range slices.Sorted(maps.Keys(reg.Dashboards)) {
		if d := reg.Dashboards[n]; p.can(metadata.PermDashboards, n, metadata.ActionRun) {
			dashes = append(dashes, map[string]any{"name": d.Name, "title": d.Title, "synonyms": synJSON(d.Synonyms), "folder": d.Folder, "source": "config"})
		}
	}
	dbDash, err := s.listBIObjects(r.Context(), "dashboard")
	if err != nil {
		writeError(w, err)
		return
	}
	for _, o := range dbDash {
		if !canSeeBI(p, o) {
			continue
		}
		m := map[string]any{"name": o.Name}
		if d, err := s.dbDashboardDef(r, o); err != nil {
			m["error"] = err.Error()
		} else {
			maps.Copy(m, map[string]any{"title": d.Title, "synonyms": synJSON(d.Synonyms), "folder": d.Folder})
		}
		maps.Copy(m, map[string]any{"source": "db", "owner": o.Owner, "shared": o.Shared, "editable": canEditBI(p, o), "updated_at": o.UpdatedAt})
		dashes = append(dashes, m)
	}
	writeJSON(w, http.StatusOK, map[string]any{"charts": charts, "dashboards": dashes,
		"can_author": p.canSystem(metadata.SystemBIAuthor), "can_publish": (p == nil || p.Admin) && s.configuratorEnabled()})
}

func (s *Server) handleBIObjectGet(w http.ResponseWriter, r *http.Request) {
	kind, err := biKind(r)
	if err != nil {
		writeError(w, err)
		return
	}
	o, err := s.loadBIObject(r.Context(), kind, r.PathValue("name"))
	if err == nil && (o == nil || !canSeeBI(principalOf(r), o)) {
		err = fmt.Errorf("%w: %s %s", storage.ErrNotFound, kind, r.PathValue("name"))
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, biObjectJSON(principalOf(r), o))
}

type biObjectPut struct {
	Spec    json.RawMessage `json:"spec"`
	Shared  bool            `json:"shared"`
	Version int             `json:"version"` // 0 - yangi; aks holda joriy versiya (optimistik qulf)
}

func (s *Server) handleBIObjectPut(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	kind, err := biKind(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if !p.canSystem(metadata.SystemBIAuthor) {
		writeError(w, fmt.Errorf("%w: diagramma va dashbord yasaş uçun system: [bi_author] kerak", errForbidden))
		return
	}
	name := r.PathValue("name")
	if err := validateNewName(name); err != nil {
		writeError(w, err)
		return
	}
	reg := s.reg()
	if _, ok := reg.Charts[name]; ok && kind == "chart" {
		writeError(w, fmt.Errorf("%w: Chart.%s konfiguratsiyada bor - boşqa nom tanlang", storage.ErrDuplicate, name))
		return
	}
	if _, ok := reg.Dashboards[name]; ok && kind == "dashboard" {
		writeError(w, fmt.Errorf("%w: Dashboard.%s konfiguratsiyada bor - boşqa nom tanlang", storage.ErrDuplicate, name))
		return
	}
	var body biObjectPut
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	raw, _, err := specWithName(body.Spec, kind, name)
	if err != nil {
		writeError(w, err)
		return
	}
	if kind == "chart" {
		c, err := metadata.ParseChartSpec(reg, raw)
		if err != nil {
			writeError(w, fmt.Errorf("diagramma spetsifikatsiyasi: %w", err))
			return
		}
		if !p.can(metadata.PermDatasets, c.Dataset, metadata.ActionRead) {
			writeError(w, fmt.Errorf("%w: Dataset.%s", errForbidden, c.Dataset))
			return
		}
	} else {
		d, err := metadata.ParseDashboardSpec(reg, raw, s.chartResolver(r))
		if err != nil {
			writeError(w, fmt.Errorf("dashbord spetsifikatsiyasi: %w", err))
			return
		}
		for i, wd := range d.Widgets {
			if wd.Chart == "" { // bazadagi dashbordda faqat diagramma vidjetlari (KPI ham diagramma turi)
				writeError(w, fmt.Errorf("dashbord spetsifikatsiyasi: widgets[%d] - faqat {chart: Nom} vidjetlari", i))
				return
			}
		}
	}
	s.biObjMu.Lock()
	defer s.biObjMu.Unlock()
	cur, err := s.loadBIObject(r.Context(), kind, name)
	if err != nil {
		writeError(w, err)
		return
	}
	o := &biObject{Kind: kind, Name: name, Shared: body.Shared, Spec: body.Spec, UpdatedAt: s.now().UTC(), Version: 1}
	if p != nil {
		o.Owner, o.OwnerID = p.Name, p.id
	}
	code := http.StatusCreated
	if cur != nil {
		if !canEditBI(p, cur) {
			writeError(w, fmt.Errorf("%w: %s %s - egasi %s", errForbidden, kind, name, cur.Owner))
			return
		}
		if body.Version != cur.Version {
			writeError(w, fmt.Errorf("%w: %s %s boşqa foydalanuvçi tomonidan özgartirilgan (versiya %d, sizda %d)", storage.ErrStaleState, kind, name, cur.Version, body.Version))
			return
		}
		o.Owner, o.OwnerID, o.Version, code = cur.Owner, cur.OwnerID, cur.Version+1, http.StatusOK
	} else if body.Version != 0 {
		writeError(w, fmt.Errorf("%w: %s %s o'çirilgan", storage.ErrStaleState, kind, name))
		return
	}
	if err := s.saveBIObject(r.Context(), o); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, code, biObjectJSON(p, o))
}

// dashboardsUsing — bazadagi qaysi dashbordlar diagrammani işlatadi.
func (s *Server) dashboardsUsing(r *http.Request, chart string) ([]string, error) {
	all, err := s.listBIObjects(r.Context(), "dashboard")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, o := range all {
		var spec struct {
			Widgets []struct {
				Chart string `json:"chart"`
			} `json:"widgets"`
		}
		_ = json.Unmarshal(o.Spec, &spec)
		for _, w := range spec.Widgets {
			if w.Chart == chart {
				out = append(out, o.Name)
				break
			}
		}
	}
	return out, nil
}

func (s *Server) handleBIObjectDelete(w http.ResponseWriter, r *http.Request) {
	kind, err := biKind(r)
	if err != nil {
		writeError(w, err)
		return
	}
	name := r.PathValue("name")
	s.biObjMu.Lock()
	defer s.biObjMu.Unlock()
	o, err := s.loadBIObject(r.Context(), kind, name)
	if err == nil && (o == nil || !canSeeBI(principalOf(r), o)) {
		err = fmt.Errorf("%w: %s %s", storage.ErrNotFound, kind, name)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	if !canEditBI(principalOf(r), o) {
		writeError(w, fmt.Errorf("%w: %s %s - egasi %s", errForbidden, kind, name, o.Owner))
		return
	}
	if kind == "chart" {
		used, err := s.dashboardsUsing(r, name)
		if err != nil {
			writeError(w, err)
			return
		}
		if len(used) > 0 {
			writeError(w, fmt.Errorf("%w: diagramma dashbordlarda işlatilgan: %s", storage.ErrDuplicate, strings.Join(used, ", ")))
			return
		}
	}
	if err := s.deleteBIObject(r.Context(), kind, name); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// specYAML — naşr: spetsifikatsiya YAML faylga (kind, name birinçi).
func specYAML(spec json.RawMessage, kind, name string) ([]byte, error) {
	_, m, err := specWithName(spec, kind, name)
	if err != nil {
		return nil, err
	}
	delete(m, "kind")
	delete(m, "name")
	var buf bytes.Buffer
	buf.WriteString("kind: " + kind + "\nname: " + name + "\n")
	if len(m) > 0 {
		enc := yaml.NewEncoder(&buf)
		enc.SetIndent(2)
		if err := enc.Encode(jsonNumbersToYAML(m)); err != nil {
			return nil, err
		}
		_ = enc.Close()
	}
	return buf.Bytes(), nil
}

// jsonNumbersToYAML — json.Number -> int yoki matn (YAML'da son bo'lib qolsin, float'ga aylanmasin).
func jsonNumbersToYAML(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = jsonNumbersToYAML(e)
		}
	case []any:
		for i, e := range x {
			x[i] = jsonNumbersToYAML(e)
		}
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n
		}
		return x.String()
	}
	return v
}

func (s *Server) handleBIObjectPublish(w http.ResponseWriter, r *http.Request) {
	if p := principalOf(r); p != nil && !p.Admin {
		writeError(w, fmt.Errorf("%w: konfiguratsiyaga naşr - faqat administrator", errForbidden))
		return
	}
	kind, err := biKind(r)
	if err != nil {
		writeError(w, err)
		return
	}
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	s.biObjMu.Lock()
	defer s.biObjMu.Unlock()
	name := r.PathValue("name")
	o, err := s.loadBIObject(r.Context(), kind, name)
	if err == nil && o == nil {
		err = fmt.Errorf("%w: %s %s", storage.ErrNotFound, kind, name)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	// Naşr qilinadiganlar: obyektning o'zi va (dashbord bo'lsa) u işlatgan bazadagi diagrammalar.
	objs := []*biObject{o}
	if kind == "dashboard" {
		var spec struct {
			Widgets []struct {
				Chart string `json:"chart"`
			} `json:"widgets"`
		}
		_ = json.Unmarshal(o.Spec, &spec)
		seen := map[string]bool{}
		for _, wd := range spec.Widgets {
			if _, inSchema := s.reg().Charts[wd.Chart]; wd.Chart == "" || inSchema || seen[wd.Chart] {
				continue
			}
			seen[wd.Chart] = true
			c, err := s.loadBIObject(r.Context(), "chart", wd.Chart)
			if err != nil || c == nil {
				writeError(w, fmt.Errorf("%w: dashbord diagrammasi %s topilmadi", storage.ErrNotFound, wd.Chart))
				return
			}
			objs = append(objs, c)
		}
	}
	folder := map[string]string{"chart": "bi_charts", "dashboard": "dashboards"}
	var written []string
	revert := func() {
		for _, rel := range written {
			_ = sf.Remove(rel)
		}
	}
	sort.SliceStable(objs, func(i, j int) bool { return objs[i].Kind < objs[j].Kind }) // chart'lar avval
	for _, x := range objs {
		if rel, ferr := findFile(sf, folder[x.Kind], x.Name); ferr == nil {
			revert()
			writeError(w, fmt.Errorf("%w: konfiguratsiyada %s fayli bor", storage.ErrDuplicate, rel))
			return
		}
		data, err := specYAML(x.Spec, x.Kind, x.Name)
		if err != nil {
			revert()
			writeError(w, err)
			return
		}
		rel := folder[x.Kind] + "/" + x.Name + ".yaml"
		if err := sf.Write(rel, data); err != nil {
			revert()
			writeError(w, fmt.Errorf("fayl yozilmadi: %w", err))
			return
		}
		written = append(written, rel)
	}
	newReg, err := sf.Load()
	if err != nil {
		revert()
		writeError(w, fmt.Errorf("naşr sxemaga mos emas (bekor qilindi): %w", err))
		return
	}
	out, err := s.reloadSchema(r, newReg, false)
	if err != nil {
		revert()
		writeError(w, fmt.Errorf("naşr: sxema qayta yuklanmadi (bekor qilindi): %w", err))
		return
	}
	for _, x := range objs {
		if err := s.deleteBIObject(r.Context(), x.Kind, x.Name); err != nil {
			writeError(w, err)
			return
		}
	}
	out["published"] = written
	writeJSON(w, http.StatusOK, out)
}

// handleBIDashboard — dashbord UI şaklida: sxemadagi (dashboards run huquqi) yoki bazadagi (ko'riniş).
func (s *Server) handleBIDashboard(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	p := principalOf(r)
	if d, ok := s.reg().Dashboards[name]; ok {
		if !p.can(metadata.PermDashboards, name, metadata.ActionRun) {
			writeError(w, fmt.Errorf("%w: Dashboard.%s", errForbidden, name))
			return
		}
		m := dashboardJSON(d, s.chartResolver(r))
		m["source"] = "config"
		writeJSON(w, http.StatusOK, m)
		return
	}
	o, err := s.loadBIObject(r.Context(), "dashboard", name)
	if err == nil && (o == nil || !canSeeBI(p, o)) {
		err = fmt.Errorf("%w: dashbord %s", storage.ErrNotFound, name)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	d, err := s.dbDashboardDef(r, o)
	if err != nil {
		writeError(w, err)
		return
	}
	m := dashboardJSON(d, s.chartResolver(r))
	maps.Copy(m, map[string]any{"source": "db", "owner": o.Owner, "shared": o.Shared, "editable": canEditBI(p, o), "version": o.Version})
	writeJSON(w, http.StatusOK, m)
}
