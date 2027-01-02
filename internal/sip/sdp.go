package sip

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// offer - qönğiroq qilgan tomon taklif qilgan ovoz kanali.
type offer struct {
	port    int
	payload byte // 0 - PCMU, 8 - PCMA
	dtmf    string
	proto   string
	dir     string
	media   []string // hamma m= qatorlari (ovozdan boşqasi rad etiladi)
	audio   int      // ovoz qatorining örni
	addr    netip.Addr
}

const maxMedia = 16

func parseSDP(body string) (*offer, error) {
	o := &offer{audio: -1, dir: "sendrecv"}
	cur := -1
	rtpmap := map[string]string{}
	var fmts []string
	for _, l := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		if strings.ContainsAny(l, "\r\x00") {
			return nil, fmt.Errorf("SDP da taqiqlangan belgi")
		}
		if strings.HasPrefix(l, "m=") {
			if cur++; cur >= maxMedia {
				return nil, fmt.Errorf("SDP da kanallar juda köp")
			}
			o.media = append(o.media, l[2:])
			f := strings.Fields(l[2:])
			if len(f) >= 4 && f[0] == "audio" && o.audio < 0 && (f[2] == "RTP/AVP" || f[2] == "RTP/AVPF") {
				p, err := strconv.Atoi(f[1])
				if err == nil && p > 0 && p < 65536 {
					o.audio, o.port, o.proto, fmts = cur, p, f[2], f[3:]
				}
			}
			continue
		}
		if cur >= 0 && cur != o.audio {
			continue
		}
		if strings.HasPrefix(l, "c=IN IP4 ") {
			h, _, _ := strings.Cut(strings.TrimSpace(l[9:]), "/")
			if a, err := netip.ParseAddr(h); err == nil && a.Is4() {
				o.addr = a
			}
		}
		switch {
		case strings.HasPrefix(l, "a=rtpmap:"):
			k, v, _ := strings.Cut(l[9:], " ")
			rtpmap[k] = strings.ToLower(v)
		case l == "a=sendonly" || l == "a=recvonly" || l == "a=inactive" || l == "a=sendrecv":
			o.dir = l[2:]
		}
	}
	if o.audio < 0 {
		return nil, fmt.Errorf("oddiy ovoz kanali (RTP/AVP) taklif qilinmagan")
	}
	found := false
	for _, f := range fmts {
		if !found && (f == "0" || f == "8") {
			o.payload = f[0] - '0'
			found = true
		}
		if strings.HasPrefix(rtpmap[f], "telephone-event/8000") {
			o.dtmf = f
		}
	}
	if !found {
		return nil, fmt.Errorf("PCMU yoki PCMA kodeki taklif qilinmagan")
	}
	return o, nil
}

// answer - javob SDP si; version har yangi javobda oşadi (RFC 3264: raqam özgarmasa SDP ham özgarmagan hisoblanadi).
func (o *offer) answer(ip string, port, version int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "v=0\r\no=- 1 %d IN IP4 %s\r\ns=-\r\nc=IN IP4 %s\r\nt=0 0\r\n", version, ip, ip)
	for i, m := range o.media {
		if i != o.audio {
			if f := strings.Fields(m); len(f) >= 4 {
				fmt.Fprintf(&b, "m=%s 0 %s %s\r\n", f[0], f[2], f[3])
			}
			continue
		}
		name, list, extra := "PCMU", strconv.Itoa(int(o.payload)), ""
		if o.payload == 8 {
			name = "PCMA"
		}
		if o.dtmf != "" {
			list += " " + o.dtmf
			extra = fmt.Sprintf("a=rtpmap:%s telephone-event/8000\r\na=fmtp:%s 0-15\r\n", o.dtmf, o.dtmf)
		}
		dir := map[string]string{"sendonly": "recvonly", "recvonly": "sendonly", "inactive": "inactive", "sendrecv": "sendrecv"}[o.dir]
		fmt.Fprintf(&b, "m=audio %d %s %s\r\na=rtpmap:%d %s/8000\r\n%sa=ptime:20\r\na=%s\r\n", port, o.proto, list, o.payload, name, extra, dir)
	}
	return b.String()
}
