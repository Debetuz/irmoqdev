package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/storage"
)

// partRevs - dizayner tahrirlaydigan qismlarning belgisi (qism nomi -> qiymat xeşi, böş qism - ""). GET uni `rev` bilan beradi,
// PUT va DELETE qaytarib oladi: faylda şu qism orada özgargan bölsa saqlanmaydi (409 stale_state), boşqa qismlar va izohlar
// xalaqit bermaydi. `rev` yuborilmasa (eski mijoz, skript) tekşirilmaydi.
type partRevs map[string]string

func partRev(v any) string {
	if propEmpty(v) {
		return ""
	}
	raw, err := yaml.Marshal(v)
	if err != nil {
		return "?" // yozib bölmaydigan qiymat: ikkala tomonda ham şu belgi
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}

// topRevs - faylning yuqori kalitlari böyiça belgilar.
func topRevs(doc *yaml.Node, keys ...string) partRevs {
	out := partRevs{}
	for _, k := range keys {
		out[k] = partRev(yamlTopValue(doc, k))
	}
	return out
}

// check - yoziladigan qismlar mijoz körgan holatdami.
func (cur partRevs) check(got partRevs, file string, keys ...string) error {
	if got == nil {
		return nil
	}
	for _, k := range keys {
		if got[k] != cur[k] {
			return fmt.Errorf("%w: %s faylidagi %s siz oçganingizdan keyin özgargan", storage.ErrStaleState, file, k)
		}
	}
	return nil
}

// only - saqlaş javobi uçun faqat yozilgan qismlar. Qolganining yangi belgisi berilmaydi: muharrir ularning eskisini körsatib
// turibdi, yangi belgi bilan keyingi saqlaş boşqa oynadagi özgarişni 409 siz öçirardi.
func (cur partRevs) only(keys ...string) partRevs {
	out := partRevs{}
	for _, k := range keys {
		out[k] = cur[k]
	}
	return out
}

// bodyRevs - DELETE tanasidagi ixtiyoriy {"rev": {...}}.
func bodyRevs(r *http.Request) (partRevs, error) {
	if r.Body == nil {
		return nil, nil
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil, err
	}
	var body struct {
		Rev partRevs `json:"rev"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, fmt.Errorf("so'rov tanasi (JSON) noto'g'ri: %w", err)
	}
	return body.Rev, nil
}
