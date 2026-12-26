package api

import (
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Ichki topshiriq (Task, 2026-10-02) — katalogga o'xshash CRUD + `completed` (bajarilgan) holati.
//
//	GET  /api/v1/tasks/{name}?<maydon>=..&completed=true&limit=N&offset=M&include_deleted=true
//	POST /api/v1/tasks/{name}                          — yaratish (barcha sarlavha maydonlari majburiy; completed=false)
//	GET  /api/v1/tasks/{name}/{id}
//	PUT  /api/v1/tasks/{name}/{id}                     — qisman yangilash ("version" majburiy)
//	POST /api/v1/tasks/{name}/{id}/complete {"completed": true|false}  (standart true)
//	POST /api/v1/tasks/{name}/{id}/deletion-mark {"deleted": bool}
//
// Topshiriqni AVTOMATIK yaratish — Tengo konvensiyasi emas, hozircha API orqali (masalan tashqi tizim yoki UI).
// "Kimga" maydonlari (assignee, muddat) — foydalanuvchi sxemasidagi oddiy maydonlar (tasks.go metadata izohi).

func (s *Server) lookupTask(name string) (*metadata.TaskDef, error) {
	t, ok := s.reg().Task(name)
	if !ok {
		return nil, fmt.Errorf("%w: task %q sxemada yo'q", storage.ErrNotFound, name)
	}
	return t, nil
}

func (s *Server) findTask(r *http.Request, t *metadata.TaskDef, id string) (storage.Record, error) {
	recs, err := s.Store.Find(r.Context(), storage.Query{
		Table: postgres.TaskTable(t.Name),
		Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}},
	})
	if err != nil {
		return storage.Record{}, fmt.Errorf("task %q: o'qishda xato: %w", t.Name, err)
	}
	if len(recs) == 0 {
		return storage.Record{}, fmt.Errorf("%w: task %q, id=%s", storage.ErrNotFound, t.Name, id)
	}
	return recs[0], nil
}

func (s *Server) handleTaskList(w http.ResponseWriter, r *http.Request) {
	t, err := s.lookupTask(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	q := storage.Query{
		Table:   postgres.TaskTable(t.Name),
		Where:   []storage.Condition{{Column: "deleted", Op: storage.OpEq, Value: false}},
		OrderBy: []string{"id"},
	}
	known := fieldMap(t.HeaderFields)
	known["completed"] = metadata.FieldDef{Name: "completed", Type: metadata.TypeBool}
	if err := applyListFilters(&q, r, known); err != nil {
		writeError(w, err)
		return
	}
	recs, err := s.Store.Find(r.Context(), q)
	if err != nil {
		writeError(w, fmt.Errorf("task %q: o'qishda xato: %w", t.Name, err))
		return
	}
	out := make([]map[string]any, len(recs))
	for i, rec := range recs {
		out[i] = recordJSON(rec)
	}
	writeJSON(w, http.StatusOK, expandCharsList(out, charFieldNames(t.HeaderFields)))
}

func (s *Server) handleTaskGet(w http.ResponseWriter, r *http.Request) {
	t, err := s.lookupTask(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	rec, err := s.findTask(r, t, r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, expandChars(recordJSON(rec), charFieldNames(t.HeaderFields)))
}

func (s *Server) handleTaskCreate(w http.ResponseWriter, r *http.Request) {
	t, err := s.lookupTask(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	raw, err := decodeJSONFields(r)
	if err != nil {
		writeError(w, err)
		return
	}
	for _, f := range t.HeaderFields {
		if _, ok := raw[f.Name]; !ok && len(charFieldNames([]metadata.FieldDef{f})) == 0 { // ПВХ maydoni ixtiyoriy
			writeError(w, missingField(metadata.PermTasks, t.Name, f.Name))
			return
		}
	}
	fields, err := coerceFields(fieldMap(t.HeaderFields), raw)
	if err != nil {
		writeError(w, document.AtObject(err, metadata.PermTasks, t.Name))
		return
	}
	id, err := uuid.NewV7()
	if err != nil {
		writeError(w, err)
		return
	}
	rec := storage.Record{Table: postgres.TaskTable(t.Name), ID: id.String(), Fields: fields}
	if err := s.Store.Insert(r.Context(), rec); err != nil {
		writeError(w, fmt.Errorf("task %q: yozib bo'lmadi: %w", t.Name, err))
		return
	}
	created, err := s.findTask(r, t, id.String())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, expandChars(recordJSON(created), charFieldNames(t.HeaderFields)))
}

func (s *Server) handleTaskUpdate(w http.ResponseWriter, r *http.Request) {
	t, err := s.lookupTask(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	id := r.PathValue("id")
	raw, err := decodeJSONFields(r)
	if err != nil {
		writeError(w, err)
		return
	}
	rawVersion, ok := raw["version"]
	if !ok {
		writeError(w, fmt.Errorf("tana maydoni \"version\" berilmagan (optimistic concurrency uchun majburiy)"))
		return
	}
	delete(raw, "version")
	version, err := parseVersion(rawVersion)
	if err != nil {
		writeError(w, err)
		return
	}
	fields, err := coerceFields(fieldMap(t.HeaderFields), raw)
	if err != nil {
		writeError(w, document.AtObject(err, metadata.PermTasks, t.Name))
		return
	}
	if len(fields) == 0 {
		writeError(w, fmt.Errorf("o'zgartiriladigan hech qanday maydon berilmadi (\"version\"dan tashqari)"))
		return
	}
	if err := s.Store.Update(r.Context(), postgres.TaskTable(t.Name), id, fields, version); err != nil {
		writeError(w, fmt.Errorf("task %q (id=%s): yangilanmadi: %w", t.Name, id, err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setTaskFlag — completed/deleted bayrog'ini o'rnatadi (takroriy chaqiruv xato emas); yangilangan yozuv qaytadi.
func (s *Server) setTaskFlag(w http.ResponseWriter, r *http.Request, column string, value bool) {
	t, err := s.lookupTask(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	id := r.PathValue("id")
	cur, err := s.findTask(r, t, id)
	if err != nil {
		writeError(w, err)
		return
	}
	if v, _ := cur.Fields[column].(bool); v != value {
		version, _ := cur.Fields["version"].(int64)
		if err := s.Store.Update(r.Context(), postgres.TaskTable(t.Name), id, map[string]any{column: value}, version); err != nil {
			writeError(w, fmt.Errorf("task %q (%s): %s: %w", t.Name, id, column, err))
			return
		}
		if cur, err = s.findTask(r, t, id); err != nil {
			writeError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, expandChars(recordJSON(cur), charFieldNames(t.HeaderFields)))
}

func (s *Server) handleTaskComplete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Completed *bool `json:"completed"`
	}
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, err)
			return
		}
	}
	v := true
	if req.Completed != nil {
		v = *req.Completed
	}
	s.setTaskFlag(w, r, "completed", v)
}

func (s *Server) handleTaskDeletionMark(w http.ResponseWriter, r *http.Request) {
	mark, err := decodeDeletionMark(r)
	if err != nil {
		writeError(w, err)
		return
	}
	s.setTaskFlag(w, r, "deleted", mark)
}
