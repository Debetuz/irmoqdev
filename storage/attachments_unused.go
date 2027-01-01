package storage

import (
	"bytes"
	"context"
	"time"
)

// UnusedAttachments - ixtiyoriy interfeys (O167): heç bir yozuvda turmagan fayllar. Forma saqlanmay yopilsa yoki rasm
// almaştirilsa, mazmuni bazada qolib ketadi; idʼsi maydon QIYMATIDA turadi, havola (FK) yöq. Şuning uçun qidiruv sxemaga
// emas, bazaning öziga qaraydi: irmoq_attachments'dan boşqa HAMMA jadvalning hamma matnli ustuni, tarix versiyalari bilan.
// Birorta jadval öqilmasa - xato qaytadi, heç narsa "işlatilmagan" deyilmaydi.
type UnusedAttachments interface {
	// UnusedAttachments - table egasidagi, before'dan oldin yuklangan işlatilmagan fayllar.
	UnusedAttachments(ctx context.Context, table string, before time.Time) ([]Attachment, error)
}

// UnusedSweep - nomzod fayllar: Seen uçragan idʼlarni röyxatdan çiqaradi, oxirida qolgani işlatilmagan.
type UnusedSweep struct{ left map[string]Attachment }

// NewUnusedSweep - list dagi fayllar nomzod (id - defisli UUID matni).
func NewUnusedSweep(list []Attachment) *UnusedSweep {
	s := &UnusedSweep{left: make(map[string]Attachment, len(list))}
	for _, a := range list {
		s.left[string(bytes.ToLower([]byte(a.ID)))] = a
	}
	return s
}

// Done - nomzod qolmadi, qidiruvni davom ettirişga hojat yöq.
func (s *UnusedSweep) Done() bool { return len(s.left) == 0 }

// Left - qolgan (işlatilmagan) fayllar.
func (s *UnusedSweep) Left() []Attachment {
	out := make([]Attachment, 0, len(s.left))
	for _, a := range s.left {
		out = append(out, a)
	}
	return out
}

const uuidLen = 36 // 8-4-4-4-12

// Seen - v içidagi (maydonning özi, JSON yoki uzun matn) UUIDʼlar işlatilgan. Harf kattaligi ahamiyatsiz.
func (s *UnusedSweep) Seen(v []byte) {
	if len(v) < uuidLen || len(s.left) == 0 {
		return
	}
	var id [uuidLen]byte
	for from := 8; from+uuidLen-8 <= len(v); {
		i := bytes.IndexByte(v[from:], '-')
		if i < 0 {
			return
		}
		p := from + i // birinçi defis turişi mumkin bölgan joy
		if p+uuidLen-8 > len(v) {
			return
		}
		from = p + 1
		if v[p+5] != '-' || v[p+10] != '-' || v[p+15] != '-' {
			continue
		}
		for j, c := range v[p-8 : p+uuidLen-8] {
			if c >= 'A' && c <= 'F' {
				c += 'a' - 'A'
			}
			id[j] = c
		}
		delete(s.left, string(id[:]))
	}
}
