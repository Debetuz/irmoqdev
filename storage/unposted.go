package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Vaqtinça bekor qilingan, qayta ötkazilişi kerak hujjatlar ikki joyda turadi (api/unposted.go, api/repost.go): amalning öz
// yozuvi va qayta ötkaziş navbati. Kalitlar şu yerda, çunki davr yopilişi (posting/closecheck.go) ham ularni köradi.
const (
	SettingUnpostedPrefix = "unposted/" // unposted/<Hujjat>/<id>
	SettingRepostQueue    = "repost_queue"
)

// ErrUnpostedInPeriod - yopilayotgan davrda qayta ötkazilişi kerak hujjat ötkazilmay turibdi.
var ErrUnpostedInPeriod = errors.New("davrda ötkazilmay qolgan hujjat bor")

// AwaitingPost - qayta ötkazilişini kutayotgan hujjatlar. Ular orasida allaqaçon ötkazilgani, öçirilgani yoki sanasi surilgani
// bölişi mumkin: hujjatning hozirgi holatini çaqiruvçi tekşiradi. Yozuvlar navbatdan OLDIN öqiladi: yozuv navbatga bitta
// tranzaksiyada almaşadi, teskari tartibda hujjat ikkala öqişdan ham tuşib qolardi.
func AwaitingPost(ctx context.Context, store any) ([]DocKey, error) {
	ss, ok := store.(SettingsStore)
	if !ok {
		return nil, nil
	}
	r, ok := store.(interface {
		Find(ctx context.Context, q Query) ([]Record, error)
	})
	if !ok {
		return nil, fmt.Errorf("bu ombor sozlamalarni öqiy olmaydi: %T", store)
	}
	recs, err := r.Find(ctx, Query{Table: SettingsTable, Where: []Condition{{Column: "key", Op: OpContains, Value: SettingUnpostedPrefix}}})
	if err != nil {
		return nil, err
	}
	var out []DocKey
	for _, rec := range recs {
		key, _ := rec.Fields["key"].(string)
		value, _ := rec.Fields["value"].(string)
		rest, ok := strings.CutPrefix(key, SettingUnpostedPrefix)
		doc, id, found := strings.Cut(rest, "/")
		if ok && found && value != "" {
			out = append(out, DocKey{Doc: doc, ID: id})
		}
	}
	v, _, err := ss.Setting(ctx, SettingRepostQueue)
	if err != nil || v == "" {
		return out, err
	}
	var q struct {
		Items []struct {
			Doc  string `json:"doc"`
			ID   string `json:"id"`
			Done bool   `json:"done"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(v), &q); err != nil {
		return nil, fmt.Errorf("qayta ötkaziş navbati buzilgan: %w", err)
	}
	for _, it := range q.Items {
		if !it.Done { // Done - foydalanuvçi hal qilgan
			out = append(out, DocKey{Doc: it.Doc, ID: it.ID})
		}
	}
	return out, nil
}
