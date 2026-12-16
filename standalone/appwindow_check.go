package standalone

import (
	"context"
	"time"
)

// Edge ilova oynasi haqiqatan oçildimi (2026-12-16). Mijoz kompyuterida WebView2 yöq, Edge esa eski (92) edi:
// `msedge --app=...` darhol tugadi, dastur buni "oyna boşqa brauzer jarayoniga topşirildi" deb tuşunib, oynasiz fonda
// kutib qoldi - foydalanuvçi hech narsa körmadi va exe faylini öçira olmadi. Endi jarayon darhol tugasa, interfeys
// sahifasi appWindowGrace içida so'ralişi kutiladi; so'ralmasa oyna oçilmagan hisoblanadi.

// appWindowGrace - Edge/Chrome jarayoni tugagaçdan keyin interfeys sahifasi so'ralişini kutiş vaqti (sekin
// kompyuterda eski brauzerning sovuq ishga tuşişi ham sig'sin).
var appWindowGrace = 15 * time.Second

// waitUIOpened - sahifa so'ralguniça (true), vaqt tugaguniça yoki ctx bekor bo'lguniça (false) kutadi.
// opened yöq bo'lsa (server faollik kuzatişini bermagan) - avvalgi xulq: oçilgan deb hisoblanadi.
func waitUIOpened(ctx context.Context, opened func() bool, limit time.Duration) bool {
	if opened == nil {
		return true
	}
	deadline := time.Now().Add(limit)
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		if opened() {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-t.C:
		}
	}
}

// appWindowFailedMessage - oyna oçilmaganda foydalanuvçiga körsatiladigan xabar (dastur şundan keyin yopiladi).
func appWindowFailedMessage() string {
	return "Dastur oynasi oçilmadi.\n\n" +
		"Bu kompyuterda Microsoft Edge WebView2 komponenti yo'q, Edge brauzeri esa oynani oça olmadi (eski versiya yoki buzilgan).\n\n" +
		"Nima qiliş kerak: WebView2 komponentini örnating (bepul, bir marta):\n" +
		"  - internet bo'lsa: https://go.microsoft.com/fwlink/p/?LinkId=2124703\n" +
		"  - internetsiz: https://developer.microsoft.com/microsoft-edge/webview2/ sahifasidagi \"Evergreen Standalone Installer x64\"\n" +
		"yoki WebView2 \"Fixed Version\" papkasini dastur yoniga \"WebView2\" nomi bilan qöying.\n\n" +
		"Dastur hozir yopiladi."
}
