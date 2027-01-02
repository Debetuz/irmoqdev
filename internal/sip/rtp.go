package sip

import (
	"encoding/binary"
	"errors"
	"math/rand/v2"
	"net"
	"time"

	"github.com/Debetuz/irmoqdev/internal/voice"
)

const (
	// silentStart - narigi tomondan hali birorta paket kelmagan bölsa, ovoz köpi bilan şunça yuboriladi: SDP dagi manzil
	// bizni begona serverga paket yuboruvçiga aylantirmasin.
	silentStart = 5 * time.Second
	// noAudio - şunça vaqt ovoz kelmasa aloqa uzilgan hisoblanadi.
	noAudio = 15 * time.Second
)

// parseRTP - paketdagi ovoz; ok=false - boşqa narsa (DTMF tugmasi, şovqin paketi, buzuq paket).
func parseRTP(pkt []byte, payload byte) (seq uint16, data []byte, ok bool) {
	n := len(pkt)
	if n < 12 || pkt[0]>>6 != 2 || pkt[1]&0x7F != payload {
		return 0, nil, false
	}
	from, to := 12+int(pkt[0]&0x0F)*4, n
	if pkt[0]&0x10 != 0 {
		if from+4 > n {
			return 0, nil, false
		}
		from += 4 + int(binary.BigEndian.Uint16(pkt[from+2:]))*4
	}
	if pkt[0]&0x20 != 0 {
		to -= int(pkt[n-1])
	}
	if from >= to {
		return 0, nil, false
	}
	return binary.BigEndian.Uint16(pkt[2:]), pkt[from:to], true
}

// Read - mijoz ovozini out ga beradi; qönğiroq tugaguniça qaytmaydi.
func (c *Call) Read(out func([]int16)) {
	defer c.t.guard("rtp-read", func() { c.finish(EndPanic) })
	buf := make([]byte, 2048)
	var last uint16
	var port uint16 // oxirgi paket keladigan port; 0 - hali yöq. Boşqa port - boşqa oqim, uning raqamlari alohida
	heard := time.Now()
	for {
		c.rtp.SetReadDeadline(time.Now().Add(time.Second))
		n, src, err := c.rtp.ReadFromUDPAddrPort(buf)
		if c.over() {
			return
		}
		if err == nil {
			c.mu.Lock()
			media, pt := c.media, c.payload
			c.mu.Unlock()
			if from := src.Addr().Unmap(); from == media {
				if seq, data, ok := parseRTP(buf[:n], pt); ok && !(port == src.Port() && int16(seq-last) <= 0 && int16(seq-last) > -100) && c.heardFrom(src, time.Now()) {
					last, port, heard = seq, src.Port(), time.Now()
					c.alive.Store(true)
					pcm := make([]int16, len(data))
					for i, b := range data {
						if pt == 8 {
							pcm[i] = voice.ALawDecode(b)
						} else {
							pcm[i] = voice.ULawDecode(b)
						}
					}
					out(pcm)
					continue
				}
			} else if !c.odd {
				c.odd = true
				c.t.cfg.Log("qönğiroq ovozi kutilmagan manzildan kelyapti (%s, kutilgan %s), olinmadi", from, media)
			}
		} else if errors.Is(err, net.ErrClosed) {
			return
		}
		c.mu.Lock()
		if c.mute { // kutişga qöyilgan yoki operator faqat eşitadi: ovoz kelmasligi tabiiy
			heard = time.Now()
		}
		c.mu.Unlock()
		if time.Since(heard) > noAudio {
			c.Hangup(EndNoAudio)
			return
		}
	}
}

// Write - navbatdagi gapni har 20 ms da bitta paket qilib yuboradi (gap yöq payt - jimlik); qönğiroq tugaguniça qaytmaydi.
// Vaqt mutlaq hisoblanadi: kompyuter sekinlaşsa ham siljimaydi.
func (c *Call) Write(q *voice.Queue) {
	defer c.t.guard("rtp-write", func() { c.finish(EndPanic) })
	pkt := make([]byte, 12+voice.Frame)
	seq, ts, ssrc := uint16(rand.Uint32()), rand.Uint32(), rand.Uint32()
	pkt[0] = 0x80
	binary.BigEndian.PutUint32(pkt[8:], ssrc)
	start := time.Now()
	next := start
	tick := time.NewTimer(0)
	defer tick.Stop()
	for {
		select {
		case <-c.done:
			return
		case <-tick.C:
		}
		if time.Since(next) > 200*time.Millisecond {
			next = time.Now()
		}
		next = next.Add(20 * time.Millisecond)
		tick.Reset(time.Until(next))
		c.mu.Lock()
		to, pt, quiet := c.remote, c.payload, c.quiet
		c.mu.Unlock()
		seq++
		ts += voice.Frame
		if quiet || !c.alive.Load() && time.Since(start) > silentStart {
			continue
		}
		pkt[1] = pt
		binary.BigEndian.PutUint16(pkt[2:], seq)
		binary.BigEndian.PutUint32(pkt[4:], ts)
		for i, s := range q.Take(voice.Frame) {
			if pt == 8 {
				pkt[12+i] = voice.ALawEncode(s)
			} else {
				pkt[12+i] = voice.ULawEncode(s)
			}
		}
		c.rtp.WriteToUDPAddrPort(pkt, to)
	}
}
