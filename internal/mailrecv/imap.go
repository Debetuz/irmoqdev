package mailrecv

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

// receiveIMAP - SELECT papka, UID SEARCH, hajm (RFC822.SIZE) yuklashdan oldin, tana - BODY.PEEK[] (\Seen qo'yilmaydi).
// Xatlar o'chirilmaydi. countOnly - faqat kirish va papkadagi xatlar soni (EXISTS).
func receiveIMAP(ctx context.Context, p Profile, opts Options, countOnly bool) ([]Message, error) {
	c, err := dial(ctx, p)
	if err != nil {
		return nil, err
	}
	defer c.close()
	greeting, err := c.readLine()
	if err != nil {
		return nil, fmt.Errorf("IMAP salomlashuvi: %w", err)
	}
	if !strings.HasPrefix(greeting, "* OK") && !strings.HasPrefix(greeting, "* PREAUTH") {
		return nil, fmt.Errorf("IMAP salomlashuvi: %s", serverText(greeting))
	}
	s := &imapSession{c: c}
	if p.Security == "starttls" {
		if _, err := s.run("STARTTLS"); err != nil {
			return nil, fmt.Errorf("STARTTLS: %w", err)
		}
		if err := c.startTLS(p.Host); err != nil {
			return nil, err
		}
	}
	if !strings.HasPrefix(greeting, "* PREAUTH") {
		// LOGIN javobi xato matniga qo'shilmaydi: u kiritilganini takrorlashi mumkin.
		if _, err := s.run("LOGIN", imapString(p.User), imapString(p.Password)); err != nil {
			return nil, fmt.Errorf("server %s kirishini rad etdi (login yoki parol noto'g'ri)", p.User)
		}
	}
	selectLines, err := s.run("SELECT", imapString(imapMailboxName(p.Folder)))
	if err != nil {
		return nil, fmt.Errorf("%s papkasi: %w", p.Folder, err)
	}
	if countOnly {
		_, _ = s.run("LOGOUT")
		return make([]Message, imapExists(selectLines)), nil
	}
	validity, err := imapUIDValidity(selectLines)
	if err != nil {
		return nil, err
	}
	prefix := validity + ":"
	var out []Message
	// SEARCH oqim bilan o'qiladi: xotirada faqat navbatdagi mos UID'lar qismi. Xatlar katta bo'lsa, qismning oxirgi
	// UID'idan keyin davom etiladi - butun quti ro'yxati yuklanmaydi.
	for next := uint64(1); len(out) < opts.Max && next <= 1<<32-1; {
		uids, err := s.searchUIDs(next, opts.Max-len(out), prefix, opts.Skip)
		if err != nil {
			return nil, fmt.Errorf("UID SEARCH: %w", err)
		}
		if len(uids) == 0 {
			break
		}
		for _, n := range uids {
			next = uint64(n) + 1
			uid := strconv.FormatUint(uint64(n), 10)
			sizeLines, err := s.run("UID FETCH " + uid + " (RFC822.SIZE)")
			if err != nil {
				return nil, fmt.Errorf("UID FETCH %s: %w", uid, err)
			}
			if size, ok := imapFetchSize(sizeLines); ok && size > opts.MaxSize {
				continue
			}
			bodyLines, err := s.run("UID FETCH " + uid + " (BODY.PEEK[])")
			if err != nil {
				return nil, fmt.Errorf("UID FETCH %s: %w", uid, err)
			}
			raw := imapFetchBody(bodyLines)
			if raw == nil || int64(len(raw)) > opts.MaxSize {
				continue
			}
			m, err := Parse(raw)
			if err != nil {
				return nil, err
			}
			m.ID = prefix + uid
			out = append(out, m)
			if opts.MarkSeen {
				if _, err := s.run("UID STORE " + uid + ` +FLAGS (\Seen)`); err != nil {
					return nil, fmt.Errorf("UID STORE %s: %w", uid, err)
				}
			}
		}
	}
	_, _ = s.run("LOGOUT")
	return out, nil
}

var (
	imapValidityRe  = regexp.MustCompile(`(?i)\[UIDVALIDITY ([0-9]+)\]`)
	imapExistsRe    = regexp.MustCompile(`(?i)^\* ([0-9]+) EXISTS`)
	imapLiteralTail = regexp.MustCompile(`\{(\d+)\}$`)
	imapSizeRe      = regexp.MustCompile(`(?i)RFC822\.SIZE (\d+)`)
)

func imapExists(lines []imapLine) int {
	for _, l := range lines {
		if m := imapExistsRe.FindStringSubmatch(l.text); m != nil {
			n, _ := strconv.Atoi(m[1])
			return n
		}
	}
	return 0
}

func imapUIDValidity(lines []imapLine) (string, error) {
	var validity string
	for _, l := range lines {
		for _, m := range imapValidityRe.FindAllStringSubmatch(l.text, -1) {
			n, err := strconv.ParseUint(m[1], 10, 32)
			if err != nil || n == 0 {
				return "", errors.New("IMAP papkasining UIDVALIDITY qiymati noto'g'ri")
			}
			v := strconv.FormatUint(n, 10)
			if validity != "" && validity != v {
				return "", errors.New("IMAP papkasining UIDVALIDITY qiymati bir xil emas")
			}
			validity = v
		}
	}
	if validity == "" {
		return "", errors.New("server IMAP papkasining UIDVALIDITY qiymatini bermadi")
	}
	return validity, nil
}

func (s *imapSession) searchUIDs(first uint64, limit int, prefix string, skip map[string]bool) ([]uint32, error) {
	uids := make([]uint32, 0, limit)
	collect := func(uid uint32) {
		if uint64(uid) < first || skip[prefix+strconv.FormatUint(uint64(uid), 10)] {
			return
		}
		// SEARCH tartibiga tayanilmaydi, takrorlar qo'shilmaydi; eng kichik limit ta UID saqlanadi.
		i := sort.Search(len(uids), func(i int) bool { return uids[i] >= uid })
		if i < len(uids) && uids[i] == uid || i >= limit {
			return
		}
		if len(uids) < limit {
			uids = append(uids, 0)
		}
		copy(uids[i+1:], uids[i:len(uids)-1])
		uids[i] = uid
	}
	_, err := s.runWithSearch("UID SEARCH UID "+strconv.FormatUint(first, 10)+":4294967295", collect)
	return uids, err
}

// imapMailboxName - papka nomi "modified UTF-7" da (RFC 3501, 5.1.3).
func imapMailboxName(name string) string {
	var out strings.Builder
	var enc []uint16
	flush := func() {
		if len(enc) == 0 {
			return
		}
		data := make([]byte, 0, 2*len(enc))
		for _, u := range enc {
			data = binary.BigEndian.AppendUint16(data, u)
		}
		out.WriteByte('&')
		out.WriteString(strings.ReplaceAll(base64.RawStdEncoding.EncodeToString(data), "/", ","))
		out.WriteByte('-')
		enc = enc[:0]
	}
	for _, r := range name {
		if r >= 0x20 && r <= 0x7e {
			flush()
			out.WriteRune(r)
			if r == '&' {
				out.WriteByte('-')
			}
		} else {
			enc = utf16.AppendRune(enc, r)
		}
	}
	flush()
	return out.String()
}

// imapArg - buyruq argumenti: qo'shtirnoqdagi satr yoki ASCII bo'lmagan qiymat uchun literal {n}.
type imapArg struct {
	text    string
	literal bool
}

func imapString(s string) imapArg {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return imapArg{text: s, literal: true}
		}
	}
	return imapArg{text: `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`}
}

type imapLine struct {
	text     string
	literals [][]byte
}

type imapSession struct {
	c   *conn
	seq int
}

func (s *imapSession) run(cmd string, args ...imapArg) ([]imapLine, error) {
	return s.runWithSearch(cmd, nil, args...)
}

// runWithSearch - buyruqni yuboradi va o'z tegi bilan javob qatorigacha o'qiydi; tegsiz qatorlar literallari bilan qaytadi.
func (s *imapSession) runWithSearch(cmd string, collect func(uint32), args ...imapArg) ([]imapLine, error) {
	s.seq++
	tag := "A" + strconv.Itoa(s.seq)
	line := tag + " " + cmd
	for _, a := range args {
		if !a.literal {
			line += " " + a.text
			continue
		}
		if err := s.c.writeLine(line + " {" + strconv.Itoa(len(a.text)) + "}"); err != nil {
			return nil, err
		}
		cont, err := s.c.readLine()
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(cont, "+") {
			return nil, errors.New(serverText(cont))
		}
		line = a.text
	}
	if err := s.c.writeLine(line); err != nil {
		return nil, err
	}
	var out []imapLine
	for {
		text, err := s.c.readIMAPLine(collect)
		if err != nil {
			return nil, err
		}
		cur := imapLine{text: text}
		for {
			m := imapLiteralTail.FindStringSubmatch(text)
			if m == nil {
				break
			}
			n, err := strconv.ParseInt(m[1], 10, 64)
			if err != nil || n < 0 || n > MaxSize+maxLine {
				return nil, errors.New("server javobidagi literal hajm chegarasidan oshdi")
			}
			lit, err := s.c.readN(n)
			if err != nil {
				return nil, err
			}
			cur.literals = append(cur.literals, lit)
			if text, err = s.c.readLine(); err != nil {
				return nil, err
			}
			cur.text += " " + text
		}
		if strings.HasPrefix(cur.text, tag+" ") {
			status := strings.TrimPrefix(cur.text, tag+" ")
			if strings.HasPrefix(strings.ToUpper(status), "OK") {
				return out, nil
			}
			return out, errors.New(serverText(status))
		}
		out = append(out, cur)
	}
}

func imapFetchSize(lines []imapLine) (int64, bool) {
	for _, l := range lines {
		if m := imapSizeRe.FindStringSubmatch(l.text); m != nil {
			if n, err := strconv.ParseInt(m[1], 10, 64); err == nil {
				return n, true
			}
		}
	}
	return 0, false
}

func imapFetchBody(lines []imapLine) []byte {
	for _, l := range lines {
		if strings.Contains(strings.ToUpper(l.text), "FETCH") && len(l.literals) > 0 {
			return l.literals[0]
		}
	}
	return nil
}

// readIMAPLine - oddiy qator chegarasi bilan o'qiydi, lekin "* SEARCH" qatorini bufer bo'laklari bo'yicha tahlil qiladi:
// na butun javob, na to'liq UID ro'yxati xotirada to'planmaydi.
func (c *conn) readIMAPLine(collect func(uint32)) (string, error) {
	if collect == nil {
		return c.readLine()
	}
	if err := c.touch(); err != nil {
		return "", err
	}
	chunk, err := c.r.ReadSlice('\n')
	search := len(chunk) >= 8 && strings.EqualFold(string(chunk[:8]), "* SEARCH") &&
		(len(chunk) == 8 || chunk[8] == ' ' || chunk[8] == '\r' || chunk[8] == '\n')
	if !search {
		buf := append([]byte(nil), chunk...)
		for err == bufio.ErrBufferFull {
			chunk, err = c.r.ReadSlice('\n')
			if len(buf)+len(chunk) > maxLine {
				return "", errors.New("server javobining qatori juda uzun")
			}
			buf = append(buf, chunk...)
		}
		if err != nil {
			return "", err
		}
		return strings.TrimRight(string(buf), "\r\n"), nil
	}
	chunk = chunk[8:]
	token := make([]byte, 0, 10)
	emit := func() error {
		if len(token) == 0 {
			return nil
		}
		n, perr := strconv.ParseUint(string(token), 10, 32)
		if perr != nil || n == 0 {
			return errors.New("SEARCH javobida UID noto'g'ri")
		}
		collect(uint32(n))
		token = token[:0]
		return nil
	}
	for {
		for _, b := range chunk {
			if b == ' ' || b == '\r' || b == '\n' {
				if e := emit(); e != nil {
					return "", e
				}
			} else {
				if b < '0' || b > '9' || len(token) == 10 {
					return "", errors.New("SEARCH javobida UID noto'g'ri")
				}
				token = append(token, b)
			}
		}
		if err == nil {
			if e := emit(); e != nil {
				return "", e
			}
			return "* SEARCH", nil
		}
		if err != bufio.ErrBufferFull {
			return "", err
		}
		chunk, err = c.r.ReadSlice('\n')
	}
}
