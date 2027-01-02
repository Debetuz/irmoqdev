package api

import (
	"fmt"
	"testing"
)

// GET /catalogs/{name}/count (O198): röyxat bilan bir xil filtr va qator çegarasi, sahifalaş parametrlari hisobga olinmaydi.
func TestCatalogCount(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		e := roleLockServer(t, pg)
		for i := range 5 {
			e.pastEnv.item(fmt.Sprintf("Olma-%d", i))
		}
		gone := e.pastEnv.item("Olma-eski")
		e.call("POST", "catalogs/Items/"+gone+"/deletion-mark", map[string]any{"deleted": true}, 200)
		for _, c := range []struct {
			qs   string
			want string
		}{
			{"", "6"}, {"?q=Olma", "5"}, {"?q=Olma&include_deleted=true", "6"}, {"?q=Olma&limit=2&offset=4&order=desc", "5"}, {"?q=yoq", "0"},
		} {
			if got := fmt.Sprint(e.call("GET", "catalogs/Items/count"+c.qs, nil, 200)["total"]); got != c.want {
				t.Errorf("count%s = %s, kutilgan %s", c.qs, got, c.want)
			}
		}
		e.call("GET", "catalogs/Items/count?yoq_maydon=1", nil, 400)
		e.call("GET", "catalogs/Yoq/count", nil, 404)
	})
}
