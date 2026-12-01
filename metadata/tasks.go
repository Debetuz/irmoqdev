package metadata

// TaskDef — Ички Топшириқ (Internal Task, §10.2). Document'ga o'xshaydi
// (HeaderFields — CatalogDef.Attributes/DocumentDef.HeaderFields bilan bir
// xil FieldDef mexanizmi), lekin TUBDAN sodda: TabularSections, PostRegisters,
// BasedOn — YO'Q. Bazada saqlanadi (Processor'dan farqli — Processor umuman
// saqlanmaydi).
//
// MUHIM (§10.2 skopi, 2026-08-21 qarori): faqat `completed bool` implicit
// (universal, 1С'dagi Выполнена kabi). "Kerakli rolli xodim" (§10.2 matnida
// aytilgan) uchun ATAYLAB implicit ustun YO'Q — bu §26 (RBAC/rol tizimi,
// hali qurilmagan) ga bog'liq, va har loyihaning o'z Xodim/Foydalanuvchi
// katalogi boshqacha bo'lishi mumkin. Shuning uchun assignee/due_date kabi
// maydonlar — foydalanuvchi o'zi HeaderFields'da oddiy `ref` FieldDef
// sifatida e'lon qiladi (masalan Sale.customer kabi), implicit emas.
//
// Task'ni AVTOMATIK yaratish (Document holat o'zgarganda) — bu Tengo skripti
// KONVENSIYASI (xuddi §8.1 "umumiy modullar" kabi), maxsus engine mexanizmi
// EMAS: DocumentDef.TengoScript o'zi (yoki §10.1 State Machine o'tishini
// nazorat qiluvchi skript) kerakli joyda Task yozuvini yaratadi.
type TaskDef struct {
	Name         string
	Synonyms     LocalizedString
	HeaderFields []FieldDef

	headerMap map[string]FieldDef
}

// Header — sarlavha maydonini nomi bo'yicha O(1) topadi.
func (t *TaskDef) Header(name string) (FieldDef, bool) {
	f, ok := t.headerMap[name]
	return f, ok
}
