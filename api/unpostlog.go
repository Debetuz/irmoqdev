package api

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/Debetuz/irmoqdev/storage"
)

// O'tkazishdan chiqarish izi (B60): GET /api/v1/documents/{name}/{id}/unpost-log va GET /api/v1/unpost-log
// (?limit=&offset=). Faqat admin: yozuvlarda o'chirilgan qatorlar to'liq (yashirin maydonlar ham) saqlangan.
func (s *Server) handleUnpostLog(w http.ResponseWriter, r *http.Request) {
	ls, ok := s.Store.(storage.UnpostLogStore)
	if !ok {
		writeJSON(w, http.StatusOK, []storage.UnpostEntry{})
		return
	}
	q := storage.UnpostLogQuery{DocID: r.PathValue("id"), Limit: 100}
	if r.PathValue("id") == "" {
		for k, dst := range map[string]*int{"limit": &q.Limit, "offset": &q.Offset} {
			if v := r.URL.Query().Get(k); v != "" {
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 || (k == "limit" && (n == 0 || n > 1000)) {
					writeError(w, fmt.Errorf("%q noto'g'ri: %q", k, v))
					return
				}
				*dst = n
			}
		}
	}
	list, err := ls.ListUnpostLog(r.Context(), q)
	if err != nil {
		writeError(w, err)
		return
	}
	if list == nil {
		list = []storage.UnpostEntry{}
	}
	writeJSON(w, http.StatusOK, list)
}
