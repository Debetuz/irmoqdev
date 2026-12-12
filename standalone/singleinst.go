package standalone

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Bir nusxa (2026-12-12, mijoz holati: WebView2 yöq kompyuterda dastur brauzerda oçilib, orqada işlab qolardi; har
// bosilganda yangi nusxa - 2 GB xotirali kompyuterda 9 ta nusxa). Endi bitta baza fayli uçun bitta server: ikkinçi
// işga tuşirilgan nusxa işlab turgan serverni topadi, unga oyna (yoki brauzer) oçadi va özi tugaydi.
//
// Qulf - Windows nomli mutex (jarayon tugaganda OT özi böşatadi, eskirib qolmaydi); manzil - baza yonidagi
// `<baza>.addr` fayli (server tayyor bo'lgaç yoziladi, çiqişda öçiriladi).

// instanceKey - baza faylining to'liq yölidan (kiçik harf) qisqa xeş.
func instanceKey(dbPath string) string {
	abs, err := filepath.Abs(dbPath)
	if err != nil {
		abs = dbPath
	}
	s := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(abs))))
	return hex.EncodeToString(s[:10])
}

func instanceAddrFile(dbPath string) string { return dbPath + ".addr" }

// writeInstanceAddr - server tayyor bo'lgaç manzilni yozadi; qaytarilgan funksiya faylni öçiradi.
func writeInstanceAddr(dbPath, addr string) func() {
	f := instanceAddrFile(dbPath)
	if err := os.WriteFile(f, []byte(addr), 0o644); err != nil {
		return func() {}
	}
	return func() { _ = os.Remove(f) }
}

// waitOtherInstance - işlab turgan nusxaning manzilini kutadi (u hali işga tuşayotgan bo'lişi mumkin): fayldagi
// manzil /healthz ga javob bersa qaytaradi, vaqt tugasa bo'ş.
func waitOtherInstance(dbPath string, timeout time.Duration) string {
	cl := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(timeout)
	for {
		if b, err := os.ReadFile(instanceAddrFile(dbPath)); err == nil {
			if addr := strings.TrimSpace(string(b)); addr != "" {
				if resp, err := cl.Get("http://" + loopbackAddr(addr) + "/healthz"); err == nil {
					_ = resp.Body.Close()
					if resp.StatusCode == http.StatusOK {
						return loopbackAddr(addr)
					}
				}
			}
		}
		if time.Now().After(deadline) {
			return ""
		}
		time.Sleep(300 * time.Millisecond)
	}
}
