package api

// Idempotentlik kaliti (B59, 2026-12-01; EIP Idempotent Receiver, DDIA idempotency key).
//
// Yozadigan so'rov `Idempotency-Key: <matn>` sarlavhasi bilan kelsa, kalit va javob asosiy yozuv bilan BITTA
// tranzaksiyada `irmoq_idempotency` ga yoziladi. Shu kalit qayta kelsa (tarmoq uzilib, mijoz qayta yubordi),
// hech narsa yozilmaydi - avvalgi javob qaytadi (`Idempotent-Replayed: true`). Kalit boshqa tana yoki boshqa
// yo'l bilan kelsa - 422 `idempotency_mismatch`. Parallel ikki so'rovdan ikkinchisi kalitni yozolmaydi
// (PRIMARY KEY), uning tranzaksiyasi butunlay bekor bo'ladi va u ham avvalgi javobni oladi.
//
// Qamrov: POST /catalogs/{name}, POST /documents/{name}, /hs/* (yozuvi bor bo'lsa). Sarlavhasiz so'rov
// avvalgidek ishlaydi. Kalit hisob bo'yicha alohida (scope - principal.accountKey), 24 soat saqlanadi.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/Debetuz/irmoqdev/storage"
)

const (
	idemHeader       = "Idempotency-Key"
	idemReplayHeader = "Idempotent-Replayed"
	idemMaxKeyLen    = 255
	idemMaxBody      = 10 << 20
)

// errIdemMismatch — kalit avval boshqa so'rov bilan ishlatilgan (422).
var errIdemMismatch = errors.New("Idempotency-Key avval boshqa so'rov bilan ishlatilgan")

type idemReq struct {
	scope, key, hash string
}

// idemBegin — sarlavha bo'lmasa (nil, true): odatdagi ish. Kalit avval ishlatilgan bo'lsa javobni o'zi yozadi
// va (nil, false) qaytaradi. Aks holda kalit ma'lumoti va true.
func (s *Server) idemBegin(w http.ResponseWriter, r *http.Request) (*idemReq, bool) {
	key := r.Header.Get(idemHeader)
	if key == "" {
		return nil, true
	}
	store, ok := s.Store.(storage.IdempotencyStore)
	if !ok {
		return nil, true // backend qo'llab-quvvatlamaydi - sarlavha e'tiborsiz
	}
	if len(key) > idemMaxKeyLen {
		writeError(w, fmt.Errorf("%s %d belgidan uzun", idemHeader, idemMaxKeyLen))
		return nil, false
	}
	for _, c := range key {
		if c < 0x21 || c > 0x7e {
			writeError(w, fmt.Errorf("%s faqat ko'rinadigan ASCII belgilardan iborat bo'lishi kerak", idemHeader))
			return nil, false
		}
	}
	var body []byte
	if r.Body != nil {
		var err error
		body, err = io.ReadAll(io.LimitReader(r.Body, idemMaxBody+1))
		if err != nil {
			writeError(w, fmt.Errorf("so'rov tanasini o'qib bo'lmadi: %w", err))
			return nil, false
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
	}
	sum := sha256.Sum256(append([]byte(r.Method+" "+r.URL.Path+"\n"), body...))
	q := &idemReq{scope: principalOf(r).accountKey(), key: key, hash: hex.EncodeToString(sum[:])}
	rec, err := store.GetIdempotency(r.Context(), q.scope, q.key)
	if login := principalName(r); err == nil && rec == nil && login != q.scope {
		// 0.63 da scope login edi: yangilaşdan oldin yuborilgan sörov takrorlansa, ikkinçi yozuv paydo bölmasin.
		if rec, err = store.GetIdempotency(r.Context(), login, q.key); rec != nil && rec.Hash != q.hash {
			rec = nil
		}
	}
	if err != nil {
		writeError(w, err)
		return nil, false
	}
	if rec != nil {
		s.idemReplay(w, q, rec)
		return nil, false
	}
	return q, true
}

func (s *Server) idemReplay(w http.ResponseWriter, q *idemReq, rec *storage.IdemRecord) {
	if rec.Hash != q.hash {
		writeError(w, errIdemMismatch)
		return
	}
	w.Header().Set(idemReplayHeader, "true")
	if rec.Body == "" {
		w.WriteHeader(rec.Status)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(rec.Status)
	_, _ = io.WriteString(w, rec.Body)
}

// put — kalit va javobni chaqiruvchining tranzaksiyasida yozadi (commit'dan oldin).
func (q *idemReq) put(ctx context.Context, tx storage.Tx, status int, body any) error {
	itx, ok := tx.(storage.IdempotencyTx)
	if !ok {
		return nil
	}
	raw := ""
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		raw = string(b) + "\n"
	}
	if err := itx.PutIdempotency(ctx, q.scope, q.key, storage.IdemRecord{Hash: q.hash, Status: status, Body: raw}); err != nil {
		return &idemRaceError{err}
	}
	return nil
}

// idemRaceError — kalitni yozib bo'lmadi (parallel so'rov uni birinchi yozdi): tranzaksiya bekor, javob - avvalgisi.
type idemRaceError struct{ err error }

func (e *idemRaceError) Error() string { return "idempotency: " + e.err.Error() }
func (e *idemRaceError) Unwrap() error { return e.err }

// idemFail — xato parallel so'rov poygasidan bo'lsa, saqlangan javobni qaytaradi (true); aks holda false.
func (s *Server) idemFail(w http.ResponseWriter, r *http.Request, q *idemReq, err error) bool {
	var race *idemRaceError
	if q == nil || !errors.As(err, &race) || !errors.Is(err, storage.ErrDuplicate) {
		return false
	}
	rec, gerr := s.Store.(storage.IdempotencyStore).GetIdempotency(r.Context(), q.scope, q.key)
	if gerr != nil || rec == nil {
		return false
	}
	s.idemReplay(w, q, rec)
	return true
}

// inTx — fn'ni bitta tranzaksiyada bajaradi (xatoda Rollback).
func (s *Server) inTx(ctx context.Context, fn func(tx storage.Tx) error) error {
	tx, err := s.Store.BeginTx(ctx)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}
