//go:build !webview

package standalone

// window_default.go — launcher/window_default.go'ning ataylab nusxasi
// (peer paketlar, AGENTS.md qoida 2, 2026-09-27). Standart build (`-tags
// webview` YO'Q, CGO_ENABLED=0) uchun: native oyna qo'llab-quvvatlanmaydi,
// `Main()` eski (o'zgarmagan) yo'lga o'tadi — foydalanuvchi konsoldagi
// manzilni qo'lda brauzerda ochadi.

func nativeWindowSupported() bool { return false }

func openNativeWindow(url, title, dbPath string) error { return nil }

// openWebViewFallback - bu build'da oyna yo'q (çaqirilmaydi: openNativeWindow hech qachon errAppWindowDetached
// qaytarmaydi).
func openWebViewFallback(url, title string) error { return nil }

// showErrorBox — bu build'da HECH QACHON chaqirilmasligi kerak
// (Main()ning MessageBox yo'li faqat `nativeWindowSupported()==true`
// bo'lganda ishlaydi); shu build'da konsol bor, stderr allaqachon
// ko'rinadi — jim no-op yetarli.
func showErrorBox(title, msg string) {}

// askYesNo — konsolli build'da so'rov yo'q (xato matni konsolda ko'rinadi).
func askYesNo(title, msg string) bool { return false }
