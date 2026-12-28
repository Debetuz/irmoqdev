package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// post_external sxemaga keyin qöşildi: ötkazilgan hujjatda taşqi tizim tasdig'i yöq. Tahrir uni tasdiqsiz qayta ötkazib yubormaydi,
// lekin sörov ham yubormaydi (oçiq tranzaksiya içida bölardi): rad etiladi va nima qiliş kerakligi aytiladi.
func TestEdit_ExternalApprovalMissing(t *testing.T) {
	for _, tc := range []struct{ doc, transport, code string }{{"Receipt", "server", "already_posted"}, {"ReceiptC", "client", "external_client"}} {
		t.Run(tc.transport, func(t *testing.T) {
			fp := newFakeProvider(t)
			plain := func(t *testing.T) *metadata.SchemaRegistry { // post_external siz
				y := fmt.Sprintf(externalDocTpl, tc.doc, tc.transport, fp.srv.URL)
				i, j := strings.Index(y, "post_external:"), strings.Index(y, "script_inline:")
				return rvLoad(t, fstest.MapFS{"documents/r.yaml": rvFile(y[:i] + y[j:])})
			}
			eachStore(t, plain, func(t *testing.T, e *repostEnv, pg bool) {
				id := e.newPosted(tc.doc, map[string]any{"header": map[string]any{"title": "A", "amount": "10", "date": moveDay}})
				srv := NewServer(externalSchema(t, fp.srv.URL), e.srv.Store) // yangilangan sxema bilan qayta işga tuşdi
				ts := httptest.NewServer(srv.Routes())
				t.Cleanup(ts.Close)
				e = &repostEnv{t: t, ts: ts, srv: srv}
				path, calls := "documents/"+tc.doc+"/"+id, fp.calls.Load()
				change := map[string]any{"header": map[string]any{"title": "B", "amount": "12"}}

				before := dumpDB(t, srv)
				code, b := e.call("POST", path+"/repost", change)
				if code != http.StatusConflict || b["code"] != tc.code || !strings.Contains(fmt.Sprint(b["error"]), "bekor qiling, özgartiring va qayta ötkazing") || infoText(b, "edit") != adviceUnpostFirst {
					t.Errorf("tahrir: %d %v", code, b)
				}
				if after := dumpDB(t, srv); after != before {
					t.Errorf("rad etilgan tahrir iz qoldirdi:\n%s", diffLines(before, after))
				}
				if n := fp.calls.Load(); n != calls {
					t.Errorf("tahrir taşqi tizimga %d ta sörov yubordi", n-calls)
				}
				if tc.transport != "server" {
					return
				}
				// Aytilgan yöl işlaydi: tasdiq oddiy ötkazişda olinadi, keyin tahrir uni qayta söramaydi va özgartirmaydi.
				e.ok("POST", path+"/unpost", nil)
				e.ok("PUT", path, change)
				e.ok("POST", path+"/post", map[string]any{})
				h := e.get(tc.doc, id)
				if sign, _ := h["fiscal_sign"].(string); h["posted"] != true || h["title"] != "B" || sign == "" || fp.calls.Load() != calls+1 {
					t.Errorf("ötkazilgan hujjat: %v, sörovlar %d", h, fp.calls.Load()-calls)
				}
				code, b = e.call("POST", path+"/repost", map[string]any{"header": map[string]any{"title": "C"}})
				if after := e.get(tc.doc, id); code < 400 || after["title"] != "B" || after["fiscal_sign"] != h["fiscal_sign"] || fp.calls.Load() != calls+1 {
					t.Errorf("tasdiqlangan hujjat tahriri: %d %v, %v", code, b, after)
				}
			})
		})
	}
}
