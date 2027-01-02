package businesslogic

import (
	"fmt"
	"slices"
	"strings"
)

// Tengo skriptlari uchun yagona til ma'lumotnomasi (B52, 2026-12-01; OneBase "Синтакс-помощник DSL",
// `internal/dsl/langref` namunasi). Konfiguratorda avtoto'ldirish, hover va yordam shu ro'yxatdan quriladi.
// To'liqlik testi (langref_test.go) skriptga kodda qo'shiladigan har global shu yerda tavsiflanganini tekshiradi:
// yangi global qo'shsangiz - shu yerga ham yozing.

// LangItem - global, metod, Tengo builtin yoki kalit so'z.
type LangItem struct {
	Name      string            `json:"name"`
	Kind      string            `json:"kind"`            // global | method | namespace | builtin | keyword
	Owner     string            `json:"owner,omitempty"` // metod egasi: "decimal", "movements", "catalogs", ...
	Contexts  []string          `json:"contexts,omitempty"`
	When      string            `json:"when,omitempty"` // faqat şu şartda bor (WhenBot, ...); böş - doim
	Signature string            `json:"signature,omitempty"`
	Doc       map[string]string `json:"doc,omitempty"` // til -> matn (ru, uz-Cyrl; qolganlari ru ga tushadi)
}

// Skript kontekstlari: qaysi skriptda qaysi global bor.
const (
	CtxPosting   = "posting"       // hujjatni o'tkazish (script_inline, document_extension)
	CtxFill      = "fill"          // asosida kiritish (based_on)
	CtxOnChange  = "on_change"     // forma maydoni o'zgarganda
	CtxProcessor = "processor"     // ishlov, reglament ishi, yangilash ishlovchisi
	CtxHTTP      = "http"          // HTTP servis
	CtxMapping   = "mapping"       // hisoblar rejasi tarjimasi
	CtxFormula   = "formula"       // hisob-kitob turi formulasi (ПВР)
	CtxWrite     = "before_write"  // yozishdan oldingi tekshiruv (B67)
	CtxQuestion  = "post_question" // o'tkazishdan oldingi savol (B67)
	CtxDelete    = "before_delete" // öçirişga belgilaşdan oldin
	CtxUnpost    = "before_unpost" // ötkazişni bekor qilişdan oldin
	CtxOpen      = "on_open"       // hujjat formasi oçilganda
	CtxPrint     = "print"         // bosma shakl maketi skripti (print_forms[].layout.script)
	CtxExternal  = "post_external" // ötkazişdan oldingi taşqi çaqiruv (K1): prepare / finish
	CtxMigration = "migration"     // app.yaml migrations: umumiy yordamçilar (is_filled, ...) va modullar yöq
)

// Kontekst içidagi şartlar (LangItem.When): global faqat şu holatda beriladi.
const (
	WhenExtension = "extension" // document_extension skripti
	WhenBot       = "bot"       // Telegram bot işlovçisi (telegram_bots: handler)
	WhenPhone     = "phone"     // telefon liniyasi işlovi (phone_lines: handler, tools)
	WhenResult    = "result"    // `result:` bölimi bor işlov
	WhenPrepare   = "prepare"   // post_external.prepare
	WhenFinish    = "finish"    // post_external.finish
)

var allCtx = []string{CtxPosting, CtxFill, CtxOnChange, CtxProcessor, CtxHTTP, CtxMapping, CtxFormula, CtxWrite, CtxQuestion, CtxDelete, CtxUnpost, CtxOpen, CtxPrint, CtxExternal}

// everyCtx - allCtx va migratsiya.
var everyCtx = append(append([]string(nil), allCtx...), CtxMigration)

func doc(ru, uz string) map[string]string { return map[string]string{"ru": ru, "uz-Cyrl": uz} }

// LangRef - ma'lumotnoma (tartib - ko'rsatish tartibi).
var LangRef = []LangItem{
	// --- Hujjatni o'tkazish ---
	{Name: "movements", Kind: "global", Contexts: []string{CtxPosting}, Signature: "movements.<Регистр>.add({измерения, ресурсы, movement_kind})",
		Doc: doc("Движения регистра накопления. movement_kind: \"receipt\" (приход) или \"expense\" (расход). Регистр должен быть в post_registers документа.",
			"Жамғариш регистри ҳаракатлари. movement_kind: \"receipt\" (кирим) ёки \"expense\" (чиқим). Регистр ҳужжатнинг post_registers ида бўлиши шарт.")},
	{Name: "entries", Kind: "global", Contexts: []string{CtxPosting}, Signature: "entries.<РегистрБухгалтерии>.add({debit, credit, subconto_dt, subconto_ct, ресурсы})",
		Doc: doc("Проводки регистра бухгалтерии (дебет и кредит - код или имя счета).", "Бухгалтерия регистри проводкалари (дебет ва кредит - ҳисоб коди ёки номи).")},
	{Name: "records", Kind: "global", Contexts: []string{CtxPosting}, Signature: "records.<РегистрСведений>.add({измерения, ресурсы})",
		Doc: doc("Записи регистра сведений, подчиненного регистратору (recorder: true).", "Регистраторга бўйсунувчи маълумот регистри ёзувлари (recorder: true).")},
	{Name: "calculations", Kind: "global", Contexts: []string{CtxPosting}, Signature: "calculations.<РегистрРасчета>.add({calculation_type, period_start, period_end, ...}) / .evaluate(тип, input)",
		Doc: doc("Записи регистра расчета и вычисление формулы вида расчета.", "Ҳисоб-китоб регистри ёзувлари ва ҳисоб-китоб тури формуласини ҳисоблаш.")},
	{Name: "balances", Kind: "global", Contexts: []string{CtxPosting}, Signature: "balances.<Регистр>.get({измерения}[, дата]) / .list({фильтр})",
		Doc: doc("Остатки регистра накопления (с блокировкой и повторной проверкой при проведении). Запрет отрицательного остатка - не в скрипте, а в регистре: `non_negative: true` у ресурса (платформа проверяет и при проведении, и при отмене проведения); выключаемый настройкой - `non_negative: {unless: <булева константа>}`.",
			"Жамғариш регистри қолдиқлари (ўтказишда қулф ва қайта текширув билан). Манфий қолдиқ тақиғи - скриптда эмас, регистрда: ресурсда `non_negative: true` (платформа ўтказишда ҳам, бекор қилишда ҳам текширади); созлама билан ўчириладиган - `non_negative: {unless: <bool константа>}`.")},
	{Name: "ledger_balances", Kind: "global", Contexts: []string{CtxPosting}, Signature: "ledger_balances.<РегистрБухгалтерии>.get({account}) / .list({account, as_of})",
		Doc: doc("Остаток по счету: <ресурс> (дебет минус кредит), <ресурс>_debit, <ресурс>_credit.", "Ҳисоб қолдиғи: <ресурс> (дебет минус кредит), <ресурс>_debit, <ресурс>_credit.")},
	{Name: "header", Kind: "global", Contexts: []string{CtxPosting, CtxOnChange, CtxOpen, CtxPrint}, Signature: "header.<поле>",
		Doc: doc("Реквизиты шапки документа (decimal - строкой: decimal(header.x)).", "Ҳужжат шапкаси реквизитлари (decimal - матн: decimal(header.x)).")},
	{Name: "prefetch", Kind: "global", Contexts: []string{CtxPosting}, Signature: "prefetch",
		Doc: doc("Заранее прочитанные остатки (устаревший способ; используйте balances.<Регистр>.get).", "Олдиндан ўқилган қолдиқлар (эски усул; balances.<Регистр>.get ишлатинг).")},
	{Name: "operative", Kind: "global", Contexts: []string{CtxPosting}, Signature: "operative",
		Doc: doc("true - оперативное проведение (дата документа = сегодня): контролируйте остатки.", "true - оператив ўтказиш (ҳужжат санаси = бугун): қолдиқни назорат қилинг.")},
	{Name: "document_id", Kind: "global", Contexts: []string{CtxPosting, CtxPrint}, Signature: "document_id",
		Doc: doc("Идентификатор проводимого документа.", "Ўтказилаётган ҳужжат идентификатори.")},
	{Name: "period", Kind: "global", Contexts: []string{CtxPosting}, Signature: "period",
		Doc: doc("Дата проведения (RFC3339). В документе, закрывающем период, - конец его дня.", "Ўтказиш санаси (RFC3339). Даврни ёпувчи ҳужжатда - шу куннинг охири.")},
	{Name: "doc_movements", Kind: "global", Contexts: []string{CtxPosting}, When: WhenExtension, Signature: "doc_movements.<Регистр>",
		Doc: doc("Только в расширении документа: движения, уже записанные основным скриптом.", "Фақат ҳужжат кенгайтмасида: асосий скрипт ёзган ҳаракатлар.")},

	// --- Asosida kiritish ---
	{Name: "source", Kind: "global", Contexts: []string{CtxFill}, Signature: "source.<поле>, source.id",
		Doc: doc("Документ-основание: шапка и id; табличные части - глобалами по имени.", "Асос ҳужжат: шапка ва id; жадвал қисмлари - номи бўйича глобал.")},
	{Name: "fill", Kind: "global", Contexts: []string{CtxFill}, Signature: "fill.header.set({...}) / fill.<ТабличнаяЧасть>.add({...})",
		Doc: doc("Заполнение нового документа (в базу ничего не пишется).", "Янги ҳужжатни тўлдириш (базага ҳеч нарса ёзилмайди).")},

	// --- Forma maydoni o'zgarganda va forma oçilganda ---
	{Name: "row", Kind: "global", Contexts: []string{CtxOnChange}, Signature: "row.<поле>",
		Doc: doc("Текущая строка табличной части.", "Жадвал қисмининг жорий қатори.")},
	{Name: "set_header", Kind: "global", Contexts: []string{CtxOnChange, CtxOpen}, Signature: "set_header({поле: значение})",
		Doc: doc("Установить реквизиты шапки в форме. В on_open - только у нового документа (if is_new).", "Формада шапка реквизитларини ўрнатиш. on_open да фақат янги ҳужжатда (if is_new).")},
	{Name: "set_row", Kind: "global", Contexts: []string{CtxOnChange}, Signature: "set_row({поле: значение})",
		Doc: doc("Установить поля текущей строки.", "Жорий қатор майдонларини ўрнатиш.")},

	// --- Yozish, o'tkazish, bekor qiliş va öçirişdan oldin (B67) ---
	{Name: "object", Kind: "global", Contexts: []string{CtxDelete, CtxUnpost}, Signature: "object.<поле>, object.date, .number, .state, .posted",
		Doc: doc("Объект в базе перед пометкой на удаление или отменой проведения: реквизиты справочника или шапка документа (decimal - число decimal, дата - строка RFC3339); у документа также date, number (при numbering), state (при states) и posted. Табличные части - глобалами по имени.",
			"Ўчиришга белгилаш ёки ўтказишни бекор қилишдан олдин базадаги объект: маълумотнома реквизитлари ёки ҳужжат шапкаси (decimal - decimal сон, сана - RFC3339 матн); ҳужжатда date, number (numbering бўлса), state (states бўлса) ва posted ҳам. Жадвал қисмлари - номи бўйича глобал.")},
	{Name: "object", Kind: "global", Contexts: []string{CtxWrite, CtxQuestion, CtxExternal}, Signature: "object.<поле>",
		Doc: doc("Записываемые значения: реквизиты справочника или шапка документа (decimal - число decimal, дата - строка RFC3339). Табличные части документа - глобалами по имени.",
			"Ёзиладиган қийматлар: маълумотнома реквизитлари ёки ҳужжат шапкаси (decimal - decimal сон, сана - RFC3339 матн). Ҳужжат жадвал қисмлари - номи бўйича глобал.")},
	{Name: "is_new", Kind: "global", Contexts: []string{CtxWrite, CtxQuestion, CtxOpen}, Signature: "is_new",
		Doc: doc("true - объект создается (в on_open - форма нового документа), false - изменяется.", "true - объект яратилмоқда (on_open да - янги ҳужжат формаси), false - ўзгартирилмоқда.")},
	{Name: "id", Kind: "global", Contexts: []string{CtxWrite, CtxQuestion, CtxDelete, CtxUnpost, CtxOpen, CtxExternal}, Signature: "id",
		Doc: doc("Идентификатор объекта (пусто при создании).", "Объект идентификатори (яратишда бўш).")},
	{Name: "user", Kind: "global", Contexts: []string{CtxWrite, CtxQuestion, CtxDelete, CtxUnpost, CtxOpen, CtxExternal}, Signature: "user",
		Doc: doc("Имя пользователя (пусто, если вход не включен).", "Фойдаланувчи номи (кириш ёқилмаган бўлса бўш).")},
	{Name: "set", Kind: "global", Contexts: []string{CtxWrite}, Signature: "set({поле: значение})",
		Doc: doc("Изменить записываемые значения (проверяются как ввод пользователя).", "Ёзиладиган қийматларни ўзгартириш (фойдаланувчи киритгани каби текширилади).")},
	{Name: "ask", Kind: "global", Contexts: []string{CtxQuestion}, Signature: "ask(\"вопрос\" | {ru: \"...\", en: \"...\"})",
		Doc: doc("Спросить пользователя перед проведением: при согласии скрипт выполняется повторно с confirmed = true.", "Ўтказишдан олдин фойдаланувчидан сўраш: рози бўлса скрипт confirmed = true билан қайта бажарилади.")},
	{Name: "confirmed", Kind: "global", Contexts: []string{CtxWrite, CtxQuestion}, Signature: "confirmed",
		Doc: doc("true - пользователь уже ответил \"да\" на вопрос ask.", "true - фойдаланувчи ask саволига \"ҳа\" деб жавоб берган.")},

	// --- Ishlov ---
	{Name: "params", Kind: "global", Contexts: []string{CtxProcessor}, Signature: "params.<параметр>",
		Doc: doc("Параметры обработки.", "Ишлов параметрлари.")},
	{Name: "catalogs", Kind: "global", Contexts: []string{CtxProcessor, CtxHTTP}, Signature: "catalogs.<Справочник>.add({...}) / .set(id, {...})",
		Doc: doc("Создание и изменение элементов справочника (записывается одной транзакцией после скрипта).", "Маълумотнома элементларини яратиш ва ўзгартириш (скриптдан кейин битта транзакцияда ёзилади).")},
	{Name: "log", Kind: "global", Contexts: []string{CtxProcessor, CtxHTTP}, Signature: "log(значение, ...)",
		Doc: doc("Сообщение в результат обработки (журнал).", "Ишлов натижасига хабар (журнал).")},

	{Name: "progress", Kind: "global", Contexts: []string{CtxProcessor}, Signature: "progress(выполнено, всего[, \"текст\"])",
		Doc: doc("Ход фоновой обработки (background: true): полоса прогресса у пользователя; в обычной обработке игнорируется.", "Фон ишловининг ҳолати (background: true): фойдаланувчида прогресс чизиғи; оддий ишловда эътиборсиз қолдирилади.")},
	{Name: "notify", Kind: "global", Contexts: []string{CtxPosting, CtxProcessor, CtxHTTP}, Signature: "notify(кому, \"текст\"[, link.list(...)])",
		Doc: doc("Уведомление в браузер (кому: логин, \"role:Имя\" или \"*\" - все в сети); отправляется после успешного завершения действия. Третий аргумент - ссылка (link.list / link.report / link.form): по щелчку откроется список с отбором, отчёт или форма.", "Браузерга билдиришнома (кимга: логин, \"role:Ном\" ёки \"*\" - ҳамма онлайн); амал муваффақиятли тугагач юборилади. Учинчи аргумент - ҳавола (link.list / link.report / link.form): босилса отборли рўйхат, ҳисобот ёки форма очилади.")},
	{Name: "link", Kind: "global", Contexts: []string{CtxPosting, CtxProcessor, CtxHTTP}, Signature: "link.list(\"Document.Sale\", {customer: id}) / link.report(\"Fines\", {master: id}) / link.form(\"Document.Sale\", id)",
		Doc: doc("Ссылка на список с отбором, отчёт с параметрами или форму объекта (строка \"#/...\") - для notify, Telegram или текста. Объект и ключи отбора проверяются по схеме; права и ограничения по строкам проверяются при открытии.", "Отборли рўйхат, параметрли ҳисобот ёки объект формасига ҳавола (\"#/...\" матни) - notify, Telegram ёки матн учун. Объект ва отбор калитлари схема бўйича текширилади; ҳуқуқ ва қатор чекловлари очилганда текширилади.")},
	{Name: "list", Kind: "method", Owner: "link", Signature: "link.list(объект[, {поле: значение}])",
		Doc: doc("Объект: Catalog.X, Document.X, Task.X, Register.X, InfoRegister.X. Отбор - равенство; для даты - поле__from / поле__to.", "Объект: Catalog.X, Document.X, Task.X, Register.X, InfoRegister.X. Отбор - тенглик; сана учун - майдон__from / майдон__to.")},
	{Name: "report", Kind: "method", Owner: "link", Signature: "link.report(отчёт[, {параметр: значение}])",
		Doc: doc("Отчёт откроется с заполненными параметрами и сразу сформируется.", "Ҳисобот параметрлари тўлдирилган ҳолда очилади ва дарҳол тузилади.")},
	{Name: "form", Kind: "method", Owner: "link", Signature: "link.form(объект, id)",
		Doc: doc("Форма элемента справочника, документа или задачи.", "Маълумотнома элементи, ҳужжат ёки топшириқ формаси.")},
	{Name: "open_list", Kind: "global", Contexts: []string{CtxProcessor}, Signature: "open_list(\"Document.Sale\", {customer: id})",
		Doc: doc("После успешной обработки у пользователя откроется список с отбором (до 5 страниц за запуск; одна - открывается сразу, несколько - ссылками).", "Ишлов муваффақиятли тугагач фойдаланувчида отборли рўйхат очилади (бир ишга туширишда 5 тагача саҳифа; биттаси - дарҳол очилади, бир нечтаси - ҳаволалар).")},
	{Name: "open_report", Kind: "global", Contexts: []string{CtxProcessor}, Signature: "open_report(\"Fines\", {master: id})",
		Doc: doc("Как open_list, но отчёт: параметры заполнены, отчёт сразу сформирован.", "open_list каби, лекин ҳисобот: параметрлар тўлдирилган, ҳисобот дарҳол тузилган.")},
	{Name: "open_form", Kind: "global", Contexts: []string{CtxProcessor}, Signature: "open_form(\"Document.Sale\", id)",
		Doc: doc("Как open_list, но форма объекта (например созданного обработкой документа).", "open_list каби, лекин объект формаси (масалан ишлов яратган ҳужжат).")},
	// --- Bosma shakl maketi ---
	{Name: "layout", Kind: "global", Contexts: []string{CtxPrint}, Signature: "layout.area(\"область\"[, {параметры}])",
		Doc: doc("Область макета печатной формы: {area, params}; параметры можно дописать: a.params.item = ...", "Босма шакл макети соҳаси: {area, params}; параметрларни қўшиш мумкин: a.params.item = ...")},
	{Name: "sheet", Kind: "global", Contexts: []string{CtxPrint}, Signature: "sheet.put(область) / sheet.new_page()",
		Doc: doc("Табличный документ: вывести область (Вывести) или начать новую страницу. Числа форматируйте fmt_num.", "Жадвал ҳужжат: соҳани чиқариш ёки янги саҳифа. Сонларни fmt_num билан форматланг.")},
	{Name: "outbox", Kind: "global", Contexts: []string{CtxPosting}, Signature: "outbox.send(\"адрес\", {path, body, method, headers, key})",
		Doc: doc("Сообщение во внешнюю систему (ЭСФ, чек, SMS): записывается в транзакции проведения, отправляется после фиксации с повторами и Idempotency-Key (key - защита от повторной отправки при перепроведении). Адрес объявлен в app.yaml outbox_endpoints, URL и ключ - в настройке администратора.",
			"Ташқи тизимга хабар (ЭҲФ, чек, SMS): ўтказиш транзакциясида ёзилади, тасдиқлангандан кейин қайта уринишлар ва Idempotency-Key билан юборилади (key - қайта ўтказишда такрор юборилмаслиги учун). Манзил app.yaml outbox_endpoints да, URL ва калит - администратор созламасида.")},
	{Name: "email", Kind: "method", Owner: "outbox", Contexts: []string{CtxPosting}, Signature: "outbox.email(\"адрес\", {to, cc, subject, text, key})",
		Doc: doc("Письмо через ту же очередь: отправляется после проведения через SMTP, с повторами. to/cc - адрес или список адресов. У адреса в настройке URL smtp://логин@сервер:587 (или smtps://...:465), заголовки Password и From.",
			"Хат худди шу навбат орқали: ўтказишдан кейин SMTP билан, қайта уринишлар билан юборилади. to/cc - манзил ёки манзиллар рўйхати. Манзил созламасида URL smtp://логин@сервер:587 (ёки smtps://...:465), Password ва From сарлавҳалари.")},
	// --- HTTP servis ---
	{Name: "request", Kind: "global", Contexts: []string{CtxHTTP}, Signature: "request.method, .path, .params, .query, .body, .user",
		Doc: doc("Входящий HTTP-запрос.", "Кирувчи HTTP сўров.")},
	{Name: "respond", Kind: "global", Contexts: []string{CtxHTTP}, Signature: "respond(статус[, тело])",
		Doc: doc("Ответ HTTP-сервиса.", "HTTP сервис жавоби.")},
	{Name: "documents", Kind: "global", Contexts: []string{CtxProcessor, CtxHTTP}, Signature: "documents.<Документ>.add({header: {...}, sections: {...}})",
		Doc: doc("Создание документа из HTTP-сервиса (через буфер, одной транзакцией).", "HTTP сервисдан ҳужжат яратиш (буфер орқали, битта транзакцияда).")},

	// --- post_external (K1) ---
	{Name: "request", Kind: "global", Contexts: []string{CtxExternal}, When: WhenPrepare, Signature: "request({url, method, headers, body})",
		Doc: doc("prepare: один HTTP-запрос во внешнюю систему (фискальный чек, ЭСФ, маркировка). body - текст или карта (-> JSON). Отправляет платформа (server) или браузер кассира (client, только 127.0.0.1/localhost).",
			"prepare: ташқи тизимга битта HTTP сўров (фискал чек, ЭҲФ, маркировка). body - матн ёки харита (-> JSON). Платформа (server) ёки кассир браузери (client, фақат 127.0.0.1/localhost) юборади.")},
	{Name: "response", Kind: "global", Contexts: []string{CtxExternal}, When: WhenFinish, Signature: "response.status, .body, .json",
		Doc: doc("finish: ответ внешней системы. Поле error в JSON читается как response.json[\"error\"] (error - ключевое слово Tengo).",
			"finish: ташқи тизим жавоби. JSON'даги error майдони response.json[\"error\"] билан ўқилади (error - Tengo калит сўзи).")},
	{Name: "result", Kind: "global", Contexts: []string{CtxExternal}, Signature: "result({поле: значение})",
		Doc: doc("finish: подтверждение внешней системы в поля шапки (result_fields). reject(...) - система отказала, документ остаётся черновиком. В prepare вместо request(...) - результат сразу, без запроса (тестовый режим).",
			"finish: ташқи тизим тасдиғи сарлавҳа майдонларига (result_fields). reject(...) - тизим рад этди, ҳужжат қоралама бўлиб қолади. prepare'да request(...) ўрнига - натижа дарҳол, сўровсиз (синов режими).")},
	{Name: "unknown", Kind: "global", Contexts: []string{CtxExternal}, When: WhenFinish, Signature: "unknown(\"сообщение\")",
		Doc: doc("finish: ответ пришёл, но непонятно, создан ли чек: документ остаётся в состоянии \"результат неизвестен\", повторно не отправляется.",
			"finish: жавоб келди, лекин чек чиққан-чиқмагани аниқ эмас: ҳужжат \"натижа номаълум\" ҳолатида қолади, қайта юборилмайди.")},

	// --- Mapping ---
	{Name: "entry", Kind: "global", Contexts: []string{CtxMapping}, Signature: "entry.<поле>",
		Doc: doc("Исходная проводка для перевода в другой план счетов.", "Бошқа ҳисоблар режасига ўгириладиган асл проводка.")},
	{Name: "emit", Kind: "global", Contexts: []string{CtxMapping}, Signature: "emit({debit, credit, ...})",
		Doc: doc("Выдать переведенную проводку (можно несколько).", "Ўгирилган проводкани бериш (бир нечта бўлиши мумкин).")},

	// --- Hisob-kitob turi formulasi ---
	{Name: "input", Kind: "global", Contexts: []string{CtxFormula}, Signature: "input.<поле>",
		Doc: doc("Входные данные формулы вида расчета (decimal - строкой).", "Ҳисоб-китоб тури формуласининг кирувчи маълумотлари (decimal - матн).")},
	{Name: "result", Kind: "global", Contexts: []string{CtxFormula}, Signature: "result.<ресурс> = значение",
		Doc: doc("Результат формулы: заполните ресурсы.", "Формула натижаси: ресурсларни тўлдиринг.")},

	// --- Umumiy ---
	{Name: "query", Kind: "global", Contexts: []string{CtxPosting, CtxFill, CtxOnChange, CtxProcessor, CtxHTTP, CtxWrite, CtxQuestion, CtxDelete, CtxUnpost, CtxOpen, CtxPrint, CtxExternal}, Signature: "query.run(\"SELECT ...\", {Параметр: значение})",
		Doc: doc("Запрос на языке запросов IRMOQ (только чтение). Для контроля остатков - balances, не query.", "IRMOQ сўров тилида сўров (фақат ўқиш). Қолдиқ назорати учун - balances, query эмас.")},
	{Name: "decimal", Kind: "global", Contexts: everyCtx, Signature: "decimal(\"10.50\")",
		Doc: doc("Точное число. Деньги и количества - только decimal (не float). Операторы: + - * /, слева decimal.", "Аниқ сон. Пул ва миқдор - фақат decimal (float эмас). Операторлар: + - * /, чапда decimal.")},
	{Name: "allocate", Kind: "global", Contexts: []string{CtxPosting}, Signature: "allocate(сумма, базы[, scale])",
		Doc: doc("Пропорционально распределить сумму по базам; остаток округления - в последнюю строку.", "Суммани базалар бўйича мутаносиб тақсимлаш; яхлитлаш қолдиғи охирги қаторга.")},
	{Name: "migrate", Kind: "global", Contexts: []string{CtxMigration}, Signature: "migrate.fill_null(цель, колонка, значение) / migrate.ensure_catalog(справочник, поле, значение[, реквизиты]) / migrate.ensure_constant(имя[, значение]) / migrate.lang",
		Doc: doc("Только в скрипте миграции (app.yaml migrations): заполнить NULL-измерения; найти или создать элемент справочника; прочитать константу или заполнить пустую; migrate.lang - язык программы.", "Фақат миграция скриптида (app.yaml migrations): NULL ўлчовларни тўлдириш; маълумотнома элементини топиш ёки яратиш; константани ўқиш ёки бўшини тўлдириш; migrate.lang - дастур тили.")},
	{Name: "http", Kind: "global", Contexts: []string{CtxProcessor}, Signature: "http.get(url[, headers]) / http.post(url, body[, headers]) / http.call(имя, метод, путь[, body[, headers]])",
		Doc: doc("Внешний HTTP-клиент (только для обработчиков; разрешённые домены в app.yaml http_allowed_domains). body - текст или map/массив: они уходят как JSON, decimal - строкой.", "Ташқи HTTP мижоз (фақат ишловларда; рухсат этилган доменлар app.yaml http_allowed_domains да). body - матн ёки map/массив: улар JSON бўлиб кетади, decimal - сатр.")},
	{Name: "call", Kind: "method", Owner: "http", Signature: "http.call(\"имя\", \"POST\", \"/путь\"[, body[, headers]])",
		Doc: doc("Запрос к именованному сервису (app.yaml http_endpoints): адрес и ключи - в Система -> Внешние сервисы, в скрипт не попадают. Ответ {status, body, json}. changes_data: true у сервиса - ИИ-инструмент даже GET отправит только после подтверждения.", "Номли хизматга сўров (app.yaml http_endpoints): манзил ва калитлар - Система -> Внешние сервисы да, скриптга тушмайди. Жавоб {status, body, json}. Хизматда changes_data: true бўлса, СИ асбоби GET ни ҳам фақат тасдиқдан кейин юборади.")},
	{Name: "telegram", Kind: "global", Contexts: []string{CtxProcessor}, Signature: "telegram.send(бот, кому, текст | {text, buttons, file}) / telegram.link_code(бот, элемент) / telegram.link_chat(элемент)",
		Doc: doc("Telegram (app.yaml telegram_bots): сообщения уходят после успешного завершения обработки через очередь с повторами; кому - id элемента справочника (link: Catalog.X), имя пользователя (link: users) или \"chat:<id>\".", "Telegram (app.yaml telegram_bots): хабарлар ишлов муваффақиятли тугагач навбат орқали қайта уриниш билан кетади; кимга - маълумотнома элементи id'си (link: Catalog.X), фойдаланувчи номи (link: users) ёки \"chat:<id>\".")},
	{Name: "send", Kind: "method", Owner: "telegram", Signature: "telegram.send(\"clients\", id, {text, buttons: [[\"Текст\", \"данные\"]], file})",
		Doc: doc("Отправить сообщение во все привязанные чаты получателя (заблокировавшие бота пропускаются). Текст {\"uz-Cyrl\": \"...\", ru: \"...\"} уходит каждому на его языке.", "Қабул қилувчининг барча боғланган чатларига хабар юбориш (ботни блоклаганлар ўтказиб юборилади). {\"uz-Cyrl\": \"...\", ru: \"...\"} матни ҳар кимга ўз тилида кетади.")},
	{Name: "broadcast", Kind: "method", Owner: "telegram", Signature: "telegram.broadcast(\"clients\", {to: [id...] | \"all\", text, buttons, file, kind: \"ad\" | \"service\", at})",
		Doc: doc("Массовая рассылка после успешного завершения обработки: по очереди, ~25 сообщений в секунду; ad не уходит отписавшимся (/stop), заблокировавшие пропускаются, файл загружается один раз. Возвращает id; состояние - Система -> Telegram -> Рассылки.", "Оммавий юбориш ишлов муваффақиятли тугагач: навбат билан, секундига ~25 хабар; ad обунадан чиққанларга (/stop) бормайди, блоклаганлар ўтказиб юборилади, файл бир марта юкланади. id қайтаради; ҳолати - Система -> Telegram -> Рассылки.")},
	{Name: "link_code", Kind: "method", Owner: "telegram", Signature: "telegram.link_code(\"clients\", id)",
		Doc: doc("Одноразовая ссылка t.me/<бот>?start=<код>: по ней чат привязывается к элементу справочника.", "Бир марталик t.me/<бот>?start=<код> ҳавола: у орқали чат маълумотнома элементига боғланади.")},
	{Name: "link_chat", Kind: "method", Owner: "telegram", Signature: "telegram.link_chat(id)",
		Doc: doc("Только бот с register: contact и только когда в этом сообщении клиент прислал СВОЙ телефон (message.contact.own == true): привязать этот чат к элементу справочника (найденному по телефону или созданному catalogs.X.add). Привязка выполняется после успешного завершения обработки.", "Фақат register: contact боти ва фақат шу хабарда мижоз ЎЗ телефонини юборганда (message.contact.own == true): шу чатни маълумотнома элементига боғлаш (телефон бўйича топилган ёки catalogs.X.add билан яратилган). Боғлаш ишлов муваффақиятли тугагач бажарилади.")},
	{Name: "message", Kind: "global", Contexts: []string{CtxProcessor}, When: WhenBot, Signature: "message.text / voice_text / callback / file / from / target / linked / chat_id / event / contact / lang / languages / lang_buttons",
		Doc: doc("Только в обработчике бота (telegram_bots handler): входящее сообщение. linked - чат привязан (target - id элемента); не привязанному чату показывайте только открытые данные (товары, цены). event: \"start\" - /start непривязанного чата (register: contact), \"linked\" - только что привязан кодом. contact: {phone \"+998...\", first_name, last_name, own} - клиент нажал кнопку отправки телефона; own == true - это его собственный номер (подтверждён Telegram). callback - данные нажатой inline-кнопки. Голос переведён в текст (voice_text), если ИИ настроен. lang - язык чата: при languages: [uz-Cyrl, ru] у бота клиент выбирает его на /start (или /til), from.language - только язык приложения Telegram; lang_buttons - готовые кнопки остальных включённых языков для меню (пусто, если язык один), languages - включённые языки; event \"language\" - клиент сменил язык.", "Фақат бот ишловчисида (telegram_bots handler): келган хабар. linked - чат боғланган (target - элемент id'си); боғланмаган чатга фақат очиқ маълумот (маҳсулот, нарх) кўрсатинг. event: \"start\" - боғланмаган чатнинг /start (register: contact), \"linked\" - код билан ҳозир боғланди. contact: {phone \"+998...\", first_name, last_name, own} - мижоз телефон юбориш тугмасини босди; own == true - бу ўз рақами (Telegram тасдиқлаган). callback - босилган inline тугма маълумоти. Овоз СИ созланган бўлса матнга айлантирилган (voice_text). lang - чат тили: ботда languages: [uz-Cyrl, ru] бўлса мижоз уни /start да (ёки /til) танлайди, from.language эса фақат Telegram иловасининг тили; lang_buttons - қолган ёқилган тилларнинг меню учун тайёр тугмалари (битта тил бўлса бўш), languages - ёқилган тиллар; event \"language\" - мижоз тилни алмаштирди.")},
	{Name: "reply", Kind: "global", Contexts: []string{CtxProcessor}, When: WhenBot, Signature: "reply(текст | {text, buttons: [[\"Текст\", \"данные\"]], file, contact_button: \"Отправить телефон\", remove_keyboard: true})",
		Doc: doc("Только в обработчике бота: ответ в тот же чат. buttons - inline-кнопки (данные возвращаются в message.callback, до 64 байт). contact_button - кнопка под полем ввода, отправляет телефон клиента (message.contact); remove_keyboard - убрать её. contact_button нельзя вместе с buttons. Вместо текста можно {\"uz-Cyrl\": \"...\", ru: \"...\"}: уйдёт на языке чата; lang: \"ru\" - язык только этого сообщения.", "Фақат бот ишловчисида: шу чатга жавоб. buttons - inline тугмалар (маълумоти message.callback га қайтади, 64 байтгача). contact_button - ёзиш майдони остидаги тугма, мижоз телефонини юборади (message.contact); remove_keyboard - уни ёпиш. contact_button билан buttons бирга бўлмайди. Матн ўрнига {\"uz-Cyrl\": \"...\", ru: \"...\"} берса бўлади: чат тилида кетади; lang: \"ru\" - фақат шу хабар тили.")},
	{Name: "call", Kind: "global", Contexts: []string{CtxProcessor}, When: WhenPhone, Signature: "call.event / line / id / test / phone / phone_trust / languages / tool / rows / offered / heard / answer / reason / duration / transcript / orders",
		Doc: doc("Только в обработках телефонной линии (app.yaml phone_lines). event: \"start\" - обработчик готовит разговор (call.start или call.refuse), \"tool\" - ИИ вызвал инструмент (параметры в params, строки в call.rows, ответ - call.reply), \"end\" - разговор закончен (reason, duration в секундах, transcript, orders - созданные черновики). phone - номер от оператора, phone_trust: \"network\" или \"none\" (скрыт); номер, названный голосом, приходит только в params и к клиенту не привязывается. test - проба с микрофоном из настроек, а не звонок клиента. offered - сохранённое предложение (call.offer), answer - слова клиента после него. Запросы идут с правами роли линии.", "Фақат телефон линияси ишловларида (app.yaml phone_lines). event: \"start\" - суҳбатни тайёрлаш (call.start ёки call.refuse), \"tool\" - СИ асбоб чақирди (параметрлар params да, қаторлар call.rows да, жавоб - call.reply), \"end\" - суҳбат тугади (reason, duration сонияда, transcript, orders - тузилган қораламалар). phone - оператор берган рақам, phone_trust: \"network\" ёки \"none\" (яширин); оғзаки айтилган рақам фақат params да келади ва мижозга боғланмайди. test - созламадан микрофон билан синов, мижоз қўнғироғи эмас. offered - сақланган таклиф (call.offer), answer - ундан кейинги мижоз гапи. Сўровлар линия роли ҳуқуқи билан бажарилади.")},
	{Name: "start", Kind: "method", Owner: "call", Signature: "call.start({instructions: \"...\", begin: \"...\"})",
		Doc: doc("Событие start: указания роботу (что продаёт, как говорит) и, если нужно, первая фраза-подсказка begin. Без call.start трубка не поднимается.", "start ҳодисаси: роботга кўрсатма (нима сотади, қандай гаплашади) ва керак бўлса биринчи туртки begin. call.start бўлмаса гўшак кўтарилмайди.")},
	{Name: "refuse", Kind: "method", Owner: "call", Signature: "call.refuse(\"причина\")",
		Doc: doc("Событие start: не отвечать на этот звонок (например, нерабочее время); причина попадёт в журнал.", "start ҳодисаси: бу қўнғироққа жавоб бермаслик (масалан иш вақти эмас); сабаби журналга ёзилади.")},
	{Name: "reply", Kind: "method", Owner: "call", Signature: "call.reply({...})",
		Doc: doc("Событие tool: данные для ИИ - только то, что можно произнести вслух. id элементов не передавайте, используйте call.ref.", "tool ҳодисаси: СИга бериладиган маълумот - фақат овоз чиқариб айтиш мумкин бўлгани. Элемент id сини берманг, call.ref ишлатинг.")},
	{Name: "offer", Kind: "method", Owner: "call", Signature: "call.offer({...})",
		Doc: doc("Событие tool: предложение клиенту (строки, цены, сумма). Платформа хранит его и отдаёт инструменту с needs_offer: true в call.offered только после того, как робот произнёс его целиком и клиент ответил. Если в таком инструменте цена изменилась - снова call.offer, запись не выполняется.", "tool ҳодисаси: мижозга таклиф (қаторлар, нархлар, сумма). Платформа уни сақлайди ва needs_offer: true асбобига call.offered да фақат робот уни тўлиқ айтиб, мижоз жавоб бергандан кейин беради. Шундай асбобда нарх ўзгарган бўлса - яна call.offer, ёзув бажарилмайди.")},
	{Name: "callback", Kind: "method", Owner: "call", Signature: "call.callback()",
		Doc: doc("Событие tool: робот говорит клиенту, что продавец перезвонит (нет цены, магазин не настроен). Если за разговор заказ не записан, ответственный сотрудник получит уведомление. Вызывайте до reject.", "tool ҳодисаси: робот мижозга «сотувчи қайта қўнғироқ қилади» дейди (нархи йўқ, созлама тўлиқ эмас). Суҳбатда буюртма ёзилмаса, масъул ходимга хабар боради. reject дан олдин чақиринг.")},
	{Name: "ref", Kind: "method", Owner: "call", Signature: "call.ref(\"Catalog.Items\", id)",
		Doc: doc("Короткий номер элемента для ИИ. Инструмент получает его в параметре type: ref и в скрипте это снова id; номер, которого не было в этом разговоре, отклоняется.", "СИ учун элементнинг қисқа рақами. Асбоб уни type: ref параметрида олади, скриптда у яна id бўлади; шу суҳбатда берилмаган рақам рад этилади.")},
	{Name: "preview", Kind: "global", Contexts: []string{CtxProcessor}, When: WhenResult, Signature: "preview",
		Doc: doc("Этап обработки с таблицей результата (`result:`): true - чтение (только заполнить таблицу), false - выполнение отмеченных строк.",
			"Натижа жадвали бор ишлов (`result:`) босқичи: true - ўқиш (фақат жадвални тўлдириш), false - белгиланган қаторларни бажариш.")},
	{Name: "selected", Kind: "global", Contexts: []string{CtxProcessor}, When: WhenResult, Signature: "selected(ключ)",
		Doc: doc("Отметил ли пользователь строку результата с этим ключом (на этапе чтения - всегда false).",
			"Фойдаланувчи шу калитли натижа қаторини белгилаганми (ўқиш босқичида доим false).")},
	{Name: "result", Kind: "global", Contexts: []string{CtxProcessor}, When: WhenResult, Signature: "result.add(ключ, {поле: значение}[, {status, note, mark}])",
		Doc: doc("Добавить строку в таблицу результата обработки (раздел `result:`).", "Ишлов натижа жадвалига қатор қўшиш (`result:` бўлими).")},
	{Name: "dataset", Kind: "global", Contexts: []string{CtxProcessor}, Signature: "dataset.put(\"Plan\", [{ustun: qiymat}, ...])",
		Doc: doc("Набор данных с source: script (BI): после успешной обработки копия заменяется целиком; столбцы и типы проверяются по объявлению, деньги - decimal(...) или строка.", "source: script маълумотлар тўплами (BI): ишлов муваффақиятли тугагач нусха бутунлай алмашади; устунлар ва турлар эълон бўйича текширилади, пул - decimal(...) ёки матн.")},
	{Name: "put", Kind: "method", Owner: "dataset", Signature: "dataset.put(имя, строки)",
		Doc: doc("Строки - массив словарей {столбец: значение}; повторный вызов в той же обработке заменяет предыдущий.", "Қаторлар - {устун: қиймат} луғатлари массиви; шу ишловда қайта чақирилса олдингисини алмаштиради.")},
	{Name: "print", Kind: "global", Contexts: []string{CtxProcessor}, Signature: "print.pdf(\"Document.Sale\", id, \"Invoice\"[, \"uz-Latn\"])",
		Doc: doc("Печатная форма документа или элемента справочника (с макетом) в PDF на сервере: {name, bytes, mime, size} - можно отправить в Telegram (file) или передать в ai.extract. Скрытые поля пользователя не печатаются.", "Ҳужжат ёки маълумотнома элементининг босма шакли (макетли) серверда PDF: {name, bytes, mime, size} - Telegram'га (file) юбориш ёки ai.extract'га бериш мумкин. Фойдаланувчининг яширин майдонлари чиқмайди.")},
	{Name: "pdf", Kind: "method", Owner: "print", Signature: "print.pdf(объект, id, форма[, язык])",
		Doc: doc("Объект - \"Document.X\" или \"Catalog.X\"; только формы с макетом (print_forms[].layout).", "Объект - \"Document.X\" ёки \"Catalog.X\"; фақат макетли шакллар (print_forms[].layout).")},
	{Name: "ai", Kind: "global", Contexts: []string{CtxProcessor}, Signature: "ai.ask(\"вопрос\"[, {text, file, files, choices}]) / ai.extract(вход, {fields, many, instruction})",
		Doc: doc("ИИ в обработчике (настроенный ИИ-помощник). Не более 20 запросов за запуск. Результат extract проверен по схеме полей.", "Ишловда СИ (созланган СИ ёрдамчи). Бир ишга туширишда 20 тагача сўров. extract натижаси майдонлар схемаси бўйича текширилган.")},
	{Name: "ask", Kind: "method", Owner: "ai", Signature: "ai.ask(prompt[, {text, file, files, choices}])",
		Doc: doc("Ответ ИИ строкой; с choices - строго один из вариантов (иначе ошибка).", "СИ жавоби матн; choices билан - фақат вариантлардан бири (бўлмаса хато).")},
	{Name: "extract", Kind: "method", Owner: "ai", Signature: "ai.extract(текст | файл, {fields: {имя: \"string|int|decimal|bool|date|timestamp\"}, many, instruction})",
		Doc: doc("Данные из текста, изображения, PDF или аудио по схеме: лишние ключи отбрасываются, decimal - точное число, неизвестное - undefined. many: true - массив.", "Матн, расм, PDF ёки овоздан схема бўйича маълумот: ортиқча калитлар ташланади, decimal - аниқ сон, номаълум - undefined. many: true - массив.")},
	{Name: "mail", Kind: "global", Contexts: []string{CtxProcessor}, Signature: "for m in mail.receive(\"orders\", {skip: olingan_id}) { m.from, m.subject, m.text, m.attachments }",
		Doc: doc("Чтение входящей почты (POP3/IMAP) из ящика app.yaml mailboxes; сервер, логин и пароль - в Настройки -> Почтовые ящики, в скрипт не попадают. Письма с сервера не удаляются: сохраняйте m.id полученных писем и передавайте в skip.", "Кирувчи почтани (POP3/IMAP) app.yaml mailboxes қутисидан ўқиш; сервер, логин ва парол - Настройки -> Почтовые ящики да, скриптга тушмайди. Хатлар сервердан ўчирилмайди: олинган хатларнинг m.id сини сақлаб, skip да беринг.")},
	{Name: "receive", Kind: "method", Owner: "mail", Signature: "mail.receive(ящик[, {skip: [id...], max: 50, max_size: 10485760, mark_seen: false}])",
		Doc: doc("Массив писем {id, message_id, from, from_name, to, subject, date, text, html, attachments: [{name, content_type, size, text, encoding, bytes}]}. max - до 500, max_size - до 50 МБ (большее письмо пропускается), mark_seen - только IMAP. Вложение можно передать в ai.extract (file). Не более 10 вызовов за запуск.", "Хатлар массиви {id, message_id, from, from_name, to, subject, date, text, html, attachments: [{name, content_type, size, text, encoding, bytes}]}. max - 500 гача, max_size - 50 МБ гача (каттароқ хат ўтказиб юборилади), mark_seen - фақат IMAP. Иловани ai.extract'га (file) бериш мумкин. Бир ишга туширишда 10 тагача чақирув.")},
	{Name: "onec", Kind: "global", Contexts: []string{CtxProcessor, CtxFill}, Signature: "onec.<подключение>.list(\"Catalog_Номенклатура\", {filter, select, orderby, expand, top, skip, all}) / .get(объект, guid)",
		Doc: doc("Чтение из базы 1С по стандартному OData (только чтение; подключения - app.yaml onec_sources, адрес и пароль - Система -> Подключение к 1С). Числа - decimal.", "1С базасидан стандарт OData орқали ўқиш (фақат ўқиш; уланишлар - app.yaml onec_sources, манзил ва пароль - Система -> Подключение к 1С). Сонлар - decimal.")},
	{Name: "list", Kind: "method", Owner: "onec", Signature: "onec.<подключение>.list(объект[, opts])", Doc: doc("Строки объекта OData ($filter/$select/$orderby/$expand/$top/$skip; all: true - все страницы).", "OData объекти қаторлари ($filter/$select/$orderby/$expand/$top/$skip; all: true - барча саҳифалар).")},
	{Name: "get", Kind: "method", Owner: "onec", Signature: "onec.<подключение>.get(объект, guid[, expand])", Doc: doc("Один элемент по GUID (Ref_Key); не найден - undefined.", "Битта элемент GUID (Ref_Key) бўйича; топилмаса - undefined.")},
	{Name: "onec_ref", Kind: "global", Contexts: []string{CtxFill}, Signature: "onec_ref(\"Items\", source.Номенклатура_Key)",
		Doc: doc("Заполнение из документа 1С (based_on: onec): элемент справочника IRMOQ по GUID 1С (справочник с onec:). Не найден - по правилу missing (auto/ask - будет создан при записи, sync - сначала синхронизация).", "1С ҳужжатидан тўлдириш (based_on: onec): 1С GUID бўйича IRMOQ маълумотнома элементи (onec: бор маълумотнома). Топилмаса - missing қоидаси бўйича (auto/ask - сақлашда яратилади, sync - аввал синхронлаш).")},
	{Name: "reject", Kind: "global", Contexts: everyCtx, Signature: "reject(\"сообщение\" | {ru: \"...\", en: \"...\"})",
		Doc: doc("Отказ: операция прерывается, сообщение показывается пользователю. Карта язык -> текст показывается на языке пользователя.", "Рад этиш: амал тўхтайди, хабар фойдаланувчига кўрсатилади. Тил -> матн жадвали берилса, хабар фойдаланувчи тилида чиқади.")},
	{Name: "constants", Kind: "global", Contexts: []string{CtxPosting, CtxFill, CtxOnChange, CtxProcessor, CtxHTTP, CtxWrite, CtxQuestion, CtxDelete, CtxUnpost, CtxOpen, CtxPrint, CtxExternal}, Signature: "constants.<константа>",
		Doc: doc("Значения констант конфигурации.", "Конфигурация константалари қийматлари.")},

	// --- Metodlar ---
	{Name: "neg", Kind: "method", Owner: "decimal", Signature: ".neg()", Doc: doc("Смена знака (унарного минуса для decimal нет).", "Ишорани алмаштириш (decimal учун унар минус йўқ).")},
	{Name: "round", Kind: "method", Owner: "decimal", Signature: ".round(n)", Doc: doc("Округление до n знаков.", "n хонагача яхлитлаш.")},
	{Name: "is_zero", Kind: "method", Owner: "decimal", Signature: ".is_zero()", Doc: doc("Равно ли нулю.", "Нолга тенгми.")},
	{Name: "cmp", Kind: "method", Owner: "decimal", Signature: ".cmp(b)", Doc: doc("Сравнение: -1, 0, 1.", "Солиштириш: -1, 0, 1.")},
	{Name: "to_int", Kind: "method", Owner: "decimal", Signature: ".to_int()", Doc: doc("Целое число (для API в тийинах/тысячных); дробная часть - ошибка, сначала .round(0).", "Бутун сон (API учун тийин/мингдан бир); каср қисми бўлса хато, аввал .round(0).")},
	{Name: "run", Kind: "method", Owner: "query", Signature: "query.run(текст, параметры)", Doc: doc("Выполнить запрос; строки - карты по именам колонок. &Now и &Today можно не передавать (кроме проведения: там дата - period). Массив - для IN (&Ids); массив карт или value_table - для FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS r.", "Сўровни бажариш; қаторлар - устун номлари бўйича карта. &Now ва &Today берилмаса ўзи тўлади (ўтказишдан бошқа: унда сана - period). Массив - IN (&Ids) учун; карталар массиви ёки value_table - FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS r учун.")},
	{Name: "account", Kind: "method", Owner: "query", Signature: "query.account(\"Catalog.X\", id, \"реквизит\", счет_по_умолчанию)",
		Doc: doc("Счет учета из справочника: реквизит элемента, затем его групп, иначе счет по умолчанию (имя, код или ID). Возвращает ID счета; проверяет choice_filter in_hierarchy и except (в том числе у счета по умолчанию).",
			"Маълумотномадан ҳисоб счёти: элемент реквизити, кейин гуруҳлари, бўлмаса стандарт счёт (ном, код ёки ID). Счёт ID сини қайтаради; choice_filter in_hierarchy ва except текширилади (стандарт счётда ҳам).")},
	{Name: "add", Kind: "method", Owner: "movements", Signature: ".add({...})", Doc: doc("Добавить движение.", "Ҳаракат қўшиш.")},
	{Name: "add", Kind: "method", Owner: "entries", Signature: ".add({debit, credit, ...})", Doc: doc("Добавить проводку.", "Проводка қўшиш.")},
	{Name: "add", Kind: "method", Owner: "records", Signature: ".add({...})", Doc: doc("Добавить запись.", "Ёзув қўшиш.")},
	{Name: "add", Kind: "method", Owner: "calculations", Signature: ".add({calculation_type, period_start, period_end, ...})", Doc: doc("Добавить запись расчета.", "Ҳисоб-китоб ёзуви қўшиш.")},
	{Name: "evaluate", Kind: "method", Owner: "calculations", Signature: ".evaluate(тип, input)", Doc: doc("Вычислить формулу вида расчета.", "Ҳисоб-китоб тури формуласини ҳисоблаш.")},
	{Name: "get", Kind: "method", Owner: "balances", Signature: ".get({измерения}[, дата])", Doc: doc("Остаток по ключу (каждый ресурс - decimal).", "Калит бўйича қолдиқ (ҳар ресурс - decimal).")},
	{Name: "list", Kind: "method", Owner: "balances", Signature: ".list({фильтр})", Doc: doc("Остатки по части измерений.", "Ўлчовларнинг бир қисми бўйича қолдиқлар.")},
	{Name: "get", Kind: "method", Owner: "ledger_balances", Signature: ".get({account})", Doc: doc("Остаток по счету.", "Ҳисоб бўйича қолдиқ.")},
	{Name: "list", Kind: "method", Owner: "ledger_balances", Signature: ".list({account, as_of})", Doc: doc("Остатки счета в разрезе субконто на дату (as_of - RFC3339, например period).", "Ҳисоб қолдиқлари субконто кесимида, санага (as_of - RFC3339, масалан period).")},
	{Name: "add", Kind: "method", Owner: "catalogs", Signature: ".add({...})", Doc: doc("Создать элемент (все реквизиты).", "Элемент яратиш (барча реквизитлар).")},
	{Name: "set", Kind: "method", Owner: "catalogs", Signature: ".set(id, {...})", Doc: doc("Изменить реквизиты элемента.", "Элемент реквизитларини ўзгартириш.")},
	{Name: "add", Kind: "method", Owner: "documents", Signature: ".add({header: {...}, sections: {...}})", Doc: doc("Создать документ (через буфер).", "Ҳужжат яратиш (буфер орқали).")},

	// --- Tengo builtin'lari ---
	{Name: "len", Kind: "builtin", Signature: "len(x)", Doc: doc("Длина строки, массива, карты.", "Матн, массив, карта узунлиги.")},
	{Name: "append", Kind: "builtin", Signature: "append(массив, элемент, ...)", Doc: doc("Добавить в массив (возвращает новый).", "Массивга қўшиш (янгисини қайтаради).")},
	{Name: "string", Kind: "builtin", Signature: "string(x)", Doc: doc("Преобразовать в строку.", "Матнга айлантириш.")},
	{Name: "int", Kind: "builtin", Signature: "int(x)", Doc: doc("Целое число (не для денег). У decimal дробная часть отбрасывается.", "Бутун сон (пул учун эмас). decimal'нинг каср қисми ташланади.")},
	{Name: "bool", Kind: "builtin", Signature: "bool(x)", Doc: doc("Логическое значение.", "Мантиқий қиймат.")},
	{Name: "is_undefined", Kind: "builtin", Signature: "is_undefined(x)", Doc: doc("Значение не задано.", "Қиймат берилмаган.")},
	{Name: "type_name", Kind: "builtin", Signature: "type_name(x)", Doc: doc("Имя типа.", "Тур номи.")},
	{Name: "copy", Kind: "builtin", Signature: "copy(x)", Doc: doc("Копия значения.", "Қиймат нусхаси.")},
	{Name: "delete", Kind: "builtin", Signature: "delete(карта, ключ)", Doc: doc("Удалить ключ из карты.", "Картадан калитни ўчириш.")},
	{Name: "format", Kind: "builtin", Signature: "format(шаблон, ...)", Doc: doc("Форматирование строки. %.2f и %d принимают decimal без потери точности.", "Матнни форматлаш. %.2f ва %d decimal'ни ҳам аниқлигини йўқотмай қабул қилади.")},
	{Name: "splice", Kind: "builtin", Signature: "splice(массив[, начало[, сколько, элементы...]])", Doc: doc("Удалить или вставить элементы массива (меняет массив, возвращает удаленные).", "Массив элементларини ўчириш ёки қўшиш (массивни ўзгартиради, ўчирилганини қайтаради).")},
	{Name: "float", Kind: "builtin", Signature: "float(x)", Doc: doc("Число с плавающей точкой. Не для денег и количества - используйте decimal.", "Сузувчи нуқтали сон. Пул ва миқдор учун эмас - decimal ишлатинг.")},
	{Name: "char", Kind: "builtin", Signature: "char(x)", Doc: doc("Символ по коду.", "Код бўйича белги.")},
	{Name: "bytes", Kind: "builtin", Signature: "bytes(x)", Doc: doc("Набор байтов.", "Байтлар тўплами.")},
	{Name: "time", Kind: "builtin", Signature: "time(x)", Doc: doc("Значение времени Tengo (даты документов - строки RFC3339).", "Tengo вақт қиймати (ҳужжат саналари - RFC3339 матн).")},
	{Name: "range", Kind: "builtin", Signature: "range(старт, стоп[, шаг])", Doc: doc("Массив целых чисел.", "Бутун сонлар массиви.")},
	{Name: "is_int", Kind: "builtin", Signature: "is_int(x)", Doc: doc("Проверка: целое число.", "Текшириш: бутун сон.")},
	{Name: "is_float", Kind: "builtin", Signature: "is_float(x)", Doc: doc("Проверка: число с плавающей точкой.", "Текшириш: сузувчи нуқтали сон.")},
	{Name: "is_string", Kind: "builtin", Signature: "is_string(x)", Doc: doc("Проверка: строка.", "Текшириш: матн.")},
	{Name: "is_bool", Kind: "builtin", Signature: "is_bool(x)", Doc: doc("Проверка: логическое значение.", "Текшириш: мантиқий қиймат.")},
	{Name: "is_char", Kind: "builtin", Signature: "is_char(x)", Doc: doc("Проверка: символ.", "Текшириш: белги.")},
	{Name: "is_bytes", Kind: "builtin", Signature: "is_bytes(x)", Doc: doc("Проверка: байты.", "Текшириш: байтлар.")},
	{Name: "is_array", Kind: "builtin", Signature: "is_array(x)", Doc: doc("Проверка: массив.", "Текшириш: массив.")},
	{Name: "is_immutable_array", Kind: "builtin", Signature: "is_immutable_array(x)", Doc: doc("Проверка: неизменяемый массив.", "Текшириш: ўзгармас массив.")},
	{Name: "is_map", Kind: "builtin", Signature: "is_map(x)", Doc: doc("Проверка: карта.", "Текшириш: карта.")},
	{Name: "is_immutable_map", Kind: "builtin", Signature: "is_immutable_map(x)", Doc: doc("Проверка: неизменяемая карта.", "Текшириш: ўзгармас карта.")},
	{Name: "is_iterable", Kind: "builtin", Signature: "is_iterable(x)", Doc: doc("Проверка: можно перебрать в for.", "Текшириш: for да айланиб чиқса бўлади.")},
	{Name: "is_time", Kind: "builtin", Signature: "is_time(x)", Doc: doc("Проверка: время.", "Текшириш: вақт.")},
	{Name: "is_error", Kind: "builtin", Signature: "is_error(x)", Doc: doc("Проверка: ошибка.", "Текшириш: хато.")},
	{Name: "is_function", Kind: "builtin", Signature: "is_function(x)", Doc: doc("Проверка: функция.", "Текшириш: функция.")},
	{Name: "is_callable", Kind: "builtin", Signature: "is_callable(x)", Doc: doc("Проверка: можно вызвать.", "Текшириш: чақирса бўлади.")},
}

// TengoKeywords - Tengo kalit so'zlari.
var TengoKeywords = []string{"func", "if", "else", "for", "in", "return", "break", "continue", "import", "export", "true", "false", "undefined", "error", "immutable"}

// LangRefText — skript API ma'lumotnomasi oddiy matnda (0.34; `irmoq langref`, MCP langref). ctx bo'ş - hammasi.
func LangRefText(ctx string) (string, error) {
	want := strings.TrimSpace(ctx)
	var b strings.Builder
	n := 0
	// absent - metod egasi global, lekin bu kontekstda yöq (migratsiyada query, movements, ...).
	absent := func(owner string) bool {
		global, here := false, false
		for _, it := range LangRef {
			if it.Kind == "global" && it.Name == owner {
				global, here = true, here || slices.Contains(it.Contexts, want)
			}
		}
		return global && !here
	}
	for _, it := range LangRef {
		if want != "" && it.Kind == "method" && absent(it.Owner) {
			continue
		}
		if want != "" && len(it.Contexts) > 0 {
			ok := false
			for _, c := range it.Contexts {
				ok = ok || c == want
			}
			if !ok {
				continue
			}
		}
		sig := it.Signature
		if sig == "" {
			sig = it.Name
		}
		if it.Owner != "" && !strings.HasPrefix(sig, it.Owner) {
			sig = it.Owner + "." + strings.TrimPrefix(sig, ".")
		}
		fmt.Fprintf(&b, "%-9s %s", it.Kind, sig)
		if d := it.Doc["ru"]; d != "" {
			b.WriteString("  - " + d)
		}
		if want == "" && len(it.Contexts) > 0 {
			b.WriteString("  [" + strings.Join(it.Contexts, ", ") + "]")
		}
		b.WriteString("\n")
		n++
	}
	if n == 0 {
		return "", fmt.Errorf("unknown context %q (%s)", want, strings.Join(everyCtx, ", "))
	}
	b.WriteString("keywords: " + strings.Join(TengoKeywords, " ") + "\n")
	b.WriteString("Notes: comments are // only; decimal arithmetic needs decimal(...) on the left operand; negate with .neg(); reject(msg) stops the script.\n")
	return b.String(), nil
}
