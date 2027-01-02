package api

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Baza zaxira nusxadan tiklangandan keyingi almaşuv (M2, 2027-01-01).
//
// Tiklangan baza ikki narsani unutadi: narigi bazadan nusxadan keyin olganini (narigi baza uni tasdiqlangan deb biladi va qayta
// yubormaydi) va öz jurnalining nusxadan keyingi raqamlarini (yangi özgarişlar eski raqamlarni qayta oladi, narigi baza ularni
// "eski xabar" deb taşlaydi). Ikkalasi ham xatosiz bölardi: bazalar jimgina ajralib qolardi.
//
//   - Sezişi: har xabar va javobda After - yuboruvçi tasdiq olgan raqam - boradi. U biz olgan raqamdan katta bölsa yoki narigi
//     baza biz yubormagan raqamni olganini aytsa, biz tiklanganmiz. `-restore` buni bazaga özi yozib qöyadi (SettingRestored).
//     Qayta işlatilgan raqam biz yuborganimizdan oşmasa, buni raqam aytmaydi: narigi baza uni qaysi xabardan olganini ham bildiradi
//     (ReceivedAt), bizda esa şu raqamli xabarlar qaçon tuzilgani turadi (foreign). Eski platformada - faqat sinxronlaş javobi (exchangeAnswer).
//   - Jurnal davri (Log): tiklangan baza yangi davr oçadi. Narigi baza yangi davrni körib eski raqamni unutadi; eski davrda
//     tuzilib faylda qolgan xabar endi qabul qilinmaydi.
//   - Tartib: tiklangan baza (Restored) avval narigi bazadan TÖLIQ xabar oladi va şungaça obyekt yubormaydi: nusxadagi eski
//     mazmun narigi bazaning yangisini bosib ketardi. Nusxadan keyin şu yerda kiritilgani jurnalda, u keyingi xabarda ketadi;
//     narigi bazaniki bilan uçraşsa odatdagi qoida işlaydi va yozuvi qoladi (exchange_center.go).
//   - Ikkala baza ham tiklangan: bittasi birinçi yuboradi, lekin nusxasi eskiroq bölsa narigisidagi yangi mazmun qoladi (compare).

// exPeer - yuboruvçining qabul qiluvçi haqidagi holati: xabarda (exMessage) va javobda (exResult) boradi.
type exPeer struct {
	After *int64 `json:"after,omitempty"` // qabul qiluvçi tasdiqlagan raqam: xabar şundan keyingisi; nil - eski platforma
	// AfterStart - After ni qabul qiluvçi tasdiqlamagan: u yuboruvçi tugunni oçgandagi jurnal oxiri.
	AfterStart bool  `json:"after_start,omitempty"`
	Log        int64 `json:"log,omitempty"`      // yuboruvçi jurnalining davri
	PeerLog    int64 `json:"peer_log,omitempty"` // yuboruvçi biladigan qabul qiluvçi davri: tasdiqlari şu davr raqamlari
	Restored   bool  `json:"restored,omitempty"` // yuboruvçi tiklangan, töliq xabar kutyapti
	// ReceivedAt - yuboruvçi bizdan olgan oxirgi raqam (received) qaysi xabarimizdan: u tuzilgan payt, bizning soatimiz. nil - nomaʼlum.
	ReceivedAt *time.Time `json:"received_at,omitempty"`
}

// exSent - bitta raqamda tugagan tasdiqlanmagan xabarlar tuzilgan paytlar. Ikki serverning soati farq qilişi mumkin, şuning uçun oraliq
// emas, har birining aniq payti (At) turadi. Undan eskilari First-Last oraliğiga qöşiladi.
type exSent struct {
	Upto  int64       `json:"upto"`
	At    []time.Time `json:"at,omitempty"`
	First time.Time   `json:"first,omitzero"`
	Last  time.Time   `json:"last,omitzero"`
}

func (x *exSent) add(at time.Time) {
	if x.At = append(slices.Clone(x.At), at); len(x.At) <= exchangeTimesLimit {
		return
	}
	old := x.At[0]
	x.At = x.At[1:]
	if x.First.IsZero() || old.Before(x.First) {
		x.First = old
	}
	if old.After(x.Last) {
		x.Last = old
	}
}

func (x exSent) has(at time.Time) bool {
	return slices.ContainsFunc(x.At, at.Equal) || !x.First.IsZero() && !at.Before(x.First) && !at.After(x.Last)
}

// Tasdiqlanmagan raqamlar va har biridagi aniq paytlar çegarasi: javob bermaydigan tugun holatni kattalaştiravermaydi.
const (
	exchangeSentLimit  = 200
	exchangeTimesLimit = 10
)

// sent - tuzilgan xabarni eslab qoladi. SentUpto özgarişidan OLDIN çaqiriladi.
func (n *exNode) sent(msg *exMessage) {
	if msg.Upto <= n.AckedUpto {
		return
	}
	if len(n.Sent) == 0 && n.SentUpto > n.AckedUpto { // ularni eski platforma yuborgan: qaçonligi yozilmagan
		n.SentKnown = n.SentUpto
	}
	list := slices.Clone(n.Sent)
	i := slices.IndexFunc(list, func(x exSent) bool { return x.Upto == msg.Upto })
	if i < 0 {
		i, list = len(list), append(list, exSent{Upto: msg.Upto})
	}
	list[i].add(msg.Created)
	if len(list) > exchangeSentLimit {
		n.SentKnown = max(n.SentKnown, list[0].Upto)
		list = list[1:]
	}
	n.Sent = list
}

// foreign - tugun olgan received raqami bizning hozirgi jurnalimizniki emas: bunday raqamli xabarni biz at paytida tuzmaganmiz. Demak
// şu baza eski nusxadan tiklangan va raqam qayta işlatilgan.
func (n *exNode) foreign(received int64, at *time.Time) bool {
	if at == nil || len(n.Sent) == 0 || received <= max(n.AckedUpto, n.SentKnown) {
		return false
	}
	return !slices.ContainsFunc(n.Sent, func(x exSent) bool { return x.Upto == received && x.has(*at) })
}

func (n *exNode) peer() exPeer {
	after := n.AckedUpto
	return exPeer{After: &after, AfterStart: n.AckedStart, Log: n.Log, PeerLog: n.PeerLog, Restored: n.Restored, ReceivedAt: n.ReceivedAt}
}

// restored - şu baza eski nusxadan tiklangan: yangi jurnal davri, narigi bazadan töliq xabar kutiladi.
func (n *exNode) restored(known int64) {
	// Tasodifiy qism: bitta nusxadan ikki marta tiklansa, soat esa undagi davrdan orqada bölsa ham davrlar har xil bölsin.
	n.Log = max(time.Now().UnixMicro(), n.Log+1, known+1) + rand.Int64N(1_000_000)
	n.Restored, n.GotFull, n.SentUpto, n.Sent, n.SentKnown = true, false, n.AckedUpto, nil, 0
}

// meet - narigi bazaning holati bizdagisi bilan solişturiladi. part - After dan keyingi özgarişlar xabari (töliq emas). first -
// ikkala baza ham tiklangan bölsa biz birinçi yuboramiz, aks holda ikkalasi bir-birini kutardi. old - x bizga maʼlum davrdan oldin
// tuzilgan: undagi heç narsa qabul qilinmaydi.
func (n *exNode) meet(x exPeer, received int64, part, first bool) (old bool) {
	if x.After == nil {
		return false
	}
	if x.Log < n.PeerLog {
		return true
	}
	behind := false
	if x.Log > n.PeerLog { // narigi baza tiklangan: biz olganimiz endi uning After raqamigaça
		had := n.ReceivedUpto + n.Drift
		behind = had > 0 && had < *x.After && !x.AfterStart // u yuborib tasdiq olgani bizda yöq: biz ham eskiroq nusxadan
		n.PeerLog, n.ReceivedUpto, n.ReceivedAt, n.Drift, n.FullPending = x.Log, *x.After, nil, had-*x.After, true
		n.GotFull = n.GotFull && !x.AfterStart // tugun qayta oçilgan: oldingi töliq xabar hisobga ötmaydi, u yangisini yuborsin
		// Uçraşuv yozuvlari ham ikki tomonga qaytadan: nusxada yöq bölişi mumkin, borini qabul qiluvçi id böyiça taşlaydi.
		n.MetAcked, n.MetReceived = 0, 0
	}
	// Narigi baza bizning keyingiroq davrimizni biladi: ikkinçi marta tiklanganmiz (tiklaş tugamagan bölsa ham yangi davr kerak,
	// aks holda u sörovimizni eskirgan deb taşlayveradi).
	lost := behind || x.PeerLog == n.Log && (received > n.SentUpto || n.foreign(received, x.ReceivedAt)) || part && *x.After > n.ReceivedUpto
	if x.PeerLog > n.Log || lost && !n.Restored {
		n.restored(x.PeerLog)
	}
	if first && n.Restored && x.Restored && x.PeerLog == n.Log { // PeerLog: x bizning tiklanganimizdan keyin tuzilgan, oldingisidan qolgani emas
		n.Restored, n.FullPending = false, true
	}
	return false
}

// compare - both: ikkala baza ham tiklangan, msg - birinçi yuboruvçining töliq xabari. Nusxalar har xil vaqtniki bölişi mumkin, qaysi
// biri eskiroqligini raqamlar aytadi: yuboruvçi bizning jurnalimizdan haqiqatan olgani (Received+Drift) va biz uning tasdig'i deb bilgan
// raqam (AckedUpto). Yozuvlarning özi aytolmaydi: tasdiqlangani jurnaldan öçirilgan (purgeExchangeChanges).
//
//   - older - unda After dan keyingi öz tahrirlaridan boşqa bizda yöq narsa yöq: boşqa farqlarda yangisi bizdagisi.
//   - lost - u bizning tasdiqlangan özgarişlarimizni yöqotgan: qaysilari ekani maʼlum emas, almaştirilgan mazmun yozuvda qoladi.
//
// Bitta baza tiklangan bölsa solişturilmaydi: unda qoldirilgan mazmun narigi bazaga qayta ketmaydi (töliq xabar faqat bir tomonlama), `-restore`
// belgisiz nusxada raqamlar tasodifan mos kelsa bazalar jimgina ajralib qolardi.
func (n *exNode) compare(msg *exMessage) (both, older, lost bool) {
	if !msg.Full || msg.ReceivedFull || msg.Log == 0 || msg.After == nil || !n.FullPending {
		return false, false, false
	}
	has := msg.Received + msg.Drift
	return true, has <= n.AckedUpto && n.ReceivedUpto+n.Drift >= *msg.After, has < n.AckedUpto
}

// knows - x ni tuzgan baza bizning hozirgi jurnal davrimizni biladi: tasdig'i şu davrniki, töliq xabari tiklangandan keyingi.
func (n *exNode) knows(x exPeer) bool { return x.After == nil || x.PeerLog == n.Log }

// ackSince - checked tugun holatida tekşirilgan tasdiqni qabul qiladi. Orada boşqa server yangi davrni yozgan bölsa tasdiq eskisiniki:
// u narigi bazaga töliq yuborişni bekor qilib qöyardi.
func (n *exNode) ackSince(checked *exNode, received int64, full bool, met int64) {
	if n.Log != checked.Log || n.PeerLog != checked.PeerLog {
		return
	}
	n.ack(received, full)
	n.ackMet(met)
}

// sendsFirst - ikkala baza ham tiklangan va markaz yöq: self birinçi yuboradimi. Kodning yozilişi (B1, b1) ikki bazada har xil
// bölişi mumkin, javob esa bitta bölsin.
func sendsFirst(self, peer string) bool { return strings.ToLower(self) < strings.ToLower(peer) }

// meetNode - meet, özgargan holat bazaga yoziladi. Yozişda tugunning bazadagi hozirgi holati solişturiladi: orada boşqa server
// xabar qabul qilgan bölişi mumkin.
func (s *Server) meetNode(ctx context.Context, plan string, self exSelf, n *exNode, x exPeer, received int64, part bool) (_ *exNode, old bool, err error) {
	if err := n.checkPeer(x); err != nil {
		return nil, false, err
	}
	first := self.first(n)
	now := *n
	if old = now.meet(x, received, part, first); reflect.DeepEqual(now, *n) {
		return n, old, nil
	}
	was := *n
	n, err = s.updateNode(ctx, plan, n.Code, func(n *exNode) { old = n.meet(x, received, part, first) })
	if err != nil {
		return nil, false, err
	}
	n.logMeet(plan, &was)
	return n, old, nil
}

// checkPeer - eski platforma davrni bilmaydi: qayta işlatilgan raqamlarni «eski» deb taşlab, tasdiqlangan derdi. Yoki fayl eski.
func (n *exNode) checkPeer(x exPeer) error {
	if x.After == nil && (n.Log > 0 || n.PeerLog > 0) {
		return fmt.Errorf("%w: bazalardan biri zaxiradan tiklangan, %s bazasining xabari esa IRMOQ'ning eski versiyasida tuzilgan - uni yangilang va xabarni qayta oling", errExchangeConfig, n.Code)
	}
	return nil
}

// first - ikkala baza ham tiklangan bölsa n tugunga avval şu baza yuboradi.
func (self exSelf) first(n *exNode) bool {
	return self.Center || !n.Center && sendsFirst(self.Code, n.Code)
}

// logMeet - meet tiklanganini aniqladi: was - undan oldingi holat.
func (n *exNode) logMeet(plan string, was *exNode) {
	if n.Restored && !was.Restored {
		slog.Warn("almaşuv: baza eski nusxadan tiklangan, narigi bazadan töliq xabar kutiladi", "plan", plan, "node", n.Code)
	}
	if n.PeerLog > was.PeerLog {
		slog.Warn("almaşuv: narigi baza eski nusxadan tiklangan, unga töliq xabar yuboriladi", "plan", plan, "node", n.Code)
	}
}

// noteRestored - `-restore` qöygan belgi bölsa, hamma tugun uçun yangi davr oçiladi (nusxada hali almaşmagani uçun ham: keyin almaşgan
// bölişi mumkin). Fayldan va narigi baza boşlagan almaşuvdan sezib bölmaydigan hol ham bor: yangi raqamlar eskisiga aynan teng kelib qolsa.
func (s *Server) noteRestored(ctx context.Context) error {
	ss, err := s.settingsStore()
	if err != nil {
		return err
	}
	if v, _, err := ss.Setting(ctx, storage.SettingRestored); err != nil || v == "" {
		return err
	}
	return s.inTx(ctx, func(tx storage.Tx) error {
		ts, err := lockNodes(ctx, tx)
		if err != nil {
			return err
		}
		if v, _, err := ts.Setting(ctx, storage.SettingRestored); err != nil || v == "" {
			return err // boşqa server ulgurdi
		}
		nodes, err := nodesIn(ctx, tx)
		if err != nil {
			return err
		}
		for plan, list := range nodes {
			for _, n := range list {
				n.restored(n.Log)
				if err := writeSetting(ctx, ts, nodeKey(plan, n.Code), n); err != nil {
					return err
				}
			}
		}
		return storage.DropSetting(ctx, tx, storage.SettingRestored)
	})
}

// exchangeEmpty - tiklangan bazaning xabari: obyektsiz, faqat holati (töliq xabar sörovi).
func (s *Server) exchangeEmpty(ctx context.Context, plan *metadata.ExchangePlanDef, n *exNode, msg *exMessage, sync string) (*exMessage, error) {
	msg.Full, msg.Upto = false, n.AckedUpto
	if err := s.noteSent(ctx, plan.Name, n.Code, sync, msg); err != nil {
		return nil, err
	}
	return msg, nil
}

// exRenumbered - raqami boşqa bazadagi hujjatda band çiqib, yangisini olgan hujjat.
type exRenumbered struct {
	Document string `json:"document"`
	ID       string `json:"id"`
	Old      string `json:"old"`
	New      string `json:"new"`
}

// exNumbers - kelgan hujjatlarning raqamlari (placeNumbers).
type exNumbers struct {
	changed []exRenumbered
	freed   map[string]bool   // raqamini vaqtinça böşatgan: versiyasi bittaga oşdi
	given   map[string]string // kelgan hujjatga şu baza bergan raqam
}

// placeNumbers - kelgan hujjatlarning (docs) raqamlari şu bazaga sig'adi. Hisoblagiç ulardan orqada qolmaydi: kötarilmasa keyingi hujjat
// band raqam olib, heç qaçon saqlanmasdi. Raqam boşqa hujjatda band bölsa, bittasi yangi raqam oladi, aks holda butun xabar rad etilib,
// almaşuv töxtab qolardi: oursStay (markaz) - kelgani, aks holda şu bazadagisi. Markaz raqamini özgartirmaydi: uni boşqa kompyuterlar ham
// biladi. Tiklangan markazda esa teskarisi: qaytayotgan hujjat uning özi bergan raqamda, band qilgani tiklaşdan keyin yozilgan. Band
// raqamning egasi şu xabarda boşqa raqam bilan kelayotgan bölsa (freed), uni vaqtinça böşatadi: natija hujjatlar tartibiga boğlanmaydi.
// Yangi raqam yuborgan bazaga ham qaytadi (echo).
func (s *Server) placeNumbers(ctx context.Context, rd storage.TxReader, tx storage.Tx, docs []exObject, local map[string]*exObject, echo map[string]bool, oursStay bool) (*exNumbers, error) {
	out := &exNumbers{freed: map[string]bool{}, given: map[string]string{}}
	up, ok := tx.(storage.NumberRaiser)
	if !ok {
		return out, nil
	}
	reg := s.reg()
	type series struct{ doc, key string }
	type held struct{ doc, number string }
	last, coming, claimed := map[series]int64{}, map[string]string{}, map[held]bool{} // coming: hujjat -> kelayotgan raqami
	for _, o := range docs {
		num, _ := o.Fields["number"].(string)
		coming[o.ID] = num
		if def := reg.Documents[o.Object].Numbering; def != nil && num != "" {
			claimed[held{o.Object, num}] = true
			if key, seq, ok := def.Parse(ctx, num); ok {
				k := series{o.Object, key}
				last[k] = max(last[k], seq)
			}
		}
	}
	keys := make([]series, 0, len(last))
	for k := range last {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { // hisoblagiç qatorlari doim bir xil tartibda qulflanadi
		return keys[i].doc < keys[j].doc || keys[i].doc == keys[j].doc && keys[i].key < keys[j].key
	})
	for _, k := range keys {
		if err := up.RaiseNumber(ctx, k.doc, k.key, last[k]); err != nil {
			return nil, err
		}
	}
	holder := func(object, num string) (*storage.Record, error) {
		recs, err := rd.Find(ctx, storage.Query{Table: postgres.DocumentTable(object), Where: []storage.Condition{{Column: "number", Op: storage.OpEq, Value: num}}})
		if err != nil || len(recs) == 0 {
			return nil, err
		}
		return &recs[0], nil
	}
	fresh := func(object, num string, date any) (string, error) { // şu davrning keyingi böş raqami
		def := reg.Documents[object].Numbering
		key, _, ok := def.Parse(ctx, num)
		if !ok { // boşqa prefiksli raqam: davri hujjat sanasidan
			at, ok := asTime(date)
			if !ok {
				return "", fmt.Errorf("%s: %q raqamli hujjatning sanasi yöq", object, num)
			}
			key = def.PeriodKey(at)
		}
		at, err := def.PeriodStart(key)
		if err != nil {
			return "", err
		}
		for {
			seq, err := tx.NextNumber(ctx, object, key)
			if err != nil {
				return "", err
			}
			n, err := def.FormatCtx(ctx, seq, at)
			if err != nil {
				return "", err
			}
			if claimed[held{object, n}] {
				continue
			}
			if r, err := holder(object, n); err != nil {
				return "", err
			} else if r == nil {
				return n, nil
			}
		}
	}
	for _, o := range docs {
		num, _ := o.Fields["number"].(string)
		if reg.Documents[o.Object].Numbering == nil || num == "" {
			continue
		}
		table := postgres.DocumentTable(o.Object)
		r, err := holder(o.Object, num)
		if err != nil {
			return nil, err
		}
		if r == nil || r.ID == o.ID {
			continue
		}
		if _, in := coming[r.ID]; in {
			out.freed[r.ID] = true
			tmp := "~" + strconv.FormatInt(int64(len(out.freed)), 36) // qisqa: PostgreSQL'da ustun raqam uzunligiça, id sig'masdi
			if err := tx.Update(ctx, table, r.ID, map[string]any{"number": tmp}, recordVersion(*r)); err != nil {
				return nil, err
			}
			continue
		}
		if !oursStay {
			n, err := fresh(o.Object, num, r.Fields[metadata.DocumentDateColumn])
			if err != nil {
				return nil, err
			}
			echo[r.ID] = true
			if err := tx.Update(ctx, table, r.ID, map[string]any{"number": n}, recordVersion(*r)); err != nil {
				return nil, err
			}
			out.changed = append(out.changed, exRenumbered{Document: o.Object, ID: r.ID, Old: num, New: n})
			continue
		}
		n := ""
		if was := local[o.ID]; was != nil { // avval berganimiz hali yetib bormagan
			if mine, _ := was.Fields["number"].(string); !claimed[held{o.Object, mine}] {
				n = mine
			}
		}
		if n == "" {
			if n, err = fresh(o.Object, num, o.Fields[metadata.DocumentDateColumn]); err != nil {
				return nil, err
			}
			out.changed = append(out.changed, exRenumbered{Document: o.Object, ID: o.ID, Old: num, New: n})
		}
		claimed[held{o.Object, n}], out.given[o.ID], echo[o.ID] = true, n, true
	}
	return out, nil
}

// noteRenumbered - almaşgan raqamlar hujjat tarixiga va javobga (almaşuv sahifasi administratorga körsatadi).
func (s *Server) noteRenumbered(ctx context.Context, user string, list []exRenumbered) {
	el, ok := s.Store.(storage.EventLog)
	if !ok {
		return
	}
	for _, x := range list {
		s.appendEventQuiet(ctx, el, storage.ObjectEvent{Kind: "document", Object: x.Document, ObjectID: x.ID, Action: "renumbered", User: user, Detail: x.Old + " → " + x.New})
	}
}
