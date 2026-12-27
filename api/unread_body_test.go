package api

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Tanani öqimaydigan yöl (nomaʼlum manzil, kirilmagan sörov) `Connection: close` da ham javobni yetkazadi. Avval server
// tana öqilmay turib ulanişni yopardi: mijoz javob örniga "ulaniş uzildi" xatosini olişi mumkin edi.
func TestSQLite_UnreadBody_ConnectionClose(t *testing.T) {
	ts := testServerSQLiteReg(t, liveSchema(t), nil, nil)
	addr := strings.TrimPrefix(ts.URL, "http://")
	for _, size := range []int{2, 100 << 10, 2 << 20} {
		body := strings.Repeat("x", size)
		lost := 0
		const n = 60
		var last error
		for range n {
			if err := postAndClose(addr, body); err != nil {
				lost, last = lost+1, err
			}
		}
		if lost > 0 {
			t.Errorf("tana %d bayt: %d sörovdan %d tasida javob yetmadi: %v", size, n, lost, last)
		}
	}
}

// postAndClose - sörovni töliq yuborib, javobni keyin öqiydi.
func postAndClose(addr, body string) error {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	if _, err := fmt.Fprintf(c, "POST /api/v1/yoq HTTP/1.1\r\nHost: %s\r\nConnection: close\r\nContent-Length: %d\r\n\r\n", addr, len(body)); err != nil {
		return err
	}
	time.Sleep(time.Millisecond) // sarlavha va tana alohida paketda
	if _, err := io.WriteString(c, body); err != nil {
		return err
	}
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if _, err := io.ReadAll(resp.Body); err != nil {
		return err
	}
	if resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}
