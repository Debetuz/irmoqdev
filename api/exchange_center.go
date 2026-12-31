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
// toki administrator körib çiqdi demaguniça. Yozuv narigi bazaga obyektning özi bilan boradi (exMessage.Met).

const (
	exchangeMetLimit = 200       // bitta rejada saqlanadigan yozuvlar, eskisi öçiriladi
	exchangeMetBytes = 128 << 10 // bitta yozuvdagi farq; katta hujjatda faqat sarlavha qoladi (Cut)
)

var (
	errExchangeNoCenter   = errors.New("uç va undan köp baza faqat markaz orqali almaşadi: bittasida «Bu baza - markaz» belgisi bölsin, qolganlari faqat unga ulansin")
	errExchangeTwoCenters = errors.New("ikkala baza ham markaz deb belgilangan: belgini bittasida qoldiring")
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
	Cut      bool          `json:"cut,omitempty"` // jadval qismlari katta, saqlanmadi
	Seen     bool          `json:"seen,omitempty"`
	// Node, Seq - yozuv şu bazada tuzilgan: Node tuguni şu bazaning Seq özgarişini tasdiqlamaguniça unga ham yuboriladi.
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
		if o.Seq != nil && *o.Seq <= node.ReceivedUpto && !first && seq > 0 {
			out[o.ID] = exTake{keep: true}
			continue
		}
		// Bizning mazmun yuboruvçiga hali yetmagan: yo özgariş tasdiqlanmagan, yo bazalar hali heç töliq almaşmagan (bu yerdagi
		// mazmunni yuboruvçining özi olib kelgan bölsa - u yangilayapti, uçraşuv emas).
		unsent := node.FullPending && !msg.ReceivedFull && !mine[o.ID].theirs && (self.Center || msg.Center && first)
		if seq <= node.AckedUpto && !unsent {
			continue
		}
		take := exTake{keep: self.Center, echo: !centered}
		kept, lost := o, *was
		keptBy, lostBy := node.Code, self.Code
		if take.keep {
			kept, lost, keptBy, lostBy = lost, kept, lostBy, keptBy
		}
		m, err := s.newMet(node, kept, lost)
		if err != nil {
			return nil, err
		}
		m.Kept, m.Lost, m.Seq = keptBy, lostBy, seq
		take.met = m
		out[o.ID] = take
	}
	return out, nil
}

// ownChange - obyektning yuboruvçi xabarni tuzayotganda bilmagan özgarişi: seq - yuboruvçining özi olib kelmagan oxirgisi (yöq bölsa 0),
// theirs - eng oxirgisini yuboruvçi olib kelgan.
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
			x := out[c.ObjectID]
			if x.theirs = c.Origin == node.Code; !x.theirs {
				x.seq = c.Seq
			}
			out[c.ObjectID] = x
		}
		if len(chs) < exchangeBatchLimit {
			return out, nil
		}
		after = chs[len(chs)-1].Seq
	}
}

// newMet - ikki mazmun farqi. id mazmundan hosil böladi: bitta uçraşuvni ikkala baza alohida sezsa ham yozuv bitta qoladi.
func (s *Server) newMet(node *exNode, kept, lost exObject) (*exMet, error) {
	sum := sha256.New()
	for _, x := range []exObject{kept, lost} {
		fmt.Fprintf(sum, "%s\n%v\n%s\n", x.ID, x.Fields["updated_at"], x.canon())
	}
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
	if b, err := json.Marshal(m.Sections); err != nil || len(b) > exchangeMetBytes {
		m.Sections, m.Cut = []sectionDiff{}, true
	}
	return m, nil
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

// saveMets - yozuvlar xabar bilan bitta tranzaksiyada, lockNodes dan keyin. Bori (körib çiqilgani ham) almaştirilmaydi.
func saveMets(ctx context.Context, tx storage.Tx, plan string, list []exMet) (added int, err error) {
	ts, ok := tx.(storage.SettingsStore)
	if !ok || len(list) == 0 {
		return 0, nil
	}
	if len(list) > exchangeMetLimit {
		list = list[:exchangeMetLimit]
	}
	for _, m := range list {
		key := metPrefix(plan) + m.ID
		if _, ok, err := ts.Setting(ctx, key); err != nil {
			return added, err
		} else if ok {
			continue
		}
		if err := writeSetting(ctx, ts, key, m); err != nil {
			return added, err
		}
		added++
	}
	return added, nil
}

// checkMet - narigi bazadan kelgan yozuv: kalit va obyekt nomi xabarga işonib olinmaydi.
func checkMet(plan *metadata.ExchangePlanDef, m exMet) (exMet, error) {
	if !exchangeIDRe.MatchString(m.ID) || !exchangeIDRe.MatchString(m.ObjectID) || !plan.Has(m.Kind, m.Object) {
		return m, fmt.Errorf("xabarda notöğri uçraşgan tahrir yozuvi (%s.%s %q)", m.Kind, m.Object, m.ObjectID)
	}
	if m.Fields == nil {
		m.Fields = []fieldChange{}
	}
	if m.Sections == nil {
		m.Sections = []sectionDiff{}
	}
	m.Seen, m.Node, m.Seq = false, "", 0
	return m, nil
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

// outgoingMets - n tuguniga yuboriladigan yozuvlar: qolgan mazmun ham şu xabarda ketadi yoki tasdiqlanmagan.
func (s *Server) outgoingMets(ctx context.Context, plan string, n *exNode) ([]exMet, error) {
	list, err := s.exchangeMets(ctx, plan)
	if err != nil {
		return nil, err
	}
	var out []exMet
	for _, m := range list {
		if m.Node == n.Code && (m.Seq > n.AckedUpto || n.FullPending) {
			out = append(out, m)
		}
	}
	return out, nil
}

// trimMets - eng yangi exchangeMetLimit ta yozuv qoladi.
func (s *Server) trimMets(ctx context.Context, plan string) {
	list, err := s.exchangeMets(ctx, plan)
	if err != nil || len(list) <= exchangeMetLimit {
		return
	}
	_ = s.inTx(ctx, func(tx storage.Tx) error {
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
	found := id == ""
	err = s.inTx(ctx, func(tx storage.Tx) error {
		ts, err := lockNodes(ctx, tx)
		if err != nil {
			return err
		}
		for _, m := range list {
			if id != "" && m.ID != id {
				continue
			}
			found = true
			m.Seen = true // yozuv qoladi: narigi baza şu uçraşuvni keyinroq yuborsa u qayta çiqmasin
			if err := writeSetting(ctx, ts, metPrefix(plan.Name)+m.ID, m); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil && !found {
		err = fmt.Errorf("%w: uçraşgan tahrir %q", storage.ErrNotFound, id)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
