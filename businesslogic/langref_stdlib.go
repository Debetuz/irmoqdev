package businesslogic

// Umumiy yordamchilar, decimal va query metodlari tavsifi (2026-12-07, stdlib.go, decimal_math.go,
// query_helpers.go, words.go). Alohida faylda: langref.go'ga init orqali qo'shiladi.

func init() {
	g := func(name, sig, ru, uz string) LangItem {
		return LangItem{Name: name, Kind: "global", Contexts: allCtx, Signature: sig, Doc: doc(ru, uz)}
	}
	m := func(owner, name, sig, ru, uz string) LangItem {
		return LangItem{Name: name, Kind: "method", Owner: owner, Signature: sig, Doc: doc(ru, uz)}
	}
	b := func(name, sig, ru, uz string) LangItem {
		return LangItem{Name: name, Kind: "builtin", Contexts: everyCtx, Signature: sig, Doc: doc(ru, uz)}
	}
	// imp - faqat sxema skriptida bor modul (migratsiyada `irmoq` yöq, `json` esa standart: sonni float qiladi).
	imp := func(name, sig, ru, uz string) LangItem {
		return LangItem{Name: name, Kind: "builtin", Contexts: allCtx, Signature: sig, Doc: doc(ru, uz)}
	}
	oc := func(name, sig, ru, uz string) LangItem {
		return LangItem{Name: name, Kind: "global", Contexts: []string{CtxOnChange, CtxOpen}, Signature: sig, Doc: doc(ru, uz)}
	}
	LangRef = append(LangRef,
		// --- форма: табличные части и команды (form_commands:) ---
		oc("section_rows", "section_rows(\"часть\")", "Текущие строки табличной части в форме (массив карт, значения как введены).",
			"Формадаги жадвал қисмининг жорий қаторлари (карталар массиви, қийматлар киритилганидек)."),
		oc("set_rows", "set_rows(\"часть\", [{поле: значение}, ...])", "Заменить все строки табличной части в форме. В on_open - только в новом документе (if is_new).",
			"Формада жадвал қисмининг барча қаторларини алмаштириш. on_open'да фақат янги ҳужжатда (if is_new)."),
		oc("add_row", "add_row(\"часть\", {поле: значение})", "Добавить строку в конец табличной части (пустые строки формы удаляются). В on_open - только в новом документе (if is_new).",
			"Жадвал қисми охирига қатор қўшиш (формадаги бўш қаторлар олиб ташланади). on_open'да фақат янги ҳужжатда (if is_new)."),
		oc("clear_rows", "clear_rows(\"часть\")", "Очистить табличную часть в форме. В on_open - только в новом документе (if is_new).",
			"Формада жадвал қисмини тозалаш. on_open'да фақат янги ҳужжатда (if is_new)."),
		oc("stop_timer", "stop_timer()", "Остановить таймер формы (form_commands с every): команда больше не повторяется, пока форму не откроют заново или не нажмут её кнопку.",
			"Форма таймерини тўхтатиш (every ли form_commands): форма қайта очилмагунча ёки тугмаси босилмагунча буйруқ такрорланмайди."),
		LangItem{Name: "user_message", Kind: "global", Contexts: []string{CtxPosting, CtxOnChange, CtxProcessor, CtxWrite, CtxDelete, CtxUnpost, CtxOpen},
			Signature: "user_message(\"текст\")", Doc: doc("Сообщить: неблокирующее сообщение пользователю (скрипт продолжается). При проведении показывается только после успешной записи.",
				"Сообщить: фойдаланувчига тўхтатмайдиган хабар (скрипт давом этади). Ўтказишда фақат муваффақиятли ёзилгандан кейин кўрсатилади.")},
		// --- значения и числа ---
		g("is_filled", "is_filled(x)", "ЗначениеЗаполнено: undefined, пустая строка, нулевой UUID, 0, false, пустой массив или карта - не заполнено.",
			"ЗначениеЗаполнено: undefined, бўш матн, нол UUID, 0, false, бўш массив ёки карта - тўлдирилмаган."),
		g("to_num", "to_num(x)", "Число (decimal): пустое значение (undefined, \"\") - ноль; строка с числом - число; иначе ошибка.",
			"Сон (decimal): бўш қиймат (undefined, \"\") - нол; сонли матн - сон; бошқаси - хато."),
		g("min_of", "min_of(a, b, ...) / min_of([...])", "Минимум чисел (результат decimal) или строк (например дат RFC3339).",
			"Сонлар (натижа decimal) ёки матнлар (масалан RFC3339 саналар) минимуми."),
		g("max_of", "max_of(a, b, ...) / max_of([...])", "Максимум чисел (результат decimal) или строк.", "Сонлар (натижа decimal) ёки матнлар максимуми."),
		g("percent_of", "percent_of(база, ставка[, знаков])", "База * ставка / 100, точно; с округлением, если указано число знаков.",
			"Асос * ставка / 100, аниқ; хоналар сони берилса яхлитланади."),
		// --- таблицы ---
		g("group_sum", "group_sum(строки, [\"ключ\", ...], [\"сумма\", ...])", "Свернуть: группировка массива карт по ключам с суммированием (decimal).",
			"Свернуть: карталар массивини калитлар бўйича гуруҳлаш ва йиғиш (decimal)."),
		g("value_table", "value_table([\"колонка\", ...])", "ТаблицаЗначений: add({...}), rows(), get(i), set(i, кол, знач), remove(i), clear(), copy(), count(), columns(), unload(кол), total(кол) - decimal, find({...}), find_all({...}), sort(колонки[, убывание]), group_by(ключи, суммы) - новая таблица. Неизвестная колонка и float - ошибка.",
			"ТаблицаЗначений: add({...}), rows(), get(i), set(i, уст, қиймат), remove(i), clear(), copy(), count(), columns(), unload(уст), total(уст) - decimal, find({...}), find_all({...}), sort(устунлар[, камайиш]), group_by(калитлар, йиғиндилар) - янги жадвал. Номаълум устун ва float - хато."),
		g("sort_by", "sort_by(строки, \"колонка\" | [колонки][, убывание])", "Устойчивая сортировка массива карт: числа - как числа, строки - лексически.",
			"Карталар массивини барқарор саралаш: сонлар - сон сифатида, матнлар - лексик."),
		g("find_rows", "find_rows(строки, {колонка: значение, ...})", "НайтиСтроки: строки, у которых все указанные колонки равны значениям.",
			"НайтиСтроки: кўрсатилган устунлари қийматларга тенг қаторлар."),
		g("index_by", "index_by(строки, \"колонка\")", "Карта значение колонки -> строка (при повторе остается первая).",
			"Устун қиймати -> қатор картаси (такрорда биринчиси қолади)."),
		// --- представление ---
		g("fmt_num", "fmt_num(число[, знаков[, {group: \" \", decimal: \",\"}]])", "Число строкой с разделителями: \"1 234 567,50\".",
			"Сонни ажратгичлар билан матн қилиш: \"1 234 567,50\"."),
		g("fmt_date", "fmt_date(дата[, \"DD.MM.YYYY hh:mm:ss\"])", "Дата строкой по шаблону (YYYY, YY, MM, DD, hh, mm, ss).",
			"Санани намуна бўйича матн қилиш (YYYY, YY, MM, DD, hh, mm, ss)."),
		g("amount_in_words", "amount_in_words(сумма[, \"ru\"|\"uz-Latn\"|\"uz-Cyrl\"|\"en\"[, \"UZS\"|\"USD\"|\"RUB\"]])",
			"СуммаПрописью: \"Один миллион двести тысяч сумов 50 тийинов\".", "СуммаПрописью: \"Bir million ikki yuz ming söm 50 tiyin\"."),
		// --- нечёткое сравнение строк (2026-12-17, fuzzy.go) ---
		g("text_distance", "text_distance(строка1, строка2)",
			"Расстояние Левенштейна: минимум вставок, удалений и замен символов (\"кот\", \"кит\" -> 1; одинаковые -> 0). Регистр учитывается; приведите строки сами (text.to_lower). Предел: произведение длин <= 1 000 000.",
			"Левенштейн масофаси: энг кам қўшиш, ўчириш ва алмаштиришлар сони (\"кот\", \"кит\" -> 1; бир хил -> 0). Катта-кичик ҳарф ҳисобга олинади; матнни ўзингиз келтиринг (text.to_lower). Чегара: узунликлар кўпайтмаси <= 1 000 000."),
		g("text_similarity", "text_similarity(строка1, строка2)",
			"Похожесть в процентах (decimal 0..100): 100 * (1 - расстояние / длина длинной строки). Порог выбирает код, например >= 85.",
			"Ўхшашлик фоизи (decimal 0..100): 100 * (1 - масофа / узун матн узунлиги). Чегарани код танлайди, масалан >= 85."),
		// --- даты ---
		g("year_start", "year_start(дата)", "НачалоГода (RFC3339, UTC).", "Йил боши (RFC3339, UTC)."),
		g("year_end", "year_end(дата)", "КонецГода.", "Йил охири."),
		g("quarter_start", "quarter_start(дата)", "НачалоКвартала.", "Чорак боши."),
		g("quarter_end", "quarter_end(дата)", "КонецКвартала.", "Чорак охири."),
		g("week_start", "week_start(дата)", "НачалоНедели (понедельник).", "Ҳафта боши (душанба)."),
		g("week_end", "week_end(дата)", "КонецНедели (воскресенье 23:59:59).", "Ҳафта охири (якшанба 23:59:59)."),
		g("day_start", "day_start(дата)", "НачалоДня.", "Кун боши."),
		g("day_end", "day_end(дата)", "КонецДня (23:59:59).", "Кун охири (23:59:59)."),
		g("year_of", "year_of(дата)", "Год (число).", "Йил (сон)."),
		g("month_of", "month_of(дата)", "Месяц 1..12.", "Ой 1..12."),
		g("day_of", "day_of(дата)", "День месяца.", "Ойнинг куни."),
		g("weekday_of", "weekday_of(дата)", "ДеньНедели: 1 понедельник ... 7 воскресенье.", "Ҳафта куни: 1 душанба ... 7 якшанба."),
		// --- формулы ---
		g("calc_formula", "calc_formula(\"base * rate / 100\", {base: x, rate: y})",
			"Безопасная арифметическая формула (язык formula:): + - * /, скобки, sum(таблица.колонка), round, abs, min, max. Для формул, хранящихся в данных (вместо Вычислить).",
			"Хавфсиз арифметик формула (formula: тили): + - * /, қавс, sum(жадвал.устун), round, abs, min, max. Маълумотда сақланган формулалар учун (Вычислить ўрнига)."),
		// --- модули ---
		imp("irmoq", "irmoq := import(\"irmoq\")", "Модуль для общих модулей (они не видят глобальные): decimal, reject, allocate и все функции выше.",
			"Умумий модуллар учун модуль (улар глобалларни кўрмайди): decimal, reject, allocate ва юқоридаги барча функциялар."),
		imp("json", "json := import(\"json\")", "json.decode(строка) - числа становятся decimal; json.encode(значение).",
			"json.decode(матн) - сонлар decimal бўлади; json.encode(қиймат)."),
		b("text", "text := import(\"text\")", "Строки: contains, replace, split, join, trim, to_upper, to_lower, pad_left, re_match, re_replace и др.",
			"Матн: contains, replace, split, join, trim, to_upper, to_lower, pad_left, re_match, re_replace ва б."),
		b("enum", "enum := import(\"enum\")", "Перебор коллекций: all, any, chunk, filter, find, map, key, value.",
			"Тўпламлар: all, any, chunk, filter, find, map, key, value."),
		// --- decimal ---
		m("decimal", "abs", "x.abs()", "Модуль числа.", "Сон модули."),
		m("decimal", "sign", "x.sign()", "Знак: -1, 0, 1.", "Ишора: -1, 0, 1."),
		m("decimal", "floor", "x.floor()", "Округление вниз до целого.", "Пастга бутунгача яхлитлаш."),
		m("decimal", "ceil", "x.ceil()", "Округление вверх до целого.", "Юқорига бутунгача яхлитлаш."),
		m("decimal", "pow", "x.pow(n) / x.pow(y, знаков)", "Степень: целая (0..1000) - точно; дробная или отрицательная - с указанной точностью.",
			"Даража: бутун (0..1000) - аниқ; каср ёки манфий - кўрсатилган аниқлик билан."),
		m("decimal", "sqrt", "x.sqrt(знаков)", "Квадратный корень с точностью; отрицательное число - ошибка.", "Квадрат илдиз, аниқлик билан; манфий сон - хато."),
		m("decimal", "ln", "x.ln(знаков)", "Натуральный логарифм; число должно быть больше нуля.", "Натурал логарифм; сон нолдан катта бўлиши керак."),
		m("decimal", "exp", "x.exp(знаков)", "Экспонента (аргумент -200..200).", "Экспонента (аргумент -200..200)."),
		// --- query ---
		LangItem{Name: "privileged", Kind: "namespace", Owner: "query", Contexts: allCtx, Signature: "query.privileged.run(...) / .get / .rows / .find / .title / .slice_last / .account",
			Doc: doc("Те же методы без ограничения строк роли (row_access). Обычный query видит только строки, доступные пользователю; проведение всегда читает без ограничения. Использовать только для проверок и справочных значений, результат которых пользователь может видеть.",
				"Шу методларнинг ўзи, лекин ролнинг қатор чекловисиз (row_access). Оддий query фақат фойдаланувчига рухсат этилган қаторларни кўради; ўтказиш доим чекловсиз ўқийди. Фақат фойдаланувчи кўриши мумкин бўлган натижалар ва текширувлар учун ишлатинг.")},
		m("query", "get", "query.get(\"Catalog.Items\", id)", "Одна запись по id (или undefined).", "id бўйича битта ёзув (ёки undefined)."),
		m("query", "rows", "query.rows(\"Document.Sale.rows\", id_документа)", "Строки табличной части документа (по line_no).", "Ҳужжат жадвал қисми қаторлари (line_no бўйича)."),
		m("query", "find", "query.find(\"Catalog.Items\", {code: \"A-1\"}[, limit])", "Записи по равенству колонок (не более 1000).", "Устунлар тенглиги бўйича ёзувлар (кўпи билан 1000)."),
		m("query", "title", "query.title(\"Catalog.Items\", id)", "Представление: title, name, description, number или code.", "Кўриниш: title, name, description, number ёки code."),
		m("query", "slice_last", "query.slice_last(\"InfoRegister.Prices\", {item: x}[, дата])", "СрезПоследних регистра сведений (массив строк).", "Маълумот регистрининг охирги қийматлари (қаторлар массиви)."),
	)
}
