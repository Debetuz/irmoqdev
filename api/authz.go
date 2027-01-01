package api

import (
	"net/http"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Ruxsat tekshiruvi (2026-10-01, RBAC birinchi versiyasi): marshrut naqshi (r.Pattern) va HTTP metodi
// bo'yicha "qaysi guruh, qaysi obyekt, qaysi amal" aniqlanadi va foydalanuvchi rollari bilan
// solishtiriladi. Ro'yxatda YO'Q marshrut — faqat admin (xavfsiz standart: yangi endpoint
// ruxsat jadvaliga qo'shilmaguncha oddiy foydalanuvchiga ochilmaydi).

// routeNeed — marshrutga kerak bo'lgan ruxsat.
type routeNeed struct {
	group, action string // obyekt ruxsati (group bo'sh bo'lmasa)
	object        string
	system        string // tizim ruxsati (masalan query)
	open          bool   // faqat autentifikatsiya yetarli
	// hech biri belgilanmasa — faqat admin
}

func needFor(r *http.Request) routeNeed {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	path = strings.Trim(path, "/")
	seg := strings.Split(path, "/")
	first := seg[0]
	get := r.Method == http.MethodGet || r.Method == http.MethodHead
	name := r.PathValue("name")
	pat := r.Pattern
	endsWith := func(suffix string) bool { return strings.HasSuffix(pat, suffix) }

	switch first {
	case "", "schema", "metadata", "storage", "auth", "openapi.json", "support", "events", "background", "approvals": // events: har hodisa o'qish huquqi bo'yicha filtrlanadi (live.go); background: faqat o'z fon ishlari (bgjobs.go)
		return routeNeed{open: true}
	case "settings":
		if len(seg) > 1 && seg[1] == "user" {
			return routeNeed{open: true} // shaxsiy sozlamalar: har kim faqat o'ziniki (kalit loginga bog'liq)
		}
		if get {
			return routeNeed{open: true} // UI ogohlantirishi uchun; o'zgartirish — faqat admin
		}
		return routeNeed{}
	case "help": // B80: qo'llanma - har kirgan foydalanuvchi; obyekt yordami handler'da obyekt ruxsati bilan
		return routeNeed{open: true}
	case "images": // B69: rasm maydonlari - yuklash har kirgan foydalanuvchiga; ko'rish huquqi handler'da (image_access.go)
		return routeNeed{open: true}
	case "import": // faqat faylni jadvalga o'qiydi; yozish — catalogs/documents ruxsati bilan
		return routeNeed{open: true}
	case "history": // obyekt tarixi — obyektni o'qish ruxsati bilan
		g := metadata.PermDocuments
		if len(seg) > 1 && seg[1] == "catalog" {
			g = metadata.PermCatalogs
		}
		return routeNeed{group: g, object: name, action: metadata.ActionRead}
	case "repost":
		if get {
			return routeNeed{open: true} // UI ogohlantirishi; qayta o'tkazish — faqat admin
		}
		return routeNeed{}
	case "bulk-post": // davr böyiça ötkaziş - faqat admin
		return routeNeed{}
	case "constants":
		if get {
			return routeNeed{open: true} // formalarda standart qiymatlar uchun; yozish — faqat admin
		}
		return routeNeed{}
	case "catalogs":
		if get {
			return routeNeed{group: metadata.PermCatalogs, object: name, action: metadata.ActionRead}
		}
		return routeNeed{group: metadata.PermCatalogs, object: name, action: metadata.ActionWrite}
	case "documents":
		switch {
		case endsWith("/unpost-log"):
			return routeNeed{} // o'chirilgan harakatlar izi - faqat admin (yashirin maydon va RLS'ni chetlab o'tadi)
		case endsWith("/approval/decide"):
			return routeNeed{group: metadata.PermDocuments, object: name, action: metadata.ActionRead} // rol handler'da (approval.go)
		case endsWith("/external/result"):
			return routeNeed{} // taşqi tizim natijasini qöl bilan kiritiş - faqat admin (K1)
		case endsWith("/external/prepare"), endsWith("/external/finish"), endsWith("/external/reset"):
			return routeNeed{group: metadata.PermDocuments, object: name, action: metadata.ActionPost}
		case endsWith("/post"):
			return routeNeed{group: metadata.PermDocuments, object: name, action: metadata.ActionPost} // orqa sana - handler'da
		case endsWith("/unpost"):
			return routeNeed{group: metadata.PermDocuments, object: name, action: metadata.ActionUnpost}
		case endsWith("/repost"):
			return routeNeed{group: metadata.PermDocuments, object: name, action: metadata.ActionEditPosted} // yoziş va orqa sana - handler'da
		case endsWith("/on-open"):
			return routeNeed{open: true} // yangi hujjat - yoziş, saqlangani - öqiş huquqi (handler'da: id tanada keladi)
		case get:
			return routeNeed{group: metadata.PermDocuments, object: name, action: metadata.ActionRead}
		default: // create, update, deletion-mark, state, based-on
			return routeNeed{group: metadata.PermDocuments, object: name, action: metadata.ActionWrite}
		}
	case "chart-mappings":
		if endsWith("/materialize") {
			return routeNeed{} // yozadi — faqat admin
		}
		return routeNeed{group: metadata.PermMappings, object: name, action: metadata.ActionRun}
	case "calc-registers":
		if endsWith("/recalculate") {
			return routeNeed{} // yozadi — faqat admin
		}
		return routeNeed{group: metadata.PermCalcRegisters, object: name, action: metadata.ActionRead}
	case "processors":
		return routeNeed{group: metadata.PermProcessors, object: name, action: metadata.ActionRun}
	case "hs": // HTTP servislar (/hs/<Servis>/...; needFor "/api/v1"ni olib tashlaydi, bu yerda prefiks yo'q)
		return routeNeed{group: metadata.PermHTTPServices, object: r.PathValue("service"), action: metadata.ActionRun}
	case "tasks":
		if get {
			return routeNeed{group: metadata.PermTasks, object: name, action: metadata.ActionRead}
		}
		return routeNeed{group: metadata.PermTasks, object: name, action: metadata.ActionWrite}
	case "registers":
		return routeNeed{group: metadata.PermRegisters, object: name, action: metadata.ActionRead}
	case "ledgers":
		return routeNeed{group: metadata.PermAccountingRegisters, object: name, action: metadata.ActionRead}
	case "info-registers":
		if endsWith("/audit") {
			return routeNeed{} // audit izi — faqat admin (u yashirin maydonlar va eski qiymatlarni ham ochadi)
		}
		if get || endsWith("/slice-last") {
			return routeNeed{group: metadata.PermInfoRegisters, object: name, action: metadata.ActionRead}
		}
		return routeNeed{group: metadata.PermInfoRegisters, object: name, action: metadata.ActionWrite}
	case "charts":
		if get {
			return routeNeed{group: metadata.PermCharts, object: name, action: metadata.ActionRead}
		}
		return routeNeed{group: metadata.PermCharts, object: name, action: metadata.ActionWrite}
	case "reports":
		return routeNeed{group: metadata.PermReports, object: name, action: metadata.ActionRun}
	case "bi": // 0.30 BI-0: röyxat - hamma (handler huquq böyiça filtrlaydi), dataset - o'qiş huquqi
		if len(seg) > 1 && seg[1] != "datasets" { // BI-2/3: diagramma, katalog, bazadagi obyektlar, dashbord - huquq handler'da
			return routeNeed{open: true} // (dataset o'qiş, bi_author, egasi, admin)
		}
		if name == "" {
			return routeNeed{open: true}
		}
		if endsWith("/refresh") {
			return routeNeed{} // nusxani yangilaş - faqat admin (BI-1)
		}
		return routeNeed{group: metadata.PermDatasets, object: name, action: metadata.ActionRead}
	case "dashboards": // KPI/trend vidjeti; vidjet hisobotiga huquq handler'da (dashboard_kpi.go)
		return routeNeed{group: metadata.PermDashboards, object: name, action: metadata.ActionRun}
	case "query":
		return routeNeed{system: metadata.SystemQuery}
	case "telegram":
		if len(seg) > 1 && seg[1] == "me" {
			return routeNeed{open: true} // o'z Telegram chatini bog'lash: har kim faqat o'zini (telegram_api.go)
		}
		return routeNeed{}
	case "phone":
		if get && len(seg) > 1 && seg[1] == "calls" {
			return routeNeed{system: metadata.SystemPhoneCalls} // suhbatlar jurnali
		}
		return routeNeed{} // liniya sozlamasi va sinov - faqat admin
	case "ai":
		if endsWith("/chat") || strings.Contains(r.URL.Path, "/ai/actions/") {
			return routeNeed{system: metadata.SystemAI}
		}
		return routeNeed{} // sozlama va sinov - faqat admin
	}
	return routeNeed{} // users, roles, configurator va noma'lum — faqat admin
}

// authorize — p shu so'rovga ruxsatli bo'lsa true.
func authorize(r *http.Request, p *principal) bool {
	if p == nil || p.Admin {
		return true
	}
	need := needFor(r)
	switch {
	case need.open:
		return true
	case need.system != "":
		return p.canSystem(need.system)
	case need.group != "":
		return p.can(need.group, need.object, need.action)
	}
	return false
}

// filterByPerm — metadata javobidagi ro'yxatdan foydalanuvchiga ko'rinmaydigan obyektlarni olib
// tashlaydi (har element "name" kalitiga ega).
func filterByPerm(list []map[string]any, p *principal, group, action string) []map[string]any {
	if p == nil || p.Admin {
		return list
	}
	out := make([]map[string]any, 0, len(list))
	for _, it := range list {
		if n, _ := it["name"].(string); p.can(group, n, action) {
			out = append(out, it)
		}
	}
	return out
}
