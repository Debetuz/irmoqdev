package api

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Konfigurator xabarlari foydalanuvçi tilida (Қ11, O156; AGENTS 63). Javobda `notes` - har qator uçun kod va qiymatlar, matnni
// interfeys `cfg.note_<kod>` dan tuzadi; `note` - avvalgi texnik matn (eski mijoz, jurnal). Xatoda ham şu qatorlar: `info.notes`.

// noteItem - xabarning bir qatori. Code böş - tarjimasi yöq qator, Text şundayligiça körsatiladi.
type noteItem struct {
	Code string         `json:"code,omitempty"`
	Args map[string]any `json:"args,omitempty"`
	Text string         `json:"text"`
}

// mkNote - args: nom, qiymat, nom, qiymat ...
func mkNote(code, text string, args ...any) noteItem {
	n := noteItem{Code: code, Text: text}
	for i := 0; i+1 < len(args); i += 2 {
		if n.Args == nil {
			n.Args = map[string]any{}
		}
		n.Args[args[i].(string)] = args[i+1]
	}
	return n
}

var (
	noteSaved    = mkNote("saved", "Yozildi va sxema TO'G'RI ekani tekshirildi. Kuchga kirishi uchun ▶ (qayta yuklash) bosing.")
	noteCreated  = mkNote("created", "Yangi obyekt yozildi. ▶ (qayta yuklash) bilan kuchga kiradi; kerak bo'lsa bazaga yangi jadval qo'shiladi.")
	noteRestored = mkNote("restored", "Fayllar tiklandi; kuchga kirishi uchun ▶ (qayta yuklash) bosing.")
	noteImported = mkNote("imported", "O'zgarishlar yuklandi; kuchga kirishi uchun ▶ (qayta yuklash) bosing.")
)

// withNotes - javob tanasiga xabarni qöşadi.
func withNotes(body map[string]any, notes ...noteItem) map[string]any {
	lines := make([]string, len(notes))
	for i, n := range notes {
		lines[i] = n.Text
	}
	body["note"], body["notes"] = strings.Join(lines, "\n"), notes
	return body
}

// cfgError - Konfigurator xatosi: sababi foydalanuvçi tilida toʻliq gap (`cfg.note_<kod>`), HTTP kodi err turidan.
type cfgError struct {
	note noteItem
	err  error
}

func (e *cfgError) Error() string { return e.err.Error() }
func (e *cfgError) Unwrap() error { return e.err }

// cfgFail - err'ga foydalanuvçi tilidagi sabab.
func cfgFail(err error, code string, args ...any) error {
	return &cfgError{mkNote(code, err.Error(), args...), err}
}

// schemaDBError - sxema özgarişi bazaga oddiy rejimda qöllanmaydi; plan - buzuvçi rejim nima qilişi.
type schemaDBError struct {
	text string
	plan []migrateChange
}

func (e *schemaDBError) Error() string {
	return fmt.Sprintf("%v: %s%s", errSchemaNeedsDB, e.text, destructivePlan(e.plan))
}
func (e *schemaDBError) Unwrap() error { return errSchemaNeedsDB }

// schemaNotesMax - sxema xatolari va baza özgarişlari soni: qolgani `error` matnida.
const schemaNotesMax = 30

// errorNotes - xatoning foydalanuvçi tilidagi qatorlari.
func errorNotes(err error) (out []noteItem) {
	var ce *cfgError
	var es metadata.SchemaErrors
	var de *schemaDBError
	switch {
	case errors.As(err, &ce):
		return []noteItem{ce.note}
	case errors.As(err, &es):
		for _, e := range es {
			n := noteItem{Text: e.Error()}
			if e.Code != "" {
				n.Code, n.Args = "se_"+e.Code, map[string]any{"file": e.File}
				for k, v := range e.Args {
					n.Args[k] = v
				}
			}
			out = append(out, n)
		}
	case errors.As(err, &de) && len(de.plan) > 0:
		out = append(out, mkNote("db_plan", "Buzuvçi rejimda bajariladi:"))
		out = append(out, changeNotes(de.plan)...)
	}
	if len(out) > schemaNotesMax {
		out = out[:schemaNotesMax]
	}
	return out
}

func changeNotes(cs []migrateChange) []noteItem {
	out := make([]noteItem, len(cs))
	for i, c := range cs {
		code, args := c.Note()
		out[i] = noteItem{Code: "db_" + code, Args: args, Text: c.String()}
	}
	return out
}
