package mailrecv

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
)

const maxAttachments = 100

// charsets - sarlavha va matn kodirovkalari (UTF-8 va US-ASCII dan tashqari). Faqat bir baytli jadvallar:
// golang.org/x/text/encoding/htmlindex barcha (shu jumladan Osiyo) jadvallarini dasturga qo'shib yuborardi.
var charsets = map[string]encoding.Encoding{
	"windows-1250": charmap.Windows1250, "windows-1251": charmap.Windows1251, "windows-1252": charmap.Windows1252,
	"windows-1253": charmap.Windows1253, "windows-1254": charmap.Windows1254, "windows-1255": charmap.Windows1255,
	"windows-1256": charmap.Windows1256, "windows-1257": charmap.Windows1257, "windows-1258": charmap.Windows1258,
	"cp1251": charmap.Windows1251, "cp1252": charmap.Windows1252, "cp1254": charmap.Windows1254,
	"koi8-r": charmap.KOI8R, "koi8-u": charmap.KOI8U, "ibm866": charmap.CodePage866, "cp866": charmap.CodePage866,
	"iso-8859-1": charmap.ISO8859_1, "latin1": charmap.ISO8859_1, "iso-8859-2": charmap.ISO8859_2,
	"iso-8859-5": charmap.ISO8859_5, "iso-8859-9": charmap.ISO8859_9, "iso-8859-15": charmap.ISO8859_15,
	"macintosh": charmap.Macintosh, "x-mac-cyrillic": charmap.MacintoshCyrillic,
}

func charsetEncoding(name string) (encoding.Encoding, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	name = strings.ReplaceAll(name, "_", "-")
	if strings.HasPrefix(name, "win-") {
		name = "windows-" + strings.TrimPrefix(name, "win-")
	}
	e, ok := charsets[name]
	return e, ok
}

var wordDecoder = &mime.WordDecoder{CharsetReader: func(charset string, input io.Reader) (io.Reader, error) {
	cs := strings.ToLower(strings.TrimSpace(charset))
	if cs == "utf-8" || cs == "utf8" || cs == "us-ascii" {
		return input, nil
	}
	e, ok := charsetEncoding(cs)
	if !ok {
		return nil, fmt.Errorf("kodirovka %q noma'lum", charset)
	}
	return e.NewDecoder().Reader(input), nil
}}

// decodeCharset - matnni Content-Type charset bo'yicha UTF-8 ga o'tkazadi. Noma'lum kodirovka - matn o'zgarishsiz.
func decodeCharset(body []byte, charset string) string {
	cs := strings.ToLower(strings.TrimSpace(charset))
	if cs == "" || cs == "utf-8" || cs == "utf8" || cs == "us-ascii" {
		return string(body)
	}
	e, ok := charsetEncoding(cs)
	if !ok {
		return string(body)
	}
	out, err := e.NewDecoder().Bytes(body)
	if err != nil {
		return string(body)
	}
	return string(out)
}

func decodeTransfer(body []byte, enc string) []byte {
	switch strings.ToLower(strings.TrimSpace(enc)) {
	case "base64":
		clean := strings.Map(func(r rune) rune {
			if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
				return -1
			}
			return r
		}, string(body))
		if out, err := base64.StdEncoding.DecodeString(clean); err == nil {
			return out
		}
		if out, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(clean, "=")); err == nil {
			return out
		}
		return body
	case "quoted-printable":
		if out, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(body))); err == nil {
			return out
		}
		return body
	default:
		return body
	}
}

func decodeHeader(s string) string {
	if d, err := wordDecoder.DecodeHeader(s); err == nil {
		return strings.TrimSpace(d)
	}
	return strings.TrimSpace(s)
}

// Parse - xatning xom matnini (RFC 5322 + MIME) tahlil qiladi.
func Parse(raw []byte) (Message, error) {
	var out Message
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return out, fmt.Errorf("xat tahlil qilinmadi: %w", err)
	}
	h := msg.Header
	out.Subject = decodeHeader(h.Get("Subject"))
	ap := mail.AddressParser{WordDecoder: wordDecoder}
	if a, err := ap.Parse(h.Get("From")); err == nil {
		out.From, out.FromName = a.Address, a.Name
	} else {
		out.From = strings.TrimSpace(h.Get("From"))
	}
	for _, key := range []string{"To", "Cc"} {
		if v := h.Get(key); v != "" {
			if list, err := ap.ParseList(v); err == nil {
				for _, a := range list {
					out.To = append(out.To, a.Address)
				}
			}
		}
	}
	out.MessageID = strings.Trim(strings.TrimSpace(h.Get("Message-Id")), "<>")
	if d, err := h.Date(); err == nil {
		out.Date, out.HasDate = d, true
	}
	body, err := io.ReadAll(msg.Body)
	if err != nil {
		return out, fmt.Errorf("xat tanasi o'qilmadi: %w", err)
	}
	walk(&out, h.Get("Content-Type"), h.Get("Content-Transfer-Encoding"), h.Get("Content-Disposition"), body, 0)
	out.Text, out.HTML = textLines(out.Text), textLines(out.HTML) // CRLF -> LF, oxiridagi bo'sh qatorlarsiz
	return out, nil
}

// walk - birinchi text/plain va text/html qismlarni hamda ilovalarni (attachment yoki fayl nomli matn bo'lmagan qism)
// yig'adi, multipart ichiga rekursiv kiradi (10 darajagacha).
func walk(out *Message, contentType, transfer, disposition string, body []byte, depth int) {
	if depth > 10 {
		return
	}
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType == "" {
		mediaType, params = "text/plain", map[string]string{}
	}
	disp, dparams, _ := mime.ParseMediaType(disposition)
	name := decodeHeader(dparams["filename"])
	if name == "" {
		name = decodeHeader(params["name"])
	}
	if strings.HasPrefix(mediaType, "multipart/") {
		boundary := params["boundary"]
		if boundary == "" {
			return
		}
		mr := multipart.NewReader(bytes.NewReader(body), boundary)
		for {
			part, err := mr.NextRawPart()
			if err != nil {
				return
			}
			pb, err := io.ReadAll(part)
			if err != nil {
				return
			}
			walk(out, part.Header.Get("Content-Type"), part.Header.Get("Content-Transfer-Encoding"),
				part.Header.Get("Content-Disposition"), pb, depth+1)
		}
	}
	isAttachment := strings.EqualFold(disp, "attachment") ||
		(name != "" && mediaType != "text/plain" && mediaType != "text/html") || mediaType == "message/rfc822"
	if isAttachment {
		if len(out.Attachments) >= maxAttachments {
			return
		}
		if name == "" {
			name = fmt.Sprintf("attachment-%d", len(out.Attachments)+1)
		}
		out.Attachments = append(out.Attachments, Attachment{Name: name, ContentType: mediaType, Data: decodeTransfer(body, transfer)})
		return
	}
	switch mediaType {
	case "text/plain":
		if out.Text == "" {
			out.Text = decodeCharset(decodeTransfer(body, transfer), params["charset"])
		}
	case "text/html":
		if out.HTML == "" {
			out.HTML = decodeCharset(decodeTransfer(body, transfer), params["charset"])
		}
	}
}

func textLines(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\r\n")
}
