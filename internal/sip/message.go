// Package sip - SIP operatorga mijoz (O148): robot internet raqam logini bilan röyxatdan ötadi va faqat KIRUVÇI qönğiroqqa
// javob beradi. Ataylab yöq: çiquvçi INVITE, qönğiroqni boşqa raqamga ulaş va telefonlar uçun SIP server - kod bölmasa, xato ham,
// hujum ham pullik raqamga qönğiroq qila olmaydi. Ovoz - G.711 (RTP), transport - UDP. Nima gaplaşişni paket bilmaydi.
package sip

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

// Message - SIP sörovi (Method, URI) yoki javobi (Status).
type Message struct {
	Method, URI string
	Status      int
	Header      map[string][]string // nomlari kiçik harfda, qisqa şakli yoyilgan
	Body        string
}

var compact = map[string]string{"v": "via", "f": "from", "t": "to", "i": "call-id", "m": "contact", "l": "content-length", "c": "content-type"}

// Parse - bitta UDP paketidagi xabar.
func Parse(data []byte) (*Message, error) {
	head, body, _ := strings.Cut(string(data), "\r\n\r\n")
	lines := strings.Split(head, "\r\n")
	p := strings.SplitN(lines[0], " ", 3)
	if len(p) < 3 {
		return nil, fmt.Errorf("birinçi qator notöğri")
	}
	m := &Message{Header: map[string][]string{}, Body: body}
	switch {
	case p[0] == "SIP/2.0":
		n, err := strconv.Atoi(p[1])
		if err != nil || n < 100 || n > 699 {
			return nil, fmt.Errorf("javob kodi notöğri")
		}
		m.Status = n
	case p[2] == "SIP/2.0" && p[0] != "" && p[1] != "":
		m.Method, m.URI = p[0], p[1]
	default:
		return nil, fmt.Errorf("SIP emas")
	}
	last := ""
	for _, l := range lines[1:] {
		if l == "" {
			continue
		}
		// Yolğiz \r yoki \n qolgan qiymat javobimizga köçsa, unga begona sarlavha qöşilardi.
		if strings.ContainsAny(l, "\r\n\x00") {
			return nil, fmt.Errorf("sarlavhada taqiqlangan belgi")
		}
		if (l[0] == ' ' || l[0] == '\t') && last != "" {
			v := m.Header[last]
			v[len(v)-1] += " " + strings.TrimSpace(l)
			continue
		}
		k, v, ok := strings.Cut(l, ":")
		if !ok {
			return nil, fmt.Errorf("sarlavha notöğri")
		}
		k = strings.ToLower(strings.TrimSpace(k))
		if f, ok := compact[k]; ok {
			k = f
		}
		m.Header[k] = append(m.Header[k], strings.TrimSpace(v))
		last = k
	}
	if m.Method != "" {
		for _, k := range []string{"via", "from", "to", "call-id", "cseq"} {
			if m.Get(k) == "" {
				return nil, fmt.Errorf("%s yöq", k)
			}
		}
	}
	return m, nil
}

// Get - sarlavhaning birinçi qiymati.
func (m *Message) Get(k string) string {
	if v := m.Header[k]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// Param - sarlavhaning ;nom=qiymat bölagi (<...> içidagisi emas).
func Param(v, name string) string {
	if i := strings.LastIndex(v, ">"); i >= 0 {
		v = v[i+1:]
	}
	_, rest, _ := strings.Cut(v, ";")
	for _, p := range strings.Split(rest, ";") {
		k, x, _ := strings.Cut(strings.TrimSpace(p), "=")
		if strings.EqualFold(k, name) {
			return x
		}
	}
	return ""
}

// URIOf - sarlavhadagi manzil: "Ali" <sip:1@x>;tag=2 -> sip:1@x.
func URIOf(v string) string {
	if _, r, ok := strings.Cut(v, "<"); ok {
		u, _, _ := strings.Cut(r, ">")
		return u
	}
	u, _, _ := strings.Cut(v, ";")
	return strings.TrimSpace(u)
}

// userOf - sip:nom@manzil dagi nom; @ yöq bölsa böş.
func userOf(uri string) string {
	if _, r, ok := strings.Cut(uri, ":"); ok {
		uri = r
	}
	name, _, ok := strings.Cut(uri, "@")
	if !ok {
		return ""
	}
	name, _, _ = strings.Cut(name, ";")
	return name
}

var phoneRe = regexp.MustCompile(`^\+?[0-9]{7,15}$`)

// numberOf - sip:+99890...@host;user=phone yoki tel:+99890... dagi raqam; raqam bölmasa "".
func numberOf(uri string) string {
	if _, r, ok := strings.Cut(uri, ":"); ok {
		uri = r
	}
	uri, _, _ = strings.Cut(uri, "@")
	uri, _, _ = strings.Cut(uri, ";")
	uri = strings.NewReplacer("%2B", "+", "%2b", "+", "-", "", ".", "", " ", "", "(", "", ")", "").Replace(uri)
	if !phoneRe.MatchString(uri) {
		return ""
	}
	return uri
}

// tail - raqamning oxirgi 9 xonasi: mamlakat kodi bilan va usiz yozilgani teng hisoblanadi.
func tail(s string) string {
	d := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
	return d[max(0, len(d)-9):]
}

func md5hex(s string) string { h := md5.Sum([]byte(s)); return hex.EncodeToString(h[:]) }

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func digestParams(v string) map[string]string {
	out := map[string]string{}
	v = strings.TrimSpace(v)
	if len(v) < 7 || !strings.EqualFold(v[:7], "digest ") {
		return out
	}
	v = v[7:]
	for v != "" {
		k, rest, ok := strings.Cut(v, "=")
		if !ok {
			break
		}
		k = strings.ToLower(strings.Trim(k, " ,\t"))
		rest = strings.TrimLeft(rest, " ")
		if strings.HasPrefix(rest, `"`) {
			x, r, _ := strings.Cut(rest[1:], `"`)
			out[k], v = x, r
		} else {
			x, r, _ := strings.Cut(rest, ",")
			out[k], v = strings.TrimSpace(x), r
		}
	}
	return out
}

// response - sörovga javob matni. Via ga paket haqiqatda kelgan manzil yoziladi (rport).
func response(m *Message, src netip.AddrPort, code int, reason, toTag, extra, body string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "SIP/2.0 %d %s\r\n", code, reason)
	for i, v := range m.Header["via"] {
		if i == 0 {
			top, rest, more := strings.Cut(v, ",")
			var keep []string
			for _, p := range strings.Split(top, ";") {
				k, _, _ := strings.Cut(strings.TrimSpace(p), "=")
				if !strings.EqualFold(k, "rport") && !strings.EqualFold(k, "received") {
					keep = append(keep, p)
				}
			}
			v = fmt.Sprintf("%s;received=%s;rport=%d", strings.Join(keep, ";"), src.Addr(), src.Port())
			if more {
				v += "," + rest
			}
		}
		b.WriteString("Via: " + v + "\r\n")
	}
	for _, v := range m.Header["record-route"] {
		b.WriteString("Record-Route: " + v + "\r\n")
	}
	to := m.Get("to")
	if toTag != "" && Param(to, "tag") == "" {
		to += ";tag=" + toTag
	}
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nCall-ID: %s\r\nCSeq: %s\r\nUser-Agent: %s\r\n%sContent-Length: %d\r\n\r\n%s",
		m.Get("from"), to, m.Get("call-id"), m.Get("cseq"), agent, extra, len(body), body)
	return b.String()
}

const (
	agent = "IRMOQ"
	allow = "Allow: INVITE, ACK, CANCEL, BYE, OPTIONS\r\n"
)
