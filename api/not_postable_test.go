package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// `posting: false` - server ham ötkazmaydi (avval faqat tugma yaşirinardi).
func notPostableFS(fs fstest.MapFS) {
	namedBatches(fs)
	const head = "\nheader:\n  - {name: note, type: string, length: 50, optional: true}\n"
	fs["documents/memo.yaml"] = &fstest.MapFile{Data: []byte("kind: document\nname: Memo\nposting: false\nscript_inline: |\n  x := 1" + head)}
	// Eʼlonsiz: tugma yöq, lekin dasturlaş yöli oçiq qoladi (eski integratsiyalar).
	fs["documents/plain.yaml"] = &fstest.MapFile{Data: []byte("kind: document\nname: Plain" + head)}
	fs["processors/mk.yaml"] = &fstest.MapFile{Data: []byte("kind: processor\nname: MakeMemo\nscript_inline: |\n  documents.Memo.add({header: {note: \"p\"}, post: true})\n")}
}

func TestSQLite_PostingFalse_ServerRefuses(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteReg(t, repostReg(t, notPostableFS), nil, func(s *Server) { srv = s })
	runPostingFalse(t, newRepostEnv(t, ts, srv), ts)
}

func TestIntegration_PostingFalse_ServerRefuses(t *testing.T) {
	var srv *Server
	ts := testServerPostgresReg(t, repostReg(t, notPostableFS), nil, func(s *Server) { srv = s })
	runPostingFalse(t, newRepostEnv(t, ts, srv), ts)
}

func runPostingFalse(t *testing.T, e *repostEnv, _ *httptest.Server) {
	post := func(name string) (int, map[string]any, map[string]any) {
		t.Helper()
		id := e.create("documents/"+name, map[string]any{"header": map[string]any{"date": "2026-01-15T09:00:00Z"}})
		code, b := e.call("POST", "documents/"+name+"/"+id+"/post", map[string]any{})
		_, doc := e.call("GET", "documents/"+name+"/"+id, nil)
		return code, b, doc
	}
	code, b, doc := post("Memo")
	msg, _ := b["error"].(string)
	head, _ := doc["header"].(map[string]any)
	if code != http.StatusBadRequest || !strings.Contains(msg, "posting: false") || head["posted"] == true {
		t.Fatalf("Memo ötmasligi kerak: %d %v, hujjat %v", code, b, doc)
	}
	if code, b, _ := post("Plain"); code != http.StatusOK {
		t.Fatalf("Plain: %d %v", code, b)
	}
	code, b = e.call("POST", "processors/MakeMemo/run", map[string]any{})
	docs, _ := b["items"].([]any)
	if code != http.StatusOK || len(docs) != 1 {
		t.Fatalf("işlov: %d %v", code, b)
	}
	d := docs[0].(map[string]any)
	if perr, _ := d["post_error"].(string); d["posted"] != false || !strings.Contains(perr, "posting: false") {
		t.Fatalf("işlov hujjati ötmasligi kerak: %v", d)
	}
}
