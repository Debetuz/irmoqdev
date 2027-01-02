package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Almaşuvda markaz va uçraşgan tahrirlar (2026-12-31, O85).
//
// Ikki baza bitta obyektni xabarlar yetib bormasidan özgartirsa, qaysi biri qolişini MARKAZ hal qiladi: şu belgi qöyilgan baza öz
// mazmunini qoldiradi (narigisiga uning navbatdagi xabari baribir boradi), qolganlari markaznikini oladi. Soat soliştirilmaydi: bazalar
// kompyuterlarida u har xil. Uç va undan köp baza faqat markaz orqali ulanadi, aks holda qiymatlar halqada tinmasdan aylanadi.
// Markaz belgilanmagan ikki bazada avvalgi qoida: oxirgi qöllangan xabar yutadi (storage.WithChangeEcho).
//
// Yengilgan mazmun yöqolmaydi: ikkala bazadagi farq `exchange/<reja>/met/<id>` sozlamasiga yoziladi va almaşuv sahifasida turadi,
// toki administrator körib çiqdi demaguniça. Yozuv narigi bazaga xabar bilan boradi (exMessage.Met) va obyektlardan ALOHIDA
// tasdiqlanadi: obyekt narigi bazaga yozuvdan oldin yetib borgan bölişi mumkin.

const (
	exchangeMetLimit   = 1000     // bitta rejada saqlanadigan yozuvlar, ortig'i öçiriladi (trimMets)
	exchangeMetBytes   = 64 << 10 // bitta yozuv; kattasining farqi qisqartiriladi (Cut)
	exchangeMetPayload = 4 << 20  // bitta xabardagi yozuvlar, qolgani keyingisida
)

var (
	errExchangeNoCenter   = errors.New("uç va undan köp baza faqat markaz orqali almaşadi: bittasida «Bu baza - markaz» belgisi bölsin, qolganlari faqat unga ulansin")
	errExchangeTwoCenters = errors.New("ikkala baza ham markaz deb belgilangan: belgini bittasida qoldiring")
	// Solişturilgan mazmun yozilgunça özgardi: qaror eskirgan, xabar qaytadan soliştiriladi (exchangeApply).
	errExchangeMoved = fmt.Errorf("almaşuv paytida yozuv özgardi, qayta urinib köring: %w", storage.ErrStaleState)
)

// exMet - uçraşgan tahrir: Kept bazasining mazmuni qoldi, Lost bazasiniki almaştirildi.
type exMet struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Object   string    `json:"object"`
	ObjectID string    `json:"object_id"`
	Number   any       `json:"number,omitempty"` // hujjatda
	Date     any       `json:"date,omitempty"`
	At       time.Time `json:"at"`
	Kept     string    `json:"kept"`
	Lost     string    `json:"lost"`
	// Farq: old - yengilgan, new - qolgan qiymat.
	Fields   []fieldChange `json:"fields"`
	Sections []sectionDiff `json:"sections"`
	Cut      bool          `json:"cut,omitempty"` // farq katta, töliq saqlanmadi
	Seen     bool          `json:"seen,omitempty"`
	// Node, Seq - yozuv şu bazada tuzilgan: Node tuguni Seq ni tasdiqlamaguniça (exNode.MetAcked) unga ham yuboriladi.
	// Seq - yozuvning öz raqami (exNode.MetSeq), obyekt özgarişiniki emas.
	Node string `json:"node,omitempty"`
	Seq  int64  `json:"seq,omitempty"`
}

func metPrefix(plan string) string { return exchangeKeyPrefix + plan + "/met/" }

// exchangeTopology - nodes ta tuguni bor baza şu holatda almaşa oladimi.
func exchangeTopology(self exSelf, nodes int) error {
	if nodes > 1 && !self.Center {
		return errExchangeNoCenter
	}
	return nil
}

func (s *Server) checkExchangeTopology(ctx context.Context, plan string, self exSelf) error {
	nodes, err := s.exchangeNodes(ctx)
	if err != nil {
		return err
	}
	return exchangeTopology(self, len(nodes[plan]))
}

// exTake - kelgan, şu bazadagidan farqli obyekt bilan nima qilinadi.
type exTake struct {
	keep bool // şu bazadagi mazmun qoladi
	echo bool // yoziladi va yuborgan bazaga qaytadi
	met  *exMet
}

// exchangeChoose - farqli obyektlar uçun qaror (id -> exTake). local - şu bazadagi mazmun (yöq bölsa obyekt şunçaki yoziladi).
func (s *Server) exchangeChoose(ctx context.Context, self exSelf, node *exNode, msg *exMessage, changed []exObject, local map[string]*exObject) (map[string]exTake, error) {
	out := map[string]exTake{}
	if len(changed) == 0 {
		return out, nil
	}
	mine, err := s.exchangeOwnChanges(ctx, node, msg, changed)
	if err != nil {
		return nil, err
	}
	centered := self.Center || msg.Center
	both, older, lostOurs := node.compare(msg)
	for _, o := range changed {
		was := local[o.ID]
		seq := mine[o.ID].seq
		if was == nil {
			if seq > node.AckedUpto && !centered { // şu bazada butunlay öçirilgan
				out[o.ID] = exTake{echo: true}
			}
			continue
		}
		// Yuboruvçi obyektni biz oxirgi marta olganimizdan keyin özgartirmagan: bizdagi keyingi tahrir yangiroq.
		first := msg.Full && !node.GotFull
		if o.Seq != nil && (*o.Seq <= node.ReceivedUpto && !first && seq > 0 || older && *o.Seq <= *msg.After && *msg.After > 0) {
			out[o.ID] = exTake{keep: true}
			continue
		}
		// Bizning mazmun yuboruvçiga hali yetmagan: yo özgariş tasdiqlanmagan, yo bazalar hali heç töliq almaşmagan (bu yerdagi
		// mazmunni yuboruvçining özi olib kelgan bölsa - u yangilayapti, uçraşuv emas).
		unsent := !both && node.FullPending && !msg.ReceivedFull && !mine[o.ID].theirs && (self.Center || msg.Center && first)
		dropped := lostOurs || older && mine[o.ID].theirs // tahrirni yuboruvçi tiklanganda yöqotgan bölişi mumkin
		if seq <= node.AckedUpto && !unsent && !dropped {
			continue
		}
		take := exTake{keep: self.Center, echo: !centered}
		kept, lost := o, *was
		keptBy, lostBy := node.Code, self.Code
		if take.keep {
			kept, lost, keptBy, lostBy = lost, kept, lostBy, keptBy
		}
		if seq <= node.AckedUpto { // tugun yaratilişidan oldingi özgariş: narigi baza uni xabarda körmaydi (exObject.Seq = 0)
			seq = 0
		}
		theirs := int64(-1) // eski platforma yuborgan
		if o.Seq != nil {
			theirs = *o.Seq
		}
		if take.keep {
			seq, theirs = theirs, seq
		}
		m, err := s.newMet(node, kept, lost, theirs, seq)
		if err != nil {
			return nil, err
		}
		m.Kept, m.Lost = keptBy, lostBy
		take.met = m
		out[o.ID] = take
	}
	return out, nil
}

// ownChange - obyektning yuboruvçi xabarni tuzayotganda bilmagan özgarişi: seq - oxirgisi (yöq bölsa 0), theirs - eng oxirgisini
// yuboruvçining özi olib kelgan: undan oldingi tahrirning taqdiri öşanda hal bölgan, seq ham 0.
type ownChange struct {
	seq    int64
	theirs bool
}

func (s *Server) exchangeOwnChanges(ctx context.Context, node *exNode, msg *exMessage, changed []exObject) (map[string]ownChange, error) {
	cl, err := s.changeLog()
	if err != nil {
		return nil, err
	}
	came := make(map[string]bool, len(changed))
	for _, o := range changed {
		came[o.ID] = true
	}
	out := map[string]ownChange{}
	for after := msg.Received; ; {
		chs, err := cl.ChangesAfter(ctx, after, exchangeBatchLimit)
		if err != nil {
			return nil, err
		}
		for _, c := range chs {
			if !came[c.ObjectID] || c.Origin == storage.ChangeOriginRepost { // qayta ötkaziş - tahrir emas
				continue
			}
			if c.Origin == node.Code {
				out[c.ObjectID] = ownChange{theirs: true}
			} else {
				out[c.ObjectID] = ownChange{seq: c.Seq}
			}
		}
		if len(chs) < exchangeBatchLimit {
			return out, nil
		}
		after = chs[len(chs)-1].Seq
	}
}

// newMet - ikki mazmun farqi. id ikkala mazmun va ikkala bazadagi tahrir raqamidan hosil böladi: bitta uçraşuvni ikkala baza
// alohida sezsa ham (orada hujjat qayta ötkazilgan bölsa ham) yozuv bitta qoladi.
func (s *Server) newMet(node *exNode, kept, lost exObject, keptSeq, lostSeq int64) (*exMet, error) {
	sum := sha256.New()
	fmt.Fprintf(sum, "%s\n%d\n%s\n%d\n%s\n", kept.ID, keptSeq, kept.canon(), lostSeq, lost.canon())
	m := &exMet{ID: hex.EncodeToString(sum.Sum(nil))[:32], Kind: kept.Kind, Object: kept.Object, ObjectID: kept.ID, Node: node.Code, At: time.Now().UTC(),
		Sections: []sectionDiff{}}
	if kept.Kind == "document" {
		m.Number, m.Date = kept.Fields["number"], kept.Fields[metadata.DocumentDateColumn]
	}
	// Bazadan öqilgan (int64) va xabardan kelgan (json.Number) qiymatlar bir xil turga.
	for _, x := range []*exObject{&kept, &lost} {
		b, err := json.Marshal(x)
		if err != nil {
			return nil, err
		}
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		*x = exObject{}
		if err := dec.Decode(x); err != nil {
			return nil, err
		}
		delete(x.Fields, "updated_at")
		delete(x.Fields, "created_at")
	}
	order, sections := fieldOrder(s.reg(), kept.Kind, kept.Object)
	m.Fields = diffFields(order, lost.Fields, kept.Fields, false)
	for _, sec := range sections {
		if sd, changed := diffSection(sec, lost.Sections[sec], kept.Sections[sec]); changed {
			m.Sections = append(m.Sections, sd)
		}
	}
	m.shrink()
	return m, nil
}

// shrink - katta yozuv: avval jadval qismlari, keyin uzun matnlarning oxiri taşlanadi.
func (m *exMet) shrink() {
	fits := func() bool {
		b, err := json.Marshal(m)
		return err == nil && len(b) <= exchangeMetBytes
	}
	if fits() {
		return
	}
	m.Sections, m.Cut = []sectionDiff{}, true
	for _, limit := range []int{1000, 50} {
		if fits() {
			return
		}
		cut := func(v any) any {
			if r := []rune(fmt.Sprint(v)); v != nil && len(r) > limit {
				return string(r[:limit]) + "..."
			}
			return v
		}
		for i, f := range m.Fields {
			m.Fields[i].Old, m.Fields[i].New = cut(f.Old), cut(f.New)
		}
	}
	if !fits() {
		m.Fields = []fieldChange{}
	}
}

// fieldOrder - sarlavha maydonlari sxemadagi tartibda va jadval qismlari (farqni körsatiş uçun).
func fieldOrder(reg *metadata.SchemaRegistry, kind, object string) (order, sections []string) {
	if c := reg.Catalogs[object]; kind == "catalog" && c != nil {
		for _, f := range c.Attributes {
			order = append(order, f.Name)
		}
	}
	if d := reg.Documents[object]; kind == "document" && d != nil {
		order = append(order, metadata.DocumentDateColumn, "number")
		for _, f := range d.HeaderFields {
			order = append(order, f.Name)
		}
		order, sections = append(order, "posted", "state"), d.TabularOrder
	}
	return append(order, "deleted"), sections
}

// saveMets - yozuvlar changeNode içida, xabar bilan bitta tranzaksiyada saqlanadi. own - şu bazada sezilganlari: narigi bazaga
// yuborişga raqam oladi. msg.Met - narigi bazaniki, avval olingani (körib çiqilgan va töplamdan tuşgan bölişi mumkin) qayta kirmaydi.
func saveMets(ctx context.Context, tx storage.Tx, plan string, n *exNode, own []exMet, msg *exMessage) (added int, err error) {
	ts, ok := tx.(storage.SettingsStore)
	if !ok {
		return 0, nil
	}
	list := own
	for _, m := range msg.Met {
		if m.Seq == 0 || m.Seq > n.MetReceived {
			m.Seq = 0
			list = append(list, m)
		}
	}
	n.MetReceived = max(n.MetReceived, msg.MetUpto)
	for _, m := range list {
		if added == exchangeMetLimit { // bundan ortiği baribir öçiriladi; öziniki birinçi turadi
			break
		}
		key := metPrefix(plan) + m.ID
		if _, ok, err := ts.Setting(ctx, key); err != nil {
			return added, err
		} else if ok {
			continue
		}
		if m.Node != "" { // vaqt tamğasi: tugun öçirilib qayta qöşilsa ham raqam ösib boradi
			n.MetSeq = max(n.MetSeq+1, time.Now().UnixMicro())
			m.Seq = n.MetSeq
		}
		if err := writeSetting(ctx, ts, key, m); err != nil {
			return added, err
		}
		added++
	}
	return added, nil
}

// checkMets - narigi bazadan kelgan yozuvlar: kalit, obyekt nomi, vaqt va hajm xabarga işonib olinmaydi.
func checkMets(plan *metadata.ExchangePlanDef, list []exMet) ([]exMet, error) {
	out := make([]exMet, 0, len(list))
	now := time.Now().UTC()
	for _, m := range list {
		if !exchangeIDRe.MatchString(m.ID) || !exchangeIDRe.MatchString(m.ObjectID) || !exchangeCodeRe.MatchString(m.Kept) || !exchangeCodeRe.MatchString(m.Lost) {
			return nil, fmt.Errorf("xabarda notöğri uçraşgan tahrir yozuvi (%s.%s %q)", m.Kind, m.Object, m.ObjectID)
		}
		m.ObjectID = metadata.CanonicalUUID(m.ObjectID)
		if !plan.Has(m.Kind, m.Object) { // orada rejadan çiqarilgan: butun almaşuvni töxtatib qöymasin
			continue
		}
		if m.At.After(now) {
			m.At = now
		}
		if m.Fields == nil {
			m.Fields = []fieldChange{}
		}
		if m.Sections == nil {
			m.Sections = []sectionDiff{}
		}
		for i := range m.Sections {
			x := &m.Sections[i]
			if x.Added == nil {
				x.Added = []map[string]any{}
			}
			if x.Removed == nil {
				x.Removed = []map[string]any{}
			}
			if x.Changed == nil {
				x.Changed = []rowChange{}
			}
			for j := range x.Changed {
				if x.Changed[j].Fields == nil {
					x.Changed[j].Fields = []fieldChange{}
				}
			}
		}
		m.shrink()
		m.Seen, m.Node = false, ""
		out = append(out, m)
	}
	return out, nil
}

// rewriteMets - bazadagi yozuvlarni özgartiradi (lockNodes ostida). list qulfdan oldin öqilgan: orada öçirilgani tiklanmaydi.
func rewriteMets(ctx context.Context, ts storage.SettingsStore, plan string, list []exMet, fn func(m *exMet)) error {
	for _, m := range list {
		key := metPrefix(plan) + m.ID
		if _, ok, err := ts.Setting(ctx, key); err != nil {
			return err
		} else if !ok {
			continue
		}
		fn(&m)
		if err := writeSetting(ctx, ts, key, m); err != nil {
			return err
		}
	}
	return nil
}

// exchangeMets - rejaning yozuvlari, yangisi birinçi.
func (s *Server) exchangeMets(ctx context.Context, plan string) ([]exMet, error) {
	sl, ok := s.Store.(storage.SettingsLister)
	if !ok {
		return nil, nil
	}
	all, err := sl.AllSettings(ctx)
	if err != nil {
		return nil, err
	}
	out := []exMet{}
	for k, v := range all {
		if !strings.HasPrefix(k, metPrefix(plan)) {
			continue
		}
		var m exMet
		dec := json.NewDecoder(strings.NewReader(v))
		dec.UseNumber()
		if dec.Decode(&m) == nil && metPrefix(plan)+m.ID == k {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].At.Equal(out[j].At) {
			return out[i].At.After(out[j].At)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// outgoingMets - n tuguni hali tasdiqlamagan yozuvlar, eskisi birinçi, va ular yetib borgan raqam. Hajmi çegaradan oşsa davomi
// keyingi xabarda ketadi.
func (s *Server) outgoingMets(ctx context.Context, plan *metadata.ExchangePlanDef, n *exNode) ([]exMet, int64, error) {
	list, err := s.exchangeMets(ctx, plan.Name)
	if err != nil {
		return nil, 0, err
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Seq < list[j].Seq })
	var out []exMet
	size, upto := 0, n.MetAcked
	for _, m := range list {
		if m.Node != n.Code || m.Seq <= n.MetAcked || !plan.Has(m.Kind, m.Object) {
			continue
		}
		b, err := json.Marshal(m)
		if err != nil {
			return nil, 0, err
		}
		if size += len(b); size > exchangeMetPayload {
			return out, upto, nil
		}
		upto = m.Seq
		m.Node, m.Seen = "", false
		out = append(out, m)
	}
	return out, n.MetSeq, nil
}

// trimMets - exchangeMetLimit ta yozuv qoladi: avval körib çiqilganlari, keyin eng eskilari öçiriladi.
func (s *Server) trimMets(ctx context.Context, plan string) {
	list, err := s.exchangeMets(ctx, plan)
	if err != nil || len(list) <= exchangeMetLimit {
		return
	}
	sort.SliceStable(list, func(i, j int) bool { return !list[i].Seen && list[j].Seen })
	_ = s.inTx(ctx, func(tx storage.Tx) error {
		if _, err := lockNodes(ctx, tx); err != nil {
			return err
		}
		for _, m := range list[exchangeMetLimit:] {
			if err := storage.DropSetting(ctx, tx, metPrefix(plan)+m.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// handleExchangeMetSeen - DELETE .../met/{id} yoki .../met (hammasi): administrator körib çiqdi, röyxatda endi turmaydi.
func (s *Server) handleExchangeMetSeen(w http.ResponseWriter, r *http.Request) {
	plan, err := s.exchangePlan(r.PathValue("plan"))
	if err != nil {
		writeError(w, err)
		return
	}
	ctx, id := r.Context(), r.PathValue("id")
	list, err := s.exchangeMets(ctx, plan.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	list = slices.DeleteFunc(list, func(m exMet) bool { return id != "" && m.ID != id })
	if id != "" && len(list) == 0 {
		writeError(w, fmt.Errorf("%w: uçraşgan tahrir %q", storage.ErrNotFound, id))
		return
	}
	err = s.inTx(ctx, func(tx storage.Tx) error {
		ts, err := lockNodes(ctx, tx)
		if err != nil {
			return err
		}
		// Yozuv qoladi: narigi baza şu uçraşuvni keyinroq yuborsa u qayta çiqmasin.
		return rewriteMets(ctx, ts, plan.Name, list, func(m *exMet) { m.Seen = true })
	})
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
