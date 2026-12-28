package api

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Yarimta qoralama (0.60, A3; metadata/draft.go). Saqlaşda sörov `incomplete: true` bilan keladi va hujjatning DraftView
// körinişi işlatiladi; belgisiz sörov (REST integratsiyalari) avvalgidek hamma majburiy maydonni talab qiladi. Ötkazişning
// har yöli avval checkComplete'dan ötadi: savol, taşqi tizim (fiskal çek) va kelişuvdan ham oldin.

// saveRules - saqlaş qoidalari: oddiy yoki yarimta qoralamaniki.
func saveRules(doc *metadata.DocumentDef, body documentBody) (*metadata.DocumentDef, error) {
	if !body.Incomplete {
		return doc, nil
	}
	if !doc.IncompleteDrafts {
		return nil, fmt.Errorf("\"incomplete\": Document.%s uçun yoqilmagan (YAML: incomplete_drafts: true)", doc.Name)
	}
	return doc.DraftView(), nil
}

// requirePostable - `posting: false` li hujjatni yangidan ötkaziş rad etiladi (POST .../post, işlov, 1C'dan yuklaş). Ilgari
// ötkazilgani (tahrir, qayta ötkaziş, almaşuv) ötkazilganiça qoladi, bekor qiliş ham oçiq. Tugma eʼlonsiz yaşiringan tur
// (docposting.go) rad etilmaydi: uni ötkaziş zararsiz.
func requirePostable(doc *metadata.DocumentDef) error {
	if doc.Posting != nil && !*doc.Posting {
		return fmt.Errorf("Document.%s ötkazilmaydi: konfiguratsiyada `posting: false` yozilgan", doc.Name)
	}
	return nil
}

type postedBeforeKey struct{}

// withPostedBefore - ilgari ötkazilgan hujjat joyiga qaytarilmoqda (tahrir muvaffaqiyatsiz böldi, almaşuv): checkComplete
// tekşirmaydi. Majburiy maydon keyingi relizda qöşilgan bölsa eski hujjatlarda u böş (migratsiya qiymat öylab topmaydi),
// tekşiruv ularni ötkazilmagan holda qoldirardi. Qayta ötkaziş navbati ham tekşirmaydi (queuedComplete).
func withPostedBefore(ctx context.Context) context.Context {
	return context.WithValue(ctx, postedBeforeKey{}, true)
}

func checkComplete(ctx context.Context, doc *metadata.DocumentDef, header map[string]any, sections map[string][]map[string]any) error {
	if ctx.Value(postedBeforeKey{}) != nil {
		return nil
	}
	return document.CheckComplete(doc, header, sections)
}

// queuedComplete - töxtagan qayta ötkaziş navbatidagi hujjat (vaqtinça bekor qilingan) qoralama kabi körinadi, lekin navbat
// uni savolsiz ötkazadi: yarimta saqlab bölmaydi. header, sections - saqlanayotgan qismi, qolgani bazadan.
func (s *Server) queuedComplete(ctx context.Context, doc *metadata.DocumentDef, id string, header map[string]any, sections map[string][]map[string]any) error {
	if _, ok := s.Store.(storage.SettingsStore); !ok {
		return nil
	}
	q, err := s.loadRepostQueue(ctx)
	if err != nil || q == nil || !slices.ContainsFunc(q.Items, func(it repostItem) bool { return it.ID == id && !it.Done }) {
		return err
	}
	old, oldSections, err := s.fetchDocument(ctx, doc, id)
	if err != nil {
		return err
	}
	secs := maps.Clone(oldSections)
	if secs == nil {
		secs = map[string][]map[string]any{}
	}
	maps.Copy(secs, sections)
	return document.CheckComplete(doc, mergeFields(old.Fields, header), secs)
}

// Yarimta qoralamani öqiş (0.60, A3 2-bosqiç). Belgi bazada saqlanmaydi, öqilayotganda hisoblanadi: maydonning majburiyligi
// sxemada özgarsa belgi ham özi özgaradi. Ötkazilgan va öçirişga belgilangan hujjat yarimta deyilmaydi.

// draftBlanks - qoralamaning töldirilmagan maydonlari (yöq bölsa nil). Yaşirin maydonlar olib taşlanişidan OLDIN çaqiriladi:
// aks holda töliq hujjat ham yarimta körinardi.
func draftBlanks(doc *metadata.DocumentDef, header map[string]any, sections map[string][]map[string]any) *document.IncompleteError {
	if header["posted"] == true || header["deleted"] == true {
		return nil
	}
	return document.Blanks(doc, header, sections)
}

// draftInfo - javobdagi belgi: {fields: [...], total: N}. Yaşirin maydonning nomi çiqmaydi (field böş).
type draftInfo struct {
	Fields []fieldInfo `json:"fields"`
	Total  int         `json:"total"`
}

func (s *Server) draftInfo(p *principal, inc *document.IncompleteError, limit int) *draftInfo {
	if inc == nil {
		return nil
	}
	var info errorInfo
	info.setBlanks(p, s.reg(), inc, limit)
	return &draftInfo{Fields: nonNilSlice(info.Fields), Total: len(inc.Fields)}
}

// draftScriptError - yarimta qoralama ustida skript (maketli bosma şakl, "asosida kiritiş") yiqildi: sababi odatda böş maydon,
// foydalanuvçiga şu aytiladi, skript xatosi matnda qoladi. Muallifning reject() javobi özgarmaydi.
func draftScriptError(inc *document.IncompleteError, err error) error {
	if err == nil || inc == nil || errors.Is(err, businesslogic.ErrRejected) {
		return err
	}
	return fmt.Errorf("%w; skript: %v", inc, err)
}

// listBlanksMax - röyxat qatorida nomi aytiladigan maydonlar soni (interfeysda ham şunça körinadi: incompleteShown).
const listBlanksMax = 6

// attachIncomplete - röyxatdagi yarimta qoralamalarga `_blanks` belgisi. Faqat `incomplete_drafts` hujjatda; tabel
// qismlari bitta sörovda (listTotalsChunk hujjatdan) öqiladi.
func (s *Server) attachIncomplete(ctx context.Context, p *principal, doc *metadata.DocumentDef, recs []storage.Record, out []map[string]any) error {
	if !doc.IncompleteDrafts {
		return nil
	}
	var ids []string
	for _, rec := range recs {
		if rec.Fields["posted"] != true && rec.Fields["deleted"] != true {
			ids = append(ids, rec.ID)
		}
	}
	rows := map[string]map[string][]map[string]any{} // hujjat -> tabel qismi -> qatorlar
	for _, sec := range doc.TabularOrder {
		for chunk := range slices.Chunk(ids, listTotalsChunk) {
			lines, err := s.Store.Find(ctx, storage.Query{
				Table:   postgres.DocumentSectionTable(doc.Name, sec),
				Where:   []storage.Condition{{Column: "doc_id", Op: storage.OpIn, Value: chunk}},
				OrderBy: []string{"doc_id", "line_no"},
			})
			if err != nil {
				return fmt.Errorf("document %q: %s öqişda xato: %w", doc.Name, sec, err)
			}
			for _, l := range lines {
				id := fmt.Sprint(l.Fields["doc_id"])
				if rows[id] == nil {
					rows[id] = map[string][]map[string]any{}
				}
				rows[id][sec] = append(rows[id][sec], l.Fields)
			}
		}
	}
	for i, rec := range recs {
		if info := s.draftInfo(p, draftBlanks(doc, rec.Fields, rows[rec.ID]), listBlanksMax); info != nil {
			out[i]["_blanks"] = info
		}
	}
	return nil
}
