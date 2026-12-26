package metadata

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Reglament ishlari (B28, 2026-12-01; 1C "Регламентные задания", OneBase `scheduled/*.yaml` namunasi):
// jadval bo'yicha ishlov (`kind: processor`) skriptini avtomatik ishga tushiradi. Bazaga ta'siri ishlovning
// o'zidek (ma'lumotnoma elementlari bufer orqali, bitta tranzaksiyada); bajarilish tarixi `irmoq_settings`da.
//
//	kind: scheduled_job
//	name: NightlyCheck
//	synonyms: {ru: "Ночная проверка", ...}
//	schedule: "30 2 * * *"        # cron, 5 maydon: daqiqa soat kun oy hafta_kuni (server mahalliy vaqti)
//	processor: CheckPrices         # kind: processor
//	params: {date: "{{today}}"}    # ishlov parametrlari; {{today}}, {{now}}, {{today|minus_days:N}}, {{today|start_of_month}}
//	action: repost                 # processor örniga (0.59): ketma-ketlikni tiklaş; params yöq
//	enabled: true                  # standart true; ish vaqtida UI'dan o'chirib-yoqiladi
type ScheduledJobDef struct {
	Name      string
	Synonyms  LocalizedString
	Schedule  string
	Cron      *CronSpec
	Processor string
	Action    string // platforma amali (JobActionRepost), Processor örniga
	Params    map[string]any
	Enabled   bool
}

// JobActionRepost - ketma-ketlik buzilgan bölsa hujjatlarni qayta ötkaziş (api/repost.go, repostJob).
const JobActionRepost = "repost"

type rawScheduledJob struct {
	Kind      string            `yaml:"kind"`
	Name      string            `yaml:"name"`
	Synonyms  map[string]string `yaml:"synonyms"`
	Schedule  string            `yaml:"schedule"`
	Processor string            `yaml:"processor"`
	Action    string            `yaml:"action"` // 0.59
	Params    map[string]any    `yaml:"params"`
	Enabled   *bool             `yaml:"enabled"`
}

func parseScheduledJob(el errorList, rj rawScheduledJob) *ScheduledJobDef {
	if !checkObjectName(el, "name", "ScheduledJob", rj.Name) {
		return nil
	}
	j := &ScheduledJobDef{Name: rj.Name, Synonyms: parseSynonyms(el, "synonyms", "ScheduledJob."+rj.Name, rj.Synonyms),
		Schedule: strings.TrimSpace(rj.Schedule), Processor: rj.Processor, Action: rj.Action, Params: rj.Params, Enabled: rj.Enabled == nil || *rj.Enabled}
	if j.Params == nil {
		j.Params = map[string]any{}
	}
	if c, err := ParseCron(j.Schedule); err != nil {
		el.addf("schedule", "ScheduledJob.%s: schedule %q: %v", rj.Name, rj.Schedule, err)
	} else {
		j.Cron = c
	}
	switch {
	case rj.Action == "" && rj.Processor == "":
		el.addf("processor", "ScheduledJob.%s: processor majburiy (yoki action: %s)", rj.Name, JobActionRepost)
	case rj.Action == "":
	case rj.Action != JobActionRepost:
		el.addf("action", "ScheduledJob.%s: action %q nomaʼlum (bor: %s)", rj.Name, rj.Action, JobActionRepost)
	case rj.Processor != "":
		el.addf("processor", "ScheduledJob.%s: processor va action birga berilmaydi", rj.Name)
	case len(rj.Params) > 0:
		el.addf("params", "ScheduledJob.%s: action: %s da params yöq", rj.Name, rj.Action)
	}
	return j
}

func linkScheduledJobs(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.ScheduledJobs) {
		j := reg.ScheduledJobs[name]
		if j.Action != "" {
			continue
		}
		fel := el.withFile(fileOf["ScheduledJob."+name])
		checkProcessorParams(fel, reg, "ScheduledJob."+name, j.Processor, j.Params)
	}
}

// ---------------------------------------------------------------------------
// Cron: 5 maydon (daqiqa 0-59, soat 0-23, kun 1-31, oy 1-12, hafta kuni 0-6, 0 va 7 - yakshanba).
// Har maydon: `*`, `N`, `A-B`, `*/S`, `A-B/S`, vergul bilan ro'yxat. Kun va hafta kuni ikkalasi ham
// cheklangan bo'lsa - birortasi mos kelsa yetarli (Vixie cron qoidasi).
// ---------------------------------------------------------------------------

type CronSpec struct {
	min, hour, dom, month, dow uint64
	domAny, dowAny             bool
}

func ParseCron(s string) (*CronSpec, error) {
	f := strings.Fields(s)
	if len(f) != 5 {
		return nil, fmt.Errorf("5 ta maydon kerak (daqiqa soat kun oy hafta_kuni), %d ta berilgan", len(f))
	}
	c := &CronSpec{}
	var err error
	if c.min, _, err = cronField(f[0], 0, 59); err != nil {
		return nil, fmt.Errorf("daqiqa: %w", err)
	}
	if c.hour, _, err = cronField(f[1], 0, 23); err != nil {
		return nil, fmt.Errorf("soat: %w", err)
	}
	if c.dom, c.domAny, err = cronField(f[2], 1, 31); err != nil {
		return nil, fmt.Errorf("kun: %w", err)
	}
	if c.month, _, err = cronField(f[3], 1, 12); err != nil {
		return nil, fmt.Errorf("oy: %w", err)
	}
	if c.dow, c.dowAny, err = cronField(f[4], 0, 7); err != nil {
		return nil, fmt.Errorf("hafta kuni: %w", err)
	}
	if c.dow&(1<<7) != 0 {
		c.dow |= 1 // 7 = yakshanba = 0
	}
	return c, nil
}

func cronField(s string, lo, hi int) (bits uint64, any bool, err error) {
	any = s == "*"
	for _, part := range strings.Split(s, ",") {
		rng, step := part, 1
		if i := strings.IndexByte(part, '/'); i >= 0 {
			rng = part[:i]
			if step, err = strconv.Atoi(part[i+1:]); err != nil || step < 1 {
				return 0, false, fmt.Errorf("%q: qadam musbat butun son bo'lishi kerak", part)
			}
		}
		a, b := lo, hi
		switch {
		case rng == "*":
		case strings.Contains(rng, "-"):
			x := strings.SplitN(rng, "-", 2)
			if a, err = strconv.Atoi(x[0]); err != nil {
				return 0, false, fmt.Errorf("%q: son emas", part)
			}
			if b, err = strconv.Atoi(x[1]); err != nil {
				return 0, false, fmt.Errorf("%q: son emas", part)
			}
		default:
			if a, err = strconv.Atoi(rng); err != nil {
				return 0, false, fmt.Errorf("%q: son emas", part)
			}
			b = a
			if step > 1 {
				b = hi // "5/15" = 5 dan boshlab har 15
			}
		}
		if a < lo || b > hi || a > b {
			return 0, false, fmt.Errorf("%q: %d..%d oralig'idan tashqarida", part, lo, hi)
		}
		for v := a; v <= b; v += step {
			bits |= 1 << uint(v)
		}
	}
	return bits, any, nil
}

// Match - t (daqiqa aniqligida) jadvalga mos keladimi.
func (c *CronSpec) Match(t time.Time) bool {
	if c.min&(1<<uint(t.Minute())) == 0 || c.hour&(1<<uint(t.Hour())) == 0 || c.month&(1<<uint(t.Month())) == 0 {
		return false
	}
	return c.dayMatch(t)
}

// Next - t dan keyingi birinchi mos daqiqa (t ning o'zi emas); 4 yil ichida topilmasa - nol vaqt.
func (c *CronSpec) Next(t time.Time) time.Time {
	t = t.Truncate(time.Minute).Add(time.Minute)
	end := t.AddDate(4, 0, 0)
	for t.Before(end) {
		if c.month&(1<<uint(t.Month())) == 0 {
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
			continue
		}
		if !c.dayMatch(t) {
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
			continue
		}
		if c.hour&(1<<uint(t.Hour())) == 0 {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, t.Location())
			continue
		}
		if c.Match(t) {
			return t
		}
		t = t.Add(time.Minute)
	}
	return time.Time{}
}

func (c *CronSpec) dayMatch(t time.Time) bool {
	domOK := c.dom&(1<<uint(t.Day())) != 0
	dowOK := c.dow&(1<<uint(t.Weekday())) != 0
	switch {
	case c.domAny && c.dowAny:
		return true
	case c.domAny:
		return dowOK
	case c.dowAny:
		return domOK
	default:
		return domOK || dowOK
	}
}
