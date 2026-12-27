package api

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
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
	out := make([]unpostEntryJSON, len(list))
	sources := s.movementSources()
	for i, e := range list {
		out[i] = unpostEntryJSON{UnpostEntry: e, Sources: map[string]movementSource{}}
		for tbl, rows := range e.Rows {
			src, ok := sources[tbl]
			if !ok {
				continue // registr sxemadan olib tashlangan: UI jadval nomini ko'rsatadi
			}
			out[i].Sources[tbl] = src
			if src.Group != "ledgers" {
				continue
			}
			for _, row := range rows {
				for _, col := range []string{"subconto_dt", "subconto_ct"} {
					if _, ok := row[col].(string); ok {
						row[col] = parseSubconto(row[col])
					}
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// unpostEntryJSON - iz yozuvi va undagi jadvallar qaysi registrga tegishliligi (UI registr nomi va ustunlarini oladi).
type unpostEntryJSON struct {
	storage.UnpostEntry
	Sources map[string]movementSource `json:"sources"`
}

// movementSource - metadata guruhi ("registers", "info_registers", "ledgers", "calc_registers") va obyekt nomi.
type movementSource struct {
	Group string `json:"group"`
	Name  string `json:"name"`
}

func (s *Server) movementSources() map[string]movementSource {
	out := map[string]movementSource{}
	for n := range s.reg().Registers {
		out[postgres.RegisterTable(n)] = movementSource{"registers", n}
	}
	for n := range s.reg().InformationRegisters {
		out[postgres.InfoRegisterTable(n)] = movementSource{"info_registers", n}
	}
	for n := range s.reg().AccountingRegisters {
		out[postgres.LedgerTable(n)] = movementSource{"ledgers", n}
	}
	for n := range s.reg().CalculationRegisters {
		out[postgres.CalcRegisterTable(n)] = movementSource{"calc_registers", n}
	}
	return out
}
