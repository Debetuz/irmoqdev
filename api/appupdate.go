package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/version"
)

// Konfiguratsiyani yangilash (B50, 2026-12-01; 1C "Обновление конфигурации"). Bazada (irmoq_settings)
// o'rnatilgan konfiguratsiya relizi (`app.yaml` version) saqlanadi:
//
//   - birinchi ishga tushish - joriy reliz yoziladi, ishlovchilar bajarilmaydi;
//   - bazadagi reliz yangiroq - ishga tushish rad etiladi (eski dastur yangi bazani buzmasin, ErrAppDowngrade);
//   - bazadagi reliz eskiroq - (eski, yangi] oralig'idagi yangilash ishlovchilari (`kind: update_handler`)
//     versiya tartibida, har biri BIR MARTA (bajarilgani belgilanadi) va o'z tranzaksiyasida; keyin reliz
//     yangilanadi va "Что нового" uchun eski reliz eslab qolinadi. Belgi işlovçi yozgan narsalar bilan bitta
//     tranzaksiyada (oneTimeRun, 0.67): u saqlanmasa natija ham yöq, qayta urinişda hujjat ikkinçi marta ötmaydi.
//
// Tuzilma migratsiyasi va undan oldingi zaxira - chaqiruvchida (standalone: schema migratsiyasidan oldin).

const (
	settingAppVersion  = "app_version"
	settingUpdatedFrom = "app_updated_from"
)

type oneTimeKey struct{}

// errRunBefore - işlovni şu orada öşa bazadagi boşqa server bajargan: bu nusxasi heç narsa yozmaydi.
var errRunBefore = errors.New("ishlov allaqaçon bajarilgan")

// oneTimeRun - işlov natijasi bazaga faqat bir marta yoziladi: done uning tranzaksiyasi oxirida çaqiriladi.
type oneTimeRun struct {
	done func(context.Context, storage.Tx) error
}

func withOneTimeRun(ctx context.Context, done func(context.Context, storage.Tx) error) context.Context {
	return context.WithValue(ctx, oneTimeKey{}, &oneTimeRun{done: done})
}

// takeOneTime - işlovning bir martalik belgisi; u işga tuşiradigan boşqa işlov va hodisalarga ötmaydi.
func takeOneTime(ctx context.Context) (context.Context, *oneTimeRun) {
	once, _ := ctx.Value(oneTimeKey{}).(*oneTimeRun)
	if once == nil {
		return ctx, nil
	}
	return context.WithValue(ctx, oneTimeKey{}, (*oneTimeRun)(nil)), once
}

// commit - tranzaksiya oxirida: belgi va ötkaziladigan hujjatlarning `unposted/` yozuvlari. Hujjatlar keyin, alohida
// tranzaksiyalarda ötadi va işlov takrorlanmaydi; orada dastur öçsa ularni RestoreUnposted ötkazadi.
func (o *oneTimeRun) commit(ctx context.Context, tx storage.Tx, docs []scriptDoc) error {
	for i, d := range docs {
		if !d.post || requirePostable(d.doc) != nil {
			continue
		}
		docs[i].pending = &unpostedDoc{Token: uuid.NewString(), Version: 1, User: storage.AuditUser(ctx), At: time.Now().UTC(), First: true,
			exObject: exObject{Kind: "document", Object: d.doc.Name, ID: d.id, Fields: map[string]any{metadata.DocumentDateColumn: exportValue(d.header[metadata.DocumentDateColumn])}}}
		if err := docs[i].pending.save(ctx, tx); err != nil {
			return err
		}
	}
	return o.done(ctx, tx)
}

// markOnce - oneTimeRun belgisi: sozlama yozilmagan bölsa yozadi, yozilgan bölsa errRunBefore.
func markOnce(key string) func(context.Context, storage.Tx) error {
	return func(ctx context.Context, tx storage.Tx) error {
		ts, ok := tx.(storage.SettingsStore)
		if !ok {
			return fmt.Errorf("baza tranzaksiya içida sozlama yozmaydi: %s", key)
		}
		if err := storage.GuardSettings(ctx, tx, true); err != nil { // ikkinçi server şu yerda kutadi va belgini köradi
			return err
		}
		if v, _, err := ts.Setting(ctx, key); err != nil || v != "" {
			return cmp.Or(err, errRunBefore)
		}
		return ts.SetSetting(ctx, key, time.Now().UTC().Format(time.RFC3339))
	}
}

// ErrAppDowngrade - baza konfiguratsiyaning yangiroq relizida ishlatilgan.
var ErrAppDowngrade = errors.New("baza konfiguratsiyaning yangiroq relizida ishlatilgan")

// ApplyAppUpdate - ishga tushishda chaqiriladi (standalone, irmoqapi). logf - xabarlar.
func (s *Server) ApplyAppUpdate(ctx context.Context, logf func(string, ...any)) error {
	reg := s.reg()
	ss, ok := s.Store.(storage.SettingsStore)
	if reg.App == nil || reg.App.Version == "" || !ok {
		return nil
	}
	cur := reg.App.Version
	stored, found, err := ss.Setting(ctx, settingAppVersion)
	if err != nil {
		return fmt.Errorf("konfiguratsiya relizi o'qilmadi: %w", err)
	}
	if !found || stored == "" {
		return ss.SetSetting(ctx, settingAppVersion, cur)
	}
	switch c := version.Compare(stored, cur); {
	case c > 0:
		return fmt.Errorf("%w: bazada %s, dasturda %s - dasturni %s yoki yangiroq relizga yangilang; baza o'zgartirilmadi", ErrAppDowngrade, stored, cur, stored)
	case c == 0:
		return nil
	}
	if s.layerError() != "" {
		// Sxema - qatlamsiz asos: qatlamning öz işlovçilari unda yöq, baza esa moslaştirilmagan bölişi mumkin (balansdan
		// taşqari belgilar bazadagiday qoladi). Reliz qatlam tuzatilgaç ("▶" yoki keyingi işga tuşiş) yoziladi.
		logf("DIQQAT: yangi reliz işlovçilari (%s -> %s) konfiguratsiya qatlami tuzatilgandan keyin bajariladi", stored, cur)
		return nil
	}
	handlers := reg.UpdateHandlersBetween(stored, cur)
	if len(handlers) > 0 && s.chartProblems(nil) != nil {
		// Işlovçi yangi belgilarga tayanişi mumkin (bazada ustuni ham yöq): xatosi dasturni oçilmaydigan qilardi, administrator
		// esa sababni Konfiguratorda tuzatişi kerak. Belgilar yozilgan "▶" dan keyin bajariladi (reloadSchema).
		logf("DIQQAT: %d ta yangilaş işlovçisi (%s -> %s) balansdan taşqari belgilar yozilgandan keyin bajariladi", len(handlers), stored, cur)
		return nil
	}
	for _, h := range handlers {
		key := "update_done:" + h.Version + ":" + h.Name
		if v, _, err := ss.Setting(ctx, key); err != nil {
			return fmt.Errorf("yangilash ishlovchisi %s: %w", h.Name, err)
		} else if v != "" {
			continue
		}
		p, ok := reg.Processors[h.Processor]
		if !ok {
			return fmt.Errorf("yangilash ishlovchisi %s: Processor.%s topilmadi", h.Name, h.Processor)
		}
		params, err := resolveJobParams(p, h.Params, s.now())
		if err != nil {
			return fmt.Errorf("yangilash ishlovchisi %s: %w", h.Name, err)
		}
		out, err := s.execProcessor(withOneTimeRun(storage.WithAuditUser(ctx, "update:"+h.Name), markOnce(key)), p, params)
		if errors.Is(err, errRunBefore) {
			continue
		}
		if err != nil {
			return fmt.Errorf("yangilash ishlovchisi %s (%s) xato bilan tugadi, reliz %s da qoldi (keyingi ishga tushishda qayta uriniladi): %w", h.Name, h.Version, stored, err)
		}
		logf("yangilash ishlovchisi %s (%s) bajarildi: %v yaratildi, %v o'zgartirildi", h.Name, h.Version, out["created"], out["updated"])
		if n, _ := out["not_posted"].(int); n > 0 {
			logf("DIQQAT: yangilash ishlovchisi %s: %d ta hujjat ötmadi, ularni tekşirib ötkazing", h.Name, n)
		}
	}
	if err := ss.SetSetting(ctx, settingUpdatedFrom, stored); err != nil {
		return err
	}
	if err := ss.SetSetting(ctx, settingAppVersion, cur); err != nil {
		return err
	}
	logf("konfiguratsiya yangilandi: %s -> %s (%d ta yangilash ishlovchisi)", stored, cur, len(handlers))
	return nil
}

// whatsNew - "Что нового" (B50d): oxirgi yangilashda o'rnatilgan relizlarning `releases/<versiya>.md` matnlari
// (eskidan yangiga). Yangilash bo'lmagan bo'lsa yoki fayllar yo'q bo'lsa - bo'sh.
func (s *Server) whatsNew(ctx context.Context) []map[string]string {
	reg := s.reg()
	ss, ok := s.Store.(storage.SettingsStore)
	if reg.App == nil || reg.App.Version == "" || !ok || s.PackFS == nil {
		return nil
	}
	from, found, err := ss.Setting(ctx, settingUpdatedFrom)
	if err != nil || !found || from == "" {
		return nil
	}
	entries, err := fs.ReadDir(s.PackFS, "releases")
	if err != nil {
		return nil
	}
	type rel struct{ ver, text string }
	var rels []rel
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(n), ".md") {
			continue
		}
		v := strings.TrimSuffix(n, path.Ext(n))
		if version.Compare(v, from) <= 0 || version.Compare(v, reg.App.Version) > 0 {
			continue
		}
		data, err := fs.ReadFile(s.PackFS, "releases/"+n)
		if err != nil || len(data) > 64<<10 {
			continue
		}
		rels = append(rels, rel{v, string(data)})
	}
	sort.Slice(rels, func(i, j int) bool { return version.Compare(rels[i].ver, rels[j].ver) < 0 })
	out := make([]map[string]string, len(rels))
	for i, r := range rels {
		out[i] = map[string]string{"version": r.ver, "text": r.text}
	}
	return out
}
