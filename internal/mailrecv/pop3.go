package mailrecv

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// receivePOP3 - UIDL ("allaqachon olingan" kaliti), LIST (yuklashdan oldin hajm), RETR (xatning o'zi). DELE yuborilmaydi.
// countOnly - faqat kirish va xatlar soni (natija - shuncha bo'sh Message).
func receivePOP3(ctx context.Context, p Profile, opts Options, countOnly bool) ([]Message, error) {
	c, err := dial(ctx, p)
	if err != nil {
		return nil, err
	}
	defer c.close()
	if _, err := c.pop3Status(); err != nil {
		return nil, fmt.Errorf("POP3 salomlashuvi: %w", err)
	}
	if p.Security == "starttls" {
		if err := c.pop3Cmd("STLS"); err != nil {
			return nil, fmt.Errorf("STLS: %w", err)
		}
		if err := c.startTLS(p.Host); err != nil {
			return nil, err
		}
	}
	if err := c.pop3Cmd("USER " + p.User); err != nil {
		return nil, fmt.Errorf("server %s loginini rad etdi: %w", p.User, err)
	}
	// PASS javobi xato matniga qo'shilmaydi: ba'zi serverlar unda kiritilganini takrorlaydi.
	if err := c.writeLine("PASS " + p.Password); err != nil {
		return nil, err
	}
	if _, err := c.pop3Status(); err != nil {
		return nil, fmt.Errorf("server %s kirishini rad etdi (login yoki parol noto'g'ri)", p.User)
	}
	uidls, err := c.pop3Multi("UIDL")
	if err != nil {
		return nil, fmt.Errorf("UIDL: %w", err)
	}
	if countOnly {
		_ = c.writeLine("QUIT")
		return make([]Message, len(uidls)), nil
	}
	sizes := map[string]int64{}
	if lines, err := c.pop3Multi("LIST"); err == nil {
		for _, l := range lines {
			if f := strings.Fields(l); len(f) >= 2 {
				if n, err := strconv.ParseInt(f[1], 10, 64); err == nil {
					sizes[f[0]] = n
				}
			}
		}
	}
	var out []Message
	for _, l := range uidls {
		if len(out) >= opts.Max {
			break
		}
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		num, uid := f[0], f[1]
		if opts.Skip[uid] {
			continue
		}
		if size, ok := sizes[num]; ok && size > opts.MaxSize {
			continue
		}
		lines, err := c.pop3Multi("RETR " + num)
		if err != nil {
			return nil, fmt.Errorf("RETR %s: %w", num, err)
		}
		raw := []byte(strings.Join(lines, "\r\n") + "\r\n")
		if int64(len(raw)) > opts.MaxSize {
			continue
		}
		m, err := Parse(raw)
		if err != nil {
			return nil, err
		}
		m.ID = uid
		out = append(out, m)
	}
	_ = c.writeLine("QUIT")
	return out, nil
}

// pop3Status - bir qatorli javob: +OK - muvaffaqiyat, -ERR - xato.
func (c *conn) pop3Status() (string, error) {
	line, err := c.readLine()
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(line, "+OK") {
		return line, nil
	}
	return "", errors.New(serverText(strings.TrimPrefix(line, "-ERR")))
}

func (c *conn) pop3Cmd(cmd string) error {
	if err := c.writeLine(cmd); err != nil {
		return err
	}
	_, err := c.pop3Status()
	return err
}

// pop3Multi - ko'p qatorli javob "." qatorigacha; ".." bilan boshlangan qatorning birinchi nuqtasi olib tashlanadi.
func (c *conn) pop3Multi(cmd string) ([]string, error) {
	if err := c.pop3Cmd(cmd); err != nil {
		return nil, err
	}
	var lines []string
	total := 0
	for {
		line, err := c.readLine()
		if err != nil {
			return nil, err
		}
		if line == "." {
			return lines, nil
		}
		if strings.HasPrefix(line, "..") {
			line = line[1:]
		}
		total += len(line) + 2
		if int64(total) > MaxSize+maxLine {
			return nil, errors.New("server javobi hajm chegarasidan oshdi")
		}
		lines = append(lines, line)
	}
}
