package businesslogic

// Tezlik ölçovi (O89, 1C «Замер производительности» namunasi): debugger asboblaşi ustida - har qator necha marta va qancha
// vaqt işlagan. Skript töxtamaydi, natija bazaga yozilmaydi.
//
// Vaqt qatorning ÖZINIKI: skript funksiyasiga kirilsa, ichki qatorlarniki alohida yoziladi; query.run kabi tayyor
// funksiyalar vaqti çaqirilgan qatorda qoladi. Ölçov o'zgaruvchilarni uzatmaydi - asboblaş yuki kichik va qatorlarga teng.

import (
	"cmp"
	"slices"
	"time"
)

// Meter - ölçov rejimidagi Debugger. prepareDebug uni körsa, matnni özgaruvçilarsiz asboblaydi.
type Meter interface {
	Debugger
	// Resume - skript funksiyasidan çaqirgan qatorga qaytildi: keyingi vaqt unga yoziladi.
	Resume(file string, line int)
	// End - skript matni tugadi: keyingi vaqt heç qaysi qatorga yozilmaydi.
	End()
}

// profileLines - hisobotdagi eng kop qator.
const profileLines = 200

type profileKey struct {
	file string
	line int
}

type profileLine struct {
	count int
	spent time.Duration
	text  string
}

// Profile - bitta ijroning ölçovi. Skript goroutine'idan işlatiladi; hisobot ijro tugagaç öqiladi.
type Profile struct {
	lines map[profileKey]*profileLine
	cur   *profileLine
	since time.Duration
	now   func() time.Duration // profileClock; testlar almaştiradi
}

// NewProfile - böş ölçov.
func NewProfile() *Profile {
	return &Profile{lines: map[profileKey]*profileLine{}, now: profileClock}
}

// Hit - businesslogic.Debugger.
func (p *Profile) Hit(f DebugFrame) error {
	l := p.line(f.File, f.Line)
	if l.text == "" {
		l.text = f.Text()
	}
	if f.First {
		l.count++
	}
	p.switchTo(l)
	return nil
}

// Resume - Meter.
func (p *Profile) Resume(file string, line int) { p.switchTo(p.line(file, line)) }

// End - Meter.
func (p *Profile) End() { p.switchTo(nil) }

func (p *Profile) line(file string, line int) *profileLine {
	k := profileKey{file, line}
	l := p.lines[k]
	if l == nil {
		l = &profileLine{}
		p.lines[k] = l
	}
	return l
}

func (p *Profile) switchTo(l *profileLine) {
	now := p.now()
	if p.cur != nil {
		p.cur.spent += now - p.since
	}
	p.cur, p.since = l, now
}

// ProfileRow - hisobotdagi qator.
type ProfileRow struct {
	File  string `json:"file"` // DebugFile.Name
	Line  int    `json:"line"`
	Count int    `json:"count"`
	Micro int64  `json:"us"`
	Text  string `json:"text"`
}

// ProfileReport - qatorlar, eng uzoq işlagani birinçi.
type ProfileReport struct {
	Total int64        `json:"us"` // skript qatorlaridagi jami vaqt
	Lines []ProfileRow `json:"lines"`
}

// Report - ölçov natijasi. End'dan keyin çaqiriladi.
func (p *Profile) Report() ProfileReport {
	out := ProfileReport{Lines: []ProfileRow{}}
	for k, l := range p.lines {
		us := l.spent.Microseconds()
		out.Total += us
		out.Lines = append(out.Lines, ProfileRow{File: k.file, Line: k.line, Count: l.count, Micro: us, Text: l.text})
	}
	slices.SortFunc(out.Lines, func(a, b ProfileRow) int {
		return cmp.Or(cmp.Compare(b.Micro, a.Micro), cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line))
	})
	if len(out.Lines) > profileLines {
		out.Lines = out.Lines[:profileLines]
	}
	return out
}
