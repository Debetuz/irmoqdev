package api

import (
	"fmt"
	"net/http"
	"testing"
)

// O89: ölçov rejimi nuqtalarda töxtamaydi, natijasi oddiy debug bilan bir xil, hisobotda modul qatorlari ham bor.
func TestDebugTarget_Measure(t *testing.T) {
	onDebugServers(t, func(e debugEnv, client, deal string) {
		t := e.t
		body := map[string]any{"kind": "document", "name": "Deal", "script": "posting", "id": deal,
			"stop_on_entry": true, "breakpoints": []map[string]any{{"file": "", "line": 2}}, "measure": true}
		_, st := e.start(body)
		if st["status"] != "done" {
			t.Fatalf("ölçov töxtab qoldi: %v", st)
		}
		rep, _ := st["profile"].(map[string]any)
		if rep == nil {
			t.Fatalf("hisobot yöq: %v", st)
		}
		counts := map[string]string{}
		for _, l := range rep["lines"].([]any) {
			l := l.(map[string]any)
			counts[fmt.Sprintf("%v:%v", l["file"], l["line"])] = fmt.Sprint(l["count"])
		}
		for place, want := range map[string]string{":1": "1", ":2": "1", ":4": "1", "module:calc:6": "4", "module:base:2": "2"} {
			if counts[place] != want {
				t.Errorf("%s: %q marta, kutilgan %s (%v)", place, counts[place], want, counts)
			}
		}

		body["measure"], body["stop_on_entry"], body["breakpoints"] = false, false, nil
		plain, _ := e.run(body)
		body["measure"] = true
		measured, _ := e.run(body)
		if fmt.Sprint(plain) != fmt.Sprint(measured) {
			t.Errorf("natija farq qildi:\n%v\n%v", plain, measured)
		}

		// Oxiri yöq tsikl ölçovda ham töxtatiladi.
		b, _ := e.ok("tsikl", http.MethodPost, "configurator/debug", map[string]any{"kind": "document", "name": "Deal", "script": "command:busy", "id": deal, "measure": true})
		sid := b["id"].(string)
		st = waitDebug(t, e.ts, sid, 0)
		e.ok("stop", http.MethodPost, "configurator/debug/"+sid+"/command", map[string]any{"op": "stop"})
		if st = e.wait(sid, ver(st)); st["status"] != "stopped" {
			t.Errorf("töxtatiş: %v", st["status"])
		}
	})
}
