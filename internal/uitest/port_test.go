package uitest

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Chrome bu portlarga ulanmaydi (ERR_UNSAFE_PORT, Chromium net/base/port_util.cc). Röyxatda faqat 1024 dan yuqorilari:
// tizim bergan tasodifiy port undan past bölmaydi. Ortiqçasi zarar qilmaydi (4190 va 6679 ni hamma versiya ham rad etmaydi). Windows'da oraliq 1025 dan boşlanişi mumkin, test serveri bir marta 5060 ga tuşgan.
var chromeUnsafePorts = map[int]bool{1719: true, 1720: true, 1723: true, 2049: true, 3659: true, 4045: true, 4190: true,
	5060: true, 5061: true, 6000: true, 6566: true, 6665: true, 6666: true, 6667: true, 6668: true, 6669: true, 6679: true,
	6697: true, 10080: true}

// listenForChrome - Chrome oça oladigan portdagi tinglovçi. Taqiqlangan port kelsa, u boşatilmay turib keyingisi
// olinadi (aks holda tizim öşa portni yana berişi mumkin).
func listenForChrome(listen func() (net.Listener, error)) (net.Listener, error) {
	for range len(chromeUnsafePorts) + 1 {
		l, err := listen()
		if err != nil {
			return nil, err
		}
		if !chromeUnsafePorts[l.Addr().(*net.TCPAddr).Port] {
			return l, nil
		}
		defer l.Close()
	}
	return nil, fmt.Errorf("Chrome oça oladigan port topilmadi")
}

func listenLocal() (net.Listener, error) { return net.Listen("tcp", "127.0.0.1:0") }

// newTestServer - httptest.NewServer, lekin porti Chrome uçun yaroqli.
func newTestServer(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	return newTestServerOn(t, h, listenLocal)
}

func newTestServerOn(t *testing.T, h http.Handler, listen func() (net.Listener, error)) *httptest.Server {
	t.Helper()
	l, err := listenForChrome(listen)
	if err != nil {
		t.Fatal(err)
	}
	ts := &httptest.Server{Listener: l, Config: &http.Server{Handler: h}}
	ts.Start()
	return ts
}

// Tizim taqiqlangan portni bersa ham test serveri brauzerda oçiladi.
func TestChromePort_UnsafeIsSkipped(t *testing.T) {
	n := 0
	ts := newTestServerOn(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }), func() (net.Listener, error) {
		n++
		if n <= 3 { // tizim ketma-ket uç marta taqiqlangan port bergan holat
			for port := range chromeUnsafePorts {
				if l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
					return l, nil
				}
			}
			t.Skip("taqiqlangan portlarning hammasi band")
		}
		return listenLocal()
	})
	defer ts.Close()
	p := newPage(t, ts.URL)
	p.open("/")
	if got := p.str(`document.body.textContent`); got != "ok" || n != 4 {
		t.Errorf("sahifa %q, urinişlar %d (4 kutilgan)", got, n)
	}
}
