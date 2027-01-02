package uitest

import "testing"

// O180: sahifa keçiksa tepada yuklaniş çizig'i çiqadi, tez oçilganda çiqmaydi va tugagaç yoki xatodan keyin qolmaydi.
func TestUI_LoadBar(t *testing.T) {
	a, _ := savdoApp(t)
	p := savdoPage(t, a)
	const bar = `!document.getElementById("load-bar").hidden`
	p.open("/#/document/Purchase")
	p.until("röyxat", `document.querySelector("main .doc-list .grid tbody tr")`)
	// Har köringanini yozib boradi: qisqa çaqnaş ham bilinadi.
	p.do(`(() => { window.barSeen = 0; new MutationObserver(() => { if (` + bar + `) barSeen++; }).observe(document.getElementById("load-bar"), { attributes: true });
	  const real = window.fetch; window.slowMs = 0; window.fetch = async (u, o) => { if (slowMs && String(u).includes("/api/v1/documents/")) await new Promise((r) => setTimeout(r, slowMs)); return real(u, o); }; })()`)
	p.do(`location.hash = "#/document/CashIn"`)
	p.until("tez sahifa", `document.querySelector("main h1")?.textContent === lbl(metaOf("documents", "CashIn"))`)
	p.do(`new Promise((r) => setTimeout(r, 400))`)
	if got := p.str(`String(barSeen)`); got != "0" {
		t.Errorf("tez sahifada çiziq çiqdi: %s", got)
	}

	p.do(`slowMs = 1200; location.hash = "#/document/Sale"`)
	p.until("çiziq çiqdi", bar+` && document.getElementById("main").getAttribute("aria-busy") === "true"`)
	if got := p.str(`String(document.querySelector("main h1").textContent === lbl(metaOf("documents", "CashIn")))`); got != "true" {
		t.Error("çiziq yangi sahifa bilan birga çiqdi")
	}
	p.screenshot("bar")
	p.until("sahifa keldi", `document.querySelector("main h1").textContent === lbl(metaOf("documents", "Sale"))`)
	p.until("çiziq yöqoldi", `!(`+bar+`) && document.getElementById("main").getAttribute("aria-busy") === "false"`)

	p.expectError("404")
	p.do(`slowMs = 600; location.hash = "#/document/Sale/00000000-0000-4000-8000-000000000000"`)
	p.until("çiziq", bar)
	p.until("xato sahifasi", `document.querySelector("main .alert.err") && !(`+bar+`)`)
}
