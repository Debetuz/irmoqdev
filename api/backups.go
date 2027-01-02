package api

import (
	"errors"
	"net/http"
)

// errBackupsOff — sxemada `kind: app` -> `backup:` yoqilmagan.
var errBackupsOff = errors.New("avtomatik zaxira sozlanmagan (app.yaml: backup: {enabled: true})")

// Avtomatik zaxira nusxalar (2026-12-01, B1; OneBase auto-backup). Faqat admin (authz: ro'yxatda
// yo'q marshrut — admin):
//
//	GET  /api/v1/backups -> {"configured": bool, ...autobackup.Status}
//	POST /api/v1/backups -> darhol zaxira, so'ng holat
func (s *Server) handleBackupsGet(w http.ResponseWriter, r *http.Request) {
	if s.Backups == nil {
		writeJSON(w, http.StatusOK, map[string]any{"configured": false, "files": []any{}})
		return
	}
	st, err := s.Backups.Status()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"configured": true, "dir": st.Dir, "every": st.Every, "keep_last": st.KeepLast,
		"last_at": st.LastAt, "last_error": st.LastError, "last_file": st.LastFile, "next_at": st.NextAt, "files": st.Files,
		"verify_enabled": st.VerifyEnabled, "verified_at": st.VerifiedAt, "verified": st.Verified, "verify_error": st.VerifyError,
		"free_bytes": st.Free, "need_bytes": st.Need, "low_space": st.LowSpace, "uploaded_at": st.UploadedAt, "uploaded": st.Uploaded, "upload_error": st.UploadError})
}

// backupProblems - oxirgi nusxa olinmagan, tekşiruvdan ötmagan yoki S3 ga yuklanmagan: administratorga har sahifada körsatiladi.
func (s *Server) backupProblems(p *principal) []string {
	if s.Backups == nil || (p != nil && !p.Admin) {
		return nil
	}
	return s.Backups.Problems()
}

// publishBackup - zaxira tugadi: oçiq sahifalarda ogohlantiriş çiqadi yoki ketadi (jadval böyiça zaxira tunda bölişi, sahifa esa
// kunlab oçiq turişi mumkin).
func (s *Server) publishBackup() {
	s.live.publish(liveEvent{Type: "backup", Data: map[string]any{"errors": append([]string{}, s.Backups.Problems()...)},
		filter: func(p *principal) bool { return p == nil || p.Admin }})
}

func (s *Server) handleBackupsPost(w http.ResponseWriter, r *http.Request) {
	if s.Backups == nil {
		writeError(w, errBackupsOff)
		return
	}
	if _, err := s.Backups.Now(r.Context()); err != nil {
		writeError(w, err)
		return
	}
	s.handleBackupsGet(w, r)
}
