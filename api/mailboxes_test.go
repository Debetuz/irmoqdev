package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Kiruvchi pochta (2026-12-18): parol sozlamada, javobda ko'rinmaydi; skript mail.receive bilan o'qiydi.

const mailProcYAML = `kind: processor
name: ReadMail
script_inline: |
  for m in mail.receive("orders", {skip: ["uid-1"]}) {
    log(m.id + " " + m.from + " " + m.subject + " " + len(m.attachments))
  }
`

func mailboxSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"app.yaml":             &fstest.MapFile{Data: []byte("kind: app\nmailboxes:\n  - {name: orders, synonyms: {ru: \"Заказы\"}}\n")},
		"processors/mail.yaml": &fstest.MapFile{Data: []byte(mailProcYAML)},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// fakePOP3 - ikki xatli minimal POP3 server; login orders / s3cret.
func fakePOP3(t *testing.T) int {
	t.Helper()
	mails := []string{
		"From: a@x.uz\r\nSubject: Birinchi\r\n\r\nmatn\r\n",
		"From: Shop <b@x.uz>\r\nSubject: Ikkinchi\r\nContent-Type: multipart/mixed; boundary=B\r\n\r\n--B\r\nContent-Type: text/plain\r\n\r\nsalom\r\n--B\r\nContent-Type: application/pdf; name=a.pdf\r\nContent-Disposition: attachment; filename=a.pdf\r\n\r\n%PDF\r\n--B--\r\n",
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				fmt.Fprint(c, "+OK\r\n")
				user, ok := "", false
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					f := strings.Fields(line)
					switch strings.ToUpper(f[0]) {
					case "USER":
						user = f[1]
						fmt.Fprint(c, "+OK\r\n")
					case "PASS":
						ok = user == "orders" && len(f) > 1 && f[1] == "s3cret"
						if ok {
							fmt.Fprint(c, "+OK\r\n")
						} else {
							fmt.Fprint(c, "-ERR no\r\n")
						}
					case "UIDL", "LIST":
						fmt.Fprint(c, "+OK\r\n")
						for i, m := range mails {
							if f[0] == "UIDL" {
								fmt.Fprintf(c, "%d uid-%d\r\n", i+1, i+1)
							} else {
								fmt.Fprintf(c, "%d %d\r\n", i+1, len(m))
							}
						}
						fmt.Fprint(c, ".\r\n")
					case "RETR":
						n, _ := strconv.Atoi(f[1])
						fmt.Fprint(c, "+OK\r\n"+mails[n-1]+".\r\n")
					case "QUIT":
						fmt.Fprint(c, "+OK\r\n")
						return
					default:
						fmt.Fprint(c, "-ERR\r\n")
					}
				}
			}(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestSQLite_Mailboxes(t *testing.T) {
	runMailboxes(t, testServerSQLiteReg(t, mailboxSchema(t), func() time.Time { return time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC) }, nil))
}

func TestIntegration_Mailboxes(t *testing.T) {
	runMailboxes(t, testServerPostgresReg(t, mailboxSchema(t), func() time.Time { return time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC) }, nil))
}

func runMailboxes(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1"
	run := func() (int, map[string]any) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, base+"/processors/ReadMail/run", map[string]any{"params": map[string]any{}})
		return resp.StatusCode, b
	}
	if code, b := run(); code == http.StatusOK || !strings.Contains(fmt.Sprint(b["error"]), "sozlanmagan") {
		t.Fatalf("sozlanmagan: %d %v", code, b)
	}
	port := fakePOP3(t)
	cfg := map[string]any{"protocol": "pop3", "host": "127.0.0.1", "port": port, "security": "none", "user": "orders", "password": "s3cret"}
	if resp, b := doJSON(t, http.MethodPut, base+"/mailboxes/orders", cfg); resp.StatusCode != http.StatusOK {
		t.Fatalf("put: %d %v", resp.StatusCode, b)
	}
	resp, raw := doJSON(t, http.MethodGet, base+"/mailboxes", nil)
	js, _ := json.Marshal(raw)
	if resp.StatusCode != http.StatusOK || strings.Contains(string(js), "s3cret") || !strings.Contains(string(js), `"password_set":true`) {
		t.Fatalf("get: %s", js)
	}
	if resp, b := doJSON(t, http.MethodPost, base+"/mailboxes/orders/check", nil); resp.StatusCode != http.StatusOK || b["count"] != float64(2) {
		t.Fatalf("check: %d %v", resp.StatusCode, b)
	}
	code, b := run()
	if code != http.StatusOK {
		t.Fatalf("run: %d %v", code, b)
	}
	if logs, _ := json.Marshal(b["log"]); !strings.Contains(string(logs), "uid-2 b@x.uz Ikkinchi 1") || strings.Contains(string(logs), "uid-1") {
		t.Fatalf("log: %s", logs)
	}
	// password: null - saqlangani qoladi; noto'g'ri parol xatosida parol ko'rinmaydi.
	cfg["password"] = nil
	cfg["timeout_sec"] = 5
	if resp, _ := doJSON(t, http.MethodPut, base+"/mailboxes/orders", cfg); resp.StatusCode != http.StatusOK {
		t.Fatal("put null")
	}
	if resp, _ := doJSON(t, http.MethodPost, base+"/mailboxes/orders/check", nil); resp.StatusCode != http.StatusOK {
		t.Fatal("parol saqlanmadi")
	}
	cfg["password"] = "noto-gri-parol"
	doJSON(t, http.MethodPut, base+"/mailboxes/orders", cfg)
	if resp, b := doJSON(t, http.MethodPost, base+"/mailboxes/orders/check", nil); resp.StatusCode == http.StatusOK || strings.Contains(fmt.Sprint(b), "noto-gri-parol") {
		t.Fatalf("noto'g'ri parol: %d %v", resp.StatusCode, b)
	}
	if resp, _ := doJSON(t, http.MethodPut, base+"/mailboxes/yoq", cfg); resp.StatusCode != http.StatusNotFound {
		t.Fatal("e'lon qilinmagan quti 404 bo'lishi kerak")
	}
	cfg["protocol"] = "smtp"
	if resp, _ := doJSON(t, http.MethodPut, base+"/mailboxes/orders", cfg); resp.StatusCode != http.StatusBadRequest {
		t.Fatal("noma'lum protokol 400 bo'lishi kerak")
	}
	if _, meta := doJSON(t, http.MethodGet, base+"/metadata", nil); !strings.Contains(fmt.Sprint(meta["mailboxes"]), "orders") {
		t.Fatalf("metadata: %v", meta["mailboxes"])
	}
}
