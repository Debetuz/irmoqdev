package metadata

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ---------------------------------------------------------------------------
// YAML xom struct'lari (faqat shu paket ichida)
// ---------------------------------------------------------------------------

type rawField struct {
	Name string `yaml:"name"`
	// ID — ustuvor identifikator (2026-09-26, qarang metadata/types.go
	// FieldDef.ID izohi va storage/{postgres,sqlite}/migrate.go).
	ID        string            `yaml:"id"`
	Synonyms  map[string]string `yaml:"synonyms"`
	Type      string            `yaml:"type"`
	Ref       string            `yaml:"ref"`
	Refs      []string          `yaml:"refs"`
	Length    int               `yaml:"length"`
	Precision int               `yaml:"precision"`
	Scale     int               `yaml:"scale"`
	Indexed   bool              `yaml:"indexed"`
	Values    []string          `yaml:"values"` // faqat type: enum uchun (§12.2)
	// ValueSynonyms — enum qiymatlarining ko'rinadigan nomlari (2026-09-19).
	ValueSynonyms map[string]map[string]string `yaml:"value_synonyms"`
	// ChoiceFilter — ref maydon tanlovini cheklash (2026-10-01, qarang FieldDef.ChoiceFilter).
	ChoiceFilter []rawChoiceCondition `yaml:"choice_filter"`
	// Optional — ixtiyoriy maydon (2026-12-01, qarang FieldDef.Optional).
	Optional bool `yaml:"optional"`
	// DefaultConstant — formada standart qiymat konstantadan (2026-12-01).
	DefaultConstant string `yaml:"default_constant"`
	// AutoSingle — yagona element bo'lsa formada avtomatik tanlash va yashirish (2026-12-06, qarang FieldDef.AutoSingle).
	AutoSingle bool `yaml:"auto_single"`
	// NonNegative — qoldiq registri resursi manfiy bo'lmasin (2026-12-19, nonnegative.go).
	NonNegative rawNonNegative `yaml:"non_negative"`
	// DeadlineWarn — muddat maydoni ogohlantiriş oralığı (2026-12-17, deadline.go).
	DeadlineWarn rawDeadline `yaml:"deadline_warn"`
	// Multiline — ko'p qatorli matn (faqat string).
	Multiline bool `yaml:"multiline"`
	// Format — string maydonning ko'rinishi (B69): image (rasm) | richtext (formatlangan matn).
	Format string `yaml:"format"`
	// Pattern — qiymat formati (B61, faqat string): anchorli RE2 ifoda; PatternMessage - xato matni tillar bo'yicha.
	Pattern        string            `yaml:"pattern"`
	PatternMessage map[string]string `yaml:"pattern_message"`
	// Forma mantig'i (2026-12-07, qarang fieldlogic.go).
	Formula      string              `yaml:"formula"`
	VisibleWhen  []rawFieldCondition `yaml:"visible_when"`
	RequiredWhen []rawFieldCondition `yaml:"required_when"`
	ReadonlyWhen []rawFieldCondition `yaml:"readonly_when"`
}

type rawChoiceCondition struct {
	Field       string  `yaml:"field"`
	EqualsField string  `yaml:"equals_field"`
	Value       *string `yaml:"value"`
	// InHierarchy (0.44) - hisoblar rejasiga havola: faqat shu guruh(lar) ichidagi hisoblar.
	InHierarchy stringList `yaml:"in_hierarchy"`
	// Except (0.67) - in_hierarchy içidan çiqarib taşlanadigan hisob yoki guruhlar.
	Except stringList `yaml:"except"`
}

type rawKind struct {
	Kind string `yaml:"kind"`
	Name string `yaml:"name"`
}

type rawCatalog struct {
	Kind         string            `yaml:"kind"`
	Name         string            `yaml:"name"`
	Synonyms     map[string]string `yaml:"synonyms"`
	Attributes   []rawField        `yaml:"attributes"`
	Form         *rawForm          `yaml:"form"`          // forma joylashuvi (2026-09-18), qarang form.go
	ListForm     *rawListForm      `yaml:"list_form"`     // 0.31 röyxat formasi (listform.go)
	CommandPanel *rawCommandPanel  `yaml:"command_panel"` // 0.31 buyruqlar paneli (cmdpanel.go)
	// Hierarchical — guruhlar (papkalar) bilan ma'lumotnoma (2026-12-01, 1C "Иерархический справочник").
	Hierarchical bool `yaml:"hierarchical"`
	// OrderBy / Indexes — standart tartib (B65) va indekslar (B66), qarang listorder.go.
	OrderBy stringList `yaml:"order_by"`
	Indexes []rawIndex `yaml:"indexes"`
	// SearchFields — ro'yxat qidiruvi maydonlari (2026-12-17, searchfields.go).
	SearchFields *stringList `yaml:"search_fields"`
	// Related — formadagi bog'liq röyxat/hisobot tugmalari (2026-12-18, related.go).
	Related []rawRelated `yaml:"related"`
	// PrintForms - bosma şakllar (O110): hujjatdagi bilan bir xil bölim, qarang printform.go.
	PrintForms []rawPrintForm `yaml:"print_forms"`
	// ListFormat — şartli rang (2026-12-07, listformat.go).
	ListFormat []rawListFormat `yaml:"list_format"`
	// BeforeWrite — yozishdan oldingi tekshiruv skripti (B67), qarang businesslogic/hooks.go.
	BeforeWrite string `yaml:"before_write"`
	// BeforeDelete - öçirişga belgilaşdan oldin.
	BeforeDelete string `yaml:"before_delete"`
	// Owner — bo'ysunuvchi ma'lumotnoma egasi (B70): "Counterparties" yoki "Catalog.Counterparties".
	Owner string `yaml:"owner"`
	// OneC — 1C bilan sinxronlash (2026-12-07), qarang onec_sync.go.
	OneC *rawOneCSync `yaml:"onec"`
	// History — o'zgarishlar tarixi (to'liq versiyalar, 2026-12-07), qarang CatalogDef.History.
	History bool `yaml:"history"`
}

// rawForm — `form:` bo'limi (Catalog/Document, 2026-09-18, "Forma dizayneri").
type rawForm struct {
	Groups   []rawFormGroup            `yaml:"groups"`
	Sections map[string]rawFormSection `yaml:"sections"`
	HTML     []rawFormHTML             `yaml:"html"`   // 2026-12-07: HTML bloklar (htmltemplate.go)
	Layout   []rawFormItem             `yaml:"layout"` // 0.31: elementlar daraxti (formlayout.go)
	Gap      *int                      `yaml:"gap"`    // 2026-12-28: bloklar orasi, px (AppFormGaps)
}

type rawFormGroup struct {
	Title   string   `yaml:"title"`
	Fields  []string `yaml:"fields"`
	Columns int      `yaml:"columns"`
	Page    string   `yaml:"page"`
}

type rawFormSection struct {
	Columns []string `yaml:"columns"`
}

type rawRegister struct {
	Kind       string            `yaml:"kind"`
	Name       string            `yaml:"name"`
	Synonyms   map[string]string `yaml:"synonyms"`
	Type       string            `yaml:"type"` // balance | turnover
	Dimensions []rawField        `yaml:"dimensions"`
	Resources  []rawField        `yaml:"resources"`
	Attributes []rawField        `yaml:"attributes"`
	LockOrder  []string          `yaml:"lock_order"`
	LockBy     []string          `yaml:"lock_by"`     // ixtiyoriy qulf granulyarligi (2026-12-01, FIFO)
	Sequence   *bool             `yaml:"sequence"`    // natijasi hujjatlar tartibiga bog'liqmi (0.58), standarti - lock_by borligi
	SequenceBy []string          `yaml:"sequence_by"` // ketma-ketlik guruhi (0.59), masalan [warehouse]
	Totals     *rawTotals        `yaml:"totals"`      // ixtiyoriy oylik aylanma jamlanmalari (2026-09-19)
}

// rawTotals - `totals: {enabled: true}` (OneBase namunasi, loyiha qarori).
type rawTotals struct {
	Enabled bool `yaml:"enabled"`
}

type rawDocument struct {
	Kind              string                       `yaml:"kind"`
	Name              string                       `yaml:"name"`
	Synonyms          map[string]string            `yaml:"synonyms"`
	Header            []rawField                   `yaml:"header"`
	TabularSections   map[string][]rawField        `yaml:"tabular_sections"`
	SectionSynonyms   map[string]map[string]string `yaml:"section_synonyms"`
	StateSynonyms     map[string]map[string]string `yaml:"state_synonyms"`
	PostRegisters     []string                     `yaml:"post_registers"`
	PostLedgers       []string                     `yaml:"post_ledgers"`        // AccountingRegister'lar (Bosqich B, 2026-09-05) — post_registers'dan alohida: turli map (reg.AccountingRegisters), turli Tengo adapter (entries.<Nom>.add, qarang businesslogic/adapter.go)
	PostInfoRegisters []string                     `yaml:"post_info_registers"` // recorder: true ma'lumot registrlari (2026-09-14), Tengo: records.<Nom>.add
	PostCalcRegisters []string                     `yaml:"post_calc_registers"` // hisob-kitob registrlari (2026-10-02), Tengo: calculations.<Nom>.add
	Script            string                       `yaml:"script"`              // fayl yo'li (root'ga nisbatan)
	ScriptInline      string                       `yaml:"script_inline"`       // yoki bevosita matn
	BasedOn           []rawBasedOn                 `yaml:"based_on"`
	ListTotals        []string                     `yaml:"list_totals"`        // "qism.maydon" — ro'yxatdagi summa ustuni (2026-12-01, B23)
	ClosesPeriod      bool                         `yaml:"closes_period"`      // davr yopuvchi hujjat (B57, qarang DocumentDef.ClosesPeriod)
	Posting           *bool                        `yaml:"posting"`            // ötkaziş tugmalari kerakmi (0.59, docposting.go)
	TimeOfDay         string                       `yaml:"time_of_day"`        // boşqa kunga qöyilgan hujjat soati (0.59, daytime.go)
	IncompleteDrafts  bool                         `yaml:"incomplete_drafts"`  // qoralama majburiy maydonlari böş saqlanadi (0.60, draft.go)
	Sequence          *bool                        `yaml:"sequence"`           // qayta ötkaziş navbatiga kiradimi (0.59, docsequence.go)
	History           bool                         `yaml:"history"`            // o'zgarishlar tarixi - to'liq versiyalar (2026-12-07)
	InteractiveCreate *bool                        `yaml:"interactive_create"` // false - faqat asosida yoki kod orqali (2026-12-17)
	SearchFields      *stringList                  `yaml:"search_fields"`      // ro'yxat qidiruvi maydonlari (2026-12-17, searchfields.go)
	Related           []rawRelated                 `yaml:"related"`            // formadagi bog'liq röyxat/hisobot tugmalari (2026-12-18, related.go)
	OrderBy           stringList                   `yaml:"order_by"`           // standart ro'yxat tartibi (B65)
	BeforeWrite       string                       `yaml:"before_write"`       // yozishdan oldingi tekshiruv (B67)
	PostQuestion      string                       `yaml:"post_question"`      // o'tkazishdan oldin foydalanuvchiga savol (B67)
	BeforeDelete      string                       `yaml:"before_delete"`      // öçirişga belgilaşdan oldin
	BeforeUnpost      string                       `yaml:"before_unpost"`      // ötkazişni bekor qilişdan oldin
	OnOpen            string                       `yaml:"on_open"`            // hujjat formasi oçilganda
	Indexes           []rawIndex                   `yaml:"indexes"`            // sarlavha indekslari (B66)
	OnChange          map[string]string            `yaml:"on_change"`          // "maydon" yoki "qism.maydon" -> Tengo (2026-12-01)
	FormCommands      []rawFormCommand             `yaml:"form_commands"`      // forma buyruqlari (2026-12-07, formcommand.go)
	Pick              []rawPick                    `yaml:"pick"`               // подбор (2026-12-07, pick.go)
	ListFormat        []rawListFormat              `yaml:"list_format"`        // şartli rang (2026-12-07, listformat.go)
	States            []string                     `yaml:"states"`             // §10.1, State Machine — birinchisi = boshlang'ich holat
	StateRoute        *rawStateRoute               `yaml:"state_route"`        // bosqichlar marshruti (B71), qarang stateroute.go
	Approval          *rawApproval                 `yaml:"approval"`           // kelishuv (2026-12-07), qarang approval.go
	PostExternal      *rawPostExternal             `yaml:"post_external"`      // ötkazişdan oldin taşqi çaqiruv (K1), postexternal.go
	Pos               *rawPos                      `yaml:"pos"`                // kassir ekrani (K2), pos.go
	Numbering         *rawNumbering                `yaml:"numbering"`          // hujjat raqami (2026-09-17), qarang numbering.go
	Form              *rawForm                     `yaml:"form"`               // forma joylashuvi (2026-09-18), qarang form.go
	ListForm          *rawListForm                 `yaml:"list_form"`          // 0.31 röyxat formasi (listform.go)
	CommandPanel      *rawCommandPanel             `yaml:"command_panel"`      // 0.31 buyruqlar paneli (cmdpanel.go)
	PrintForms        []rawPrintForm               `yaml:"print_forms"`        // bosma shakllar (2026-09-18), qarang printform.go
}

// rawNumbering — `numbering:` bo'limi. Length 0 bo'lsa standart qiymat
// (defaultNumberingLength) qo'llanadi; Period bo'sh bo'lsa — "year" (1C
// standarti bilan bir xil).
type rawNumbering struct {
	Prefix string `yaml:"prefix"`
	Length int    `yaml:"length"`
	Period string `yaml:"period"`
	// Assign — raqam qachon beriladi: "create" (standart) | "post" (uzluksiz, qarang NumberingDef.AssignOnPost).
	Assign string `yaml:"assign"`
	// BasePrefix — raqamga baza prefiksi (filiallar almashuvi uchun, qarang NumberingDef.BasePrefix).
	BasePrefix bool `yaml:"base_prefix"`
}

// rawTask — Ички Топшириқ (§10.2).
type rawTask struct {
	Kind     string            `yaml:"kind"`
	Name     string            `yaml:"name"`
	Synonyms map[string]string `yaml:"synonyms"`
	Header   []rawField        `yaml:"header"`
}

// rawBasedOn — "Асосида яратиш" (§6.5) bitta manba yozuvi.
type rawBasedOn struct {
	Source       string `yaml:"source"`        // manba Document nomi
	Script       string `yaml:"script"`        // fayl yo'li (root'ga nisbatan)
	ScriptInline string `yaml:"script_inline"` // yoki bevosita matn
	// 1C hujjatidan to'ldirish (2026-12-07, onec_basedon.go): source o'rniga.
	OneC    string    `yaml:"onec"`
	Object  string    `yaml:"object"`
	Filter  string    `yaml:"filter"`
	Expand  string    `yaml:"expand"`
	List    yaml.Node `yaml:"list"`
	Key     string    `yaml:"key"`
	Missing string    `yaml:"missing"`
}

// rawInformationRegister — Ma'lumot registri (§6.3). Periodic — *bool,
// chunki YAML'da ko'rsatilmasa standart QIYMAT true bo'lishi kerak (eski
// PeriodicRegisterDef xulqi bilan orqaga moslik) — oddiy bool bo'lganda
// "ko'rsatilmagan" va "false" ajratib bo'lmas edi.
type rawInformationRegister struct {
	Kind       string            `yaml:"kind"`
	Name       string            `yaml:"name"`
	Synonyms   map[string]string `yaml:"synonyms"`
	Dimensions []rawField        `yaml:"dimensions"`
	Fields     []rawField        `yaml:"fields"`
	Periodic   *bool             `yaml:"periodic"`
	AuditTrail bool              `yaml:"audit_trail"`
	Recorder   bool              `yaml:"recorder"` // hujjatga bo'ysunuvchi (2026-09-14)
}

// rawChartOfCharacteristics — Plan vidov harakteristik / ПВХ (§7.1).
type rawChartOfCharacteristics struct {
	Kind            string     `yaml:"kind"`
	Name            string     `yaml:"name"`
	Characteristics []rawField `yaml:"characteristics"`
}

// rawProcessor — Обработка (§8.2).
type rawProcessor struct {
	Kind         string            `yaml:"kind"`
	Name         string            `yaml:"name"`
	Synonyms     map[string]string `yaml:"synonyms"`
	Params       []rawField        `yaml:"params"`
	Script       string            `yaml:"script"`
	ScriptInline string            `yaml:"script_inline"`
	Background   bool              `yaml:"background"` // 2026-12-07: fonda bajariladi (ish + progress)
	Timeout      string            `yaml:"timeout"`    // fon ishining vaqt chegarasi (Go davomiylik: 30m, 2h)
	Result       []rawField        `yaml:"result"`     // 2026-12-08: natija jadvali (o'qish -> belgilash -> bajarish)
	AITool       *struct {
		Description string `yaml:"description"`
		Mode        string `yaml:"mode"`
	} `yaml:"ai_tool"` // 2026-12-08: SI asbobi
}

// ---- Ish haqi va hisob-kitoblar (qarang: calculations.go, §9) ----

// rawCalculationType — Script/ScriptInline IXTIYORIY (Processor'dan farqli):
// hisob-kitob turi formulasiz ham e'lon qilinishi mumkin (masalan faqat
// Вытесняющие grafigi uchun, formula keyinroq qo'shiladi — inkremental
// rivojlanish tamoyiliga mos).
type rawCalculationType struct {
	Name         string            `yaml:"name"`
	Synonyms     map[string]string `yaml:"synonyms"`
	Displaces    []string          `yaml:"displaces"`
	Prorate      bool              `yaml:"prorate"`
	Script       string            `yaml:"script"`
	ScriptInline string            `yaml:"script_inline"`
}

type rawChartOfCalculations struct {
	Kind     string               `yaml:"kind"`
	Name     string               `yaml:"name"`
	Synonyms map[string]string    `yaml:"synonyms"`
	Types    []rawCalculationType `yaml:"types"`
}

type rawCalculationRegister struct {
	Kind     string            `yaml:"kind"`
	Name     string            `yaml:"name"`
	Synonyms map[string]string `yaml:"synonyms"`
	Chart    string            `yaml:"chart"`
	// DisplaceBy — siqib chiqarish qaysi rekvizitlar (masalan xodim) bo'yicha guruhlanadi (standart — hammasi).
	DisplaceBy []string   `yaml:"displace_by"`
	Resources  []rawField `yaml:"resources"`
	Attributes []rawField `yaml:"attributes"`
}

// ---- Buxgalteriya yadrosi (qarang: accounting.go) ----

type rawSubcontoType struct {
	Kind        string            `yaml:"kind"`
	Name        string            `yaml:"name"`
	Synonyms    map[string]string `yaml:"synonyms"`
	AllowedRefs []string          `yaml:"allowed_refs"`
}

type rawAccount struct {
	Name             string   `yaml:"name"`
	Code             string   `yaml:"code"`
	Title            string   `yaml:"title"`
	IsGroup          bool     `yaml:"is_group"`
	IsActive         *bool    `yaml:"is_active"` // nil = ko'rsatilmagan -> default true
	Parent           string   `yaml:"parent"`
	RequiredSubconto []string `yaml:"required_subconto"`
	OffBalance       *bool    `yaml:"off_balance"` // nil = körsatilmagan -> ota hisobniki
}

type rawChartOfAccounts struct {
	Kind     string            `yaml:"kind"`
	Name     string            `yaml:"name"`
	Synonyms map[string]string `yaml:"synonyms"`
	Accounts []rawAccount      `yaml:"accounts"`
}

type rawAccountingRegister struct {
	Kind       string            `yaml:"kind"`
	Name       string            `yaml:"name"`
	Synonyms   map[string]string `yaml:"synonyms"`
	Chart      string            `yaml:"chart"`
	Resources  []rawField        `yaml:"resources"`
	Attributes []rawField        `yaml:"attributes"`
	Totals     *rawTotals        `yaml:"totals"` // ixtiyoriy oylik aylanma jamlanmalari (2026-09-19)
}

// rawAccountMapping — bitta mapping yozuvi (Multi-COA, 2026-09-05). Script/
// ScriptInline — CalculationTypeDef'dagi kabi IXTIYORIY (BasedOn'dan farqli):
// oddiy N:1 nusxalash yetarli bo'lmagan holatlar uchun.
type rawAccountMapping struct {
	Source       []string `yaml:"source"`
	Target       string   `yaml:"target"`
	Script       string   `yaml:"script"`
	ScriptInline string   `yaml:"script_inline"`
}

type rawChartOfAccountsMapping struct {
	Kind        string              `yaml:"kind"`
	Name        string              `yaml:"name"`
	SourceChart string              `yaml:"source_chart"`
	TargetChart string              `yaml:"target_chart"`
	Entries     []rawAccountMapping `yaml:"entries"`
}

// ---------------------------------------------------------------------------
// Cheklovlar
// ---------------------------------------------------------------------------

// identRe — nom DB ustuni bo'lib qolgani uchun qat'iy identifikator talab qilinadi.
var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// fieldIDRe — `id:` uchun (2026-09-26): DB ustuni EMAS (irmoq_schema_fields'da
// oddiy matn), shuning uchun identRe'dan bo'shroq — lotin harf/raqam/tire/pastki
// chiziq, bo'sh joysiz.
var fieldIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// maxIdentLen — PostgreSQL identifikator chegarasi (63 bayt). Engine prefiks/suffiks
// qo'shishi mumkinligi uchun foydalanuvchi nomlariga biroz zaxira qoldiramiz.
const maxIdentLen = 48

// maxDecimalPrecision — PostgreSQL numeric uchun amaliy chegara.
const maxDecimalPrecision = 38

// maxStringLength — PostgreSQL VARCHAR(n) chegarasi (kattarog'ida jadval yaratilmaydi, C-F38).
const maxStringLength = 10485760

// StorageFormat — bazadagi jadval tuzilishi versiyasi. DDL nomuvofiq
// o'zgarsa oshiriladi (eski bazalar rad etiladi, qarang LoadFS hash).
//
//	"1" — boshlang'ich (2026-09-05...09-19)
//	"2" — accumulation registrda movement_kind (2026-09-19)
//	"3" — registr va ledger jadvallarida recorder_id indeksi (2026-10-01)
//	"4" — hujjat jadvallarida `date` (hujjat sanasi, 1C "Дата документа") va uning indeksi (2026-12-06)
//	"5" - versiya maʼlumoti siqilgan (SQLite, 2027-01-02): eski dastur uni öqiy olmaydi
//
// Tartibli butun son: standalone baza fayliga yozadi va o'zidan YANGIROQ formatdagi bazani
// ochishdan bosh tortadi (eski dastur yangi bazani "migratsiya qilib" buzib qo'ymasin).
const StorageFormat = "5"

// DocumentDateColumn — hujjat sanasi (2026-12-06, 1C "Дата документа"): har hujjat jadvalidagi tizim ustuni
// ("devor soati", registr `period`i bilan bir xil yozuv). Yaratishda beriladi (berilmasa - joriy vaqt),
// o'tkazishda o'tkazish sanasiga tenglashtiriladi - ro'yxat, jurnal va registr qoldig'i bir sanaga tayanadi.
const DocumentDateColumn = "date"

// reservedFieldNames — engine o'zi qo'shadigan xizmat ustunlari. Foydalanuvchi
// maydonlari bular bilan to'qnashmasligi kerak, aks holda DDL buziladi.
// sqlReservedWords — PostgreSQL va SQLite'da qo'shtirnoqsiz ustun nomi bo'la olmaydigan so'zlar
// (2026-12-01: `order` maydoni DDL'ni ikkala bazada yiqitdi — endi sxema yuklashda aniq xato).
var sqlReservedWords = func() map[string]struct{} {
	m := map[string]struct{}{}
	for _, w := range strings.Fields(`all analyse analyze and any array as asc asymmetric both case cast check collate column
		constraint create cross current_catalog current_date current_role current_time current_timestamp current_user
		default deferrable delete desc distinct do drop else end except exists false fetch for foreign from full grant
		group having in index initially inner insert intersect into is join lateral leading left like limit localtime
		localtimestamp natural not notnull null offset on only or order outer placing primary references returning right
		select session_user set some symmetric table then to trailing true union unique update user using values variadic
		when where window with`) {
		m[w] = struct{}{}
	}
	return m
}()

// pgSystemColumns - PostgreSQL har jadvalga özi qöşadigan ustunlar: `ctid` nomli maydon SQLite'da işlar, PostgreSQL'da
// esa jadval yaratilmas edi (C-F39).
var pgSystemColumns = map[string]bool{"ctid": true, "xmin": true, "xmax": true, "cmin": true, "cmax": true, "tableoid": true}

var reservedFieldNames = map[string]struct{}{
	"id": {}, "ref": {}, "line_no": {}, "period": {},
	"recorder": {}, "recorder_id": {}, "recorder_type": {}, "movement_kind": {},
	"active": {}, "posted": {}, "deleted": {}, "marked_for_deletion": {},
	"created_at": {}, "updated_at": {}, "version": {}, "tenant_id": {},
	"state":     {}, // §10.1, Document.States bo'lsa shu ustunga yoziladi
	"completed": {}, // §10.2, Task'ning implicit ustuni
}

// ---------------------------------------------------------------------------
// Ommaviy API
// ---------------------------------------------------------------------------

// LoadDir — sxemani disk katalogidan yuklaydi (Parse -> Link).
// Xato bo'lsa nil va SchemaErrors qaytadi: chaqiruvchi serverni shu yerda,
// ishga tushish paytida yiqitishi kerak — runtime'da emas.
func LoadDir(dir string) (*SchemaRegistry, error) {
	return LoadDirs(dir) // paketlar bilan (packages.go)
}

// LoadFS — sxemani ixtiyoriy fs.FS'dan yuklaydi (test uchun fstest.MapFS,
// production uchun os.DirFS, kelajakda embed.FS).
func LoadFS(fsys fs.FS, root string) (*SchemaRegistry, error) {
	var errs SchemaErrors
	var need PlatformNeed
	el := errorList{errs: &errs, need: &need}

	files, err := collectSchemaFiles(fsys, root)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, SchemaErrors{{File: root, Msg: "sxema fayllari topilmadi (*.yaml / *.yml)"}}
	}
	// Eng birinçi: konfiguratsiya yangiroq IRMOQ talab qilsa - faqat şu xabar (2026-12-22, platformneed.go).
	if err := checkNewerPlatform(fsys, files); err != nil {
		return nil, err
	}

	reg := &SchemaRegistry{
		Documents: make(map[string]*DocumentDef),
		Registers: make(map[string]*RegisterDef),
		Catalogs:  make(map[string]*CatalogDef),

		InformationRegisters:    make(map[string]*InformationRegisterDef),
		Tasks:                   make(map[string]*TaskDef),
		ChartsOfCharacteristics: make(map[string]*ChartOfCharacteristicsDef),
		Processors:              make(map[string]*ProcessorDef),
		Reports:                 make(map[string]*ReportDef),
		Dashboards:              make(map[string]*DashboardDef),
		Datasets:                make(map[string]*DatasetDef),
		Charts:                  make(map[string]*ChartDef),
		Roles:                   make(map[string]*RoleDef),
		Subsystems:              make(map[string]*SubsystemDef),
		Journals:                make(map[string]*JournalDef),
		ExchangePlans:           make(map[string]*ExchangePlanDef),
		ScheduledJobs:           make(map[string]*ScheduledJobDef),
		UpdateHandlers:          make(map[string]*UpdateHandlerDef),
		HTTPServices:            make(map[string]*HTTPServiceDef),

		ChartsOfCalculations: make(map[string]*ChartOfCalculationsDef),
		CalculationRegisters: make(map[string]*CalculationRegisterDef),

		ChartsOfAccounts:    make(map[string]*ChartOfAccountsDef),
		SubcontoTypes:       make(map[string]*SubcontoTypeDef),
		AccountingRegisters: make(map[string]*AccountingRegisterDef),

		ChartsOfAccountsMappings: make(map[string]*ChartOfAccountsMappingDef),
	}

	// Nomlarning global (registrga sezgir bo'lmagan) unikalligini kuzatamiz:
	// DB identifikatorlari registrni yig'ib yuboradi, "Items" va "items" to'qnashadi.
	type owner struct{ kind, file, name string }
	taken := make(map[string]owner)
	claim := func(el errorList, kind, name, file string) bool {
		key := strings.ToLower(kind + "." + name)
		if prev, ok := taken[key]; ok {
			el.addf("name", "%s.%s nomi takrorlanmoqda (avvalgi ta'rif: %s, nom: %q)", kind, name, prev.file, prev.name)
			return false
		}
		taken[key] = owner{kind: kind, file: file, name: name}
		return true
	}

	// ---- 1-bosqich: PARSE ----
	hash := &schemaTexts{Hash: sha256.New()}
	// Saqlash formati versiyasi sxema versiyasiga kiradi: DDL nomuvofiq
	// o'zgarganda (masalan 2026-09-19: registrga movement_kind ustuni) eski
	// bazalar aniq "boshqa versiya" xatosi bilan rad etiladi, tushunarsiz SQL
	// xatolari bilan emas (migratsiya hali yo'q).
	fmt.Fprintf(hash, "storage-format:%s\x00", StorageFormat)
	scriptFiles := make(map[string]string)            // doc name -> post skript yo'li (hash uchun)
	docExts := make(map[string]*DocumentExtensionDef) // hujjat kengaytmalari (B40), Link oldidan ulanadi
	docExtFile := make(map[string]string)
	var basedOnScriptFiles []basedOnScriptRef // based_on fill skriptlari (hash uchun, deterministik tartibda)
	var httpScriptFiles []httpScriptRef
	processorScriptFiles := make(map[string]string) // processor name -> skript yo'li (hash uchun)
	var calcTypeScriptFiles []calcTypeScriptRef     // CalculationType formula skriptlari (hash uchun, deterministik tartibda)
	var coaMappingScriptFiles []coaMappingScriptRef // ChartOfAccountsMapping entry skriptlari (hash uchun, deterministik tartibda)

	for _, f := range files {
		data, rerr := fs.ReadFile(fsys, f.full)
		if rerr != nil {
			el.withFile(f.rel).addf("", "faylni o'qib bo'lmadi: %v", rerr)
			continue
		}
		fmt.Fprintf(hash, "%s\x00%d\x00", f.rel, len(data))
		hash.Write(data)

		fel := el.withFile(f.rel)

		var rk rawKind
		if uerr := yaml.Unmarshal(data, &rk); uerr != nil {
			fel.addf("", "YAML sintaksis xatosi: %v", yamlMsg(uerr))
			continue
		}
		kind := rk.Kind
		if kind == "" {
			kind = InferKind(f.rel)
		}

		switch kind {
		case "package":
			continue // paket manifesti (packages.go) - ExpandLayers öqiydi, sxema obyekti emas
		case "catalog":
			rc := rawCatalog{}
			if !strictUnmarshal(fel, data, &rc) {
				continue
			}
			c := parseCatalog(fel, rc)
			if c == nil || !claim(fel, "Catalog", c.Name, f.rel) {
				continue
			}
			reg.Catalogs[c.Name] = c

		case "register":
			rr := rawRegister{}
			if !strictUnmarshal(fel, data, &rr) {
				continue
			}
			r := parseRegister(fel, rr)
			if r == nil || !claim(fel, "Register", r.Name, f.rel) {
				continue
			}
			reg.Registers[r.Name] = r

		case "document":
			rd := rawDocument{}
			if !strictUnmarshal(fel, data, &rd) {
				continue
			}
			d := parseDocument(fel, rd)
			if d == nil || !claim(fel, "Document", d.Name, f.rel) {
				continue
			}
			if rd.Script != "" {
				scriptFiles[d.Name] = path.Join(root, rd.Script)
			}
			for i, rb := range rd.BasedOn {
				if rb.Script != "" {
					basedOnScriptFiles = append(basedOnScriptFiles, basedOnScriptRef{
						doc: d.Name, idx: i, path: path.Join(root, rb.Script),
					})
				}
			}
			reg.Documents[d.Name] = d

		case "information_register":
			rp := rawInformationRegister{}
			if !strictUnmarshal(fel, data, &rp) {
				continue
			}
			pr := parseInformationRegister(fel, rp)
			if pr == nil || !claim(fel, "InformationRegister", pr.Name, f.rel) {
				continue
			}
			reg.InformationRegisters[pr.Name] = pr

		case "chart_of_characteristics":
			rcc := rawChartOfCharacteristics{}
			if !strictUnmarshal(fel, data, &rcc) {
				continue
			}
			cc := parseChartOfCharacteristics(fel, rcc)
			if cc == nil || !claim(fel, "ChartOfCharacteristics", cc.Name, f.rel) {
				continue
			}
			reg.ChartsOfCharacteristics[cc.Name] = cc

		case "processor":
			rp := rawProcessor{}
			if !strictUnmarshal(fel, data, &rp) {
				continue
			}
			p := parseProcessor(fel, rp)
			if p == nil || !claim(fel, "Processor", p.Name, f.rel) {
				continue
			}
			if rp.Script != "" {
				processorScriptFiles[p.Name] = path.Join(root, rp.Script)
			}
			reg.Processors[p.Name] = p

		case "report":
			rrep := rawReport{}
			if !strictUnmarshal(fel, data, &rrep) {
				continue
			}
			rp := parseReport(fel, rrep)
			if rp == nil || !claim(fel, "Report", rp.Name, f.rel) {
				continue
			}
			reg.Reports[rp.Name] = rp

		case "chart":
			rch := rawChart{}
			if !strictUnmarshal(fel, data, &rch) {
				continue
			}
			ch := parseChart(fel, rch)
			if ch == nil || !claim(fel, "Chart", ch.Name, f.rel) {
				continue
			}
			reg.Charts[ch.Name] = ch

		case "dataset":
			rds := rawDataset{}
			if !strictUnmarshal(fel, data, &rds) {
				continue
			}
			ds := parseDataset(fel, rds)
			if ds == nil || !claim(fel, "Dataset", ds.Name, f.rel) {
				continue
			}
			reg.Datasets[ds.Name] = ds

		case "dashboard":
			rdash := rawDashboard{}
			if !strictUnmarshal(fel, data, &rdash) {
				continue
			}
			dash := parseDashboard(fel, rdash)
			if dash == nil || !claim(fel, "Dashboard", dash.Name, f.rel) {
				continue
			}
			reg.Dashboards[dash.Name] = dash

		case "http_service":
			rh := rawHTTPService{}
			if !strictUnmarshal(fel, data, &rh) {
				continue
			}
			h := parseHTTPService(fel, rh)
			if h == nil || !claim(fel, "HTTPService", h.Name, f.rel) {
				continue
			}
			for i, rhh := range rh.Handlers {
				if rhh.Script != "" {
					httpScriptFiles = append(httpScriptFiles, httpScriptRef{service: h.Name, idx: i, path: path.Join(root, rhh.Script)})
				}
			}
			reg.HTTPServices[h.Name] = h

		case "journal":
			rj := rawJournal{}
			if !strictUnmarshal(fel, data, &rj) {
				continue
			}
			j := parseJournal(fel, rj)
			if j == nil || !claim(fel, "Journal", j.Name, f.rel) {
				continue
			}
			reg.Journals[j.Name] = j

		case "exchange_plan":
			rp := rawExchangePlan{}
			if !strictUnmarshal(fel, data, &rp) {
				continue
			}
			p := parseExchangePlan(fel, rp)
			if p == nil || !claim(fel, "ExchangePlan", p.Name, f.rel) {
				continue
			}
			reg.ExchangePlans[p.Name] = p

		case "scheduled_job":
			rsj := rawScheduledJob{}
			if !strictUnmarshal(fel, data, &rsj) {
				continue
			}
			sj := parseScheduledJob(fel, rsj)
			if sj == nil || !claim(fel, "ScheduledJob", sj.Name, f.rel) {
				continue
			}
			reg.ScheduledJobs[sj.Name] = sj

		case "update_handler":
			ruh := rawUpdateHandler{}
			if !strictUnmarshal(fel, data, &ruh) {
				continue
			}
			uh := parseUpdateHandler(fel, ruh)
			if uh == nil || !claim(fel, "UpdateHandler", uh.Name, f.rel) {
				continue
			}
			reg.UpdateHandlers[uh.Name] = uh

		case "subsystem":
			rs := rawSubsystem{}
			if !strictUnmarshal(fel, data, &rs) {
				continue
			}
			sub := parseSubsystem(fel, rs)
			if sub == nil || !claim(fel, "Subsystem", sub.Name, f.rel) {
				continue
			}
			reg.Subsystems[sub.Name] = sub

		case "app":
			ra := rawApp{}
			if !strictUnmarshal(fel, data, &ra) {
				continue
			}
			if reg.App != nil || !claim(fel, "App", "app", f.rel) {
				fel.addf("kind", "kind: app faqat bitta faylda bo'lishi mumkin")
				continue
			}
			reg.App = &AppDef{Synonyms: parseSynonyms(fel, "synonyms", "App", ra.Synonyms), HomeDashboard: ra.HomeDashboard, Backup: parseAppBackup(fel, ra)}
			parseAppAbout(fel, ra, reg.App)
			reg.App.UI = parseAppUI(fel, ra.UI)
			reg.App.Packages = ra.Packages
			reg.App.OneCSources = parseOneCSources(fel, ra.OneCSources)
			reg.App.OutboxEndpoints = parseOutboxEndpoints(fel, ra.OutboxEndpoints)
			reg.App.HTTPEndpoints = parseHTTPEndpoints(fel, ra.HTTPEndpoints)
			reg.App.Mailboxes = parseMailboxes(fel, ra.Mailboxes)
			reg.App.TelegramBots = parseTelegramBots(fel, ra.TelegramBots)
			reg.App.PhoneLines = parsePhoneLines(fel, ra.PhoneLines)
			reg.App.Update = parseAppUpdate(fel, ra.Update)

		case "app_edition":
			rae := rawAppEdition{}
			if !strictUnmarshal(fel, data, &rae) {
				continue
			}
			if reg.AppEdition != nil || !claim(fel, "AppEdition", "edition", f.rel) {
				fel.addf("kind", "kind: app_edition faqat bitta faylda bo'lishi mumkin")
				continue
			}
			reg.AppEdition = parseAppEdition(fel, rae)

		case "constants":
			rcs := rawConstants{}
			if !strictUnmarshal(fel, data, &rcs) {
				continue
			}
			for _, c := range parseConstants(fel, rcs) {
				if !claim(fel, "Constant", c.Field.Name, f.rel) {
					continue
				}
				reg.Constants = append(reg.Constants, c)
			}

		case "role":
			rrole := rawRole{}
			if !strictUnmarshal(fel, data, &rrole) {
				continue
			}
			role := parseRole(fel, rrole)
			if role == nil || !claim(fel, "Role", role.Name, f.rel) {
				continue
			}
			reg.Roles[role.Name] = role

		case "task":
			rt := rawTask{}
			if !strictUnmarshal(fel, data, &rt) {
				continue
			}
			t := parseTask(fel, rt)
			if t == nil || !claim(fel, "Task", t.Name, f.rel) {
				continue
			}
			reg.Tasks[t.Name] = t

		case "chart_of_calculations":
			rcalc := rawChartOfCalculations{}
			if !strictUnmarshal(fel, data, &rcalc) {
				continue
			}
			cc := parseChartOfCalculations(fel, rcalc)
			if cc == nil || !claim(fel, "ChartOfCalculations", cc.Name, f.rel) {
				continue
			}
			for _, rt := range rcalc.Types {
				if rt.Script != "" {
					calcTypeScriptFiles = append(calcTypeScriptFiles, calcTypeScriptRef{
						chart: cc.Name, typ: rt.Name, path: path.Join(root, rt.Script),
					})
				}
			}
			reg.ChartsOfCalculations[cc.Name] = cc

		case "calculation_register":
			rcr := rawCalculationRegister{}
			if !strictUnmarshal(fel, data, &rcr) {
				continue
			}
			cr := parseCalculationRegister(fel, rcr)
			if cr == nil || !claim(fel, "CalculationRegister", cr.Name, f.rel) {
				continue
			}
			reg.CalculationRegisters[cr.Name] = cr

		case "subconto_type":
			rt := rawSubcontoType{}
			if !strictUnmarshal(fel, data, &rt) {
				continue
			}
			st := parseSubcontoType(fel, rt)
			if st == nil || !claim(fel, "SubcontoType", st.Name, f.rel) {
				continue
			}
			reg.SubcontoTypes[st.Name] = st

		case "chart_of_accounts":
			rc2 := rawChartOfAccounts{}
			if !strictUnmarshal(fel, data, &rc2) {
				continue
			}
			c2 := parseChartOfAccounts(fel, rc2)
			if c2 == nil || !claim(fel, "ChartOfAccounts", c2.Name, f.rel) {
				continue
			}
			reg.ChartsOfAccounts[c2.Name] = c2

		case "accounting_register":
			ra := rawAccountingRegister{}
			if !strictUnmarshal(fel, data, &ra) {
				continue
			}
			ar := parseAccountingRegister(fel, ra)
			if ar == nil || !claim(fel, "AccountingRegister", ar.Name, f.rel) {
				continue
			}
			reg.AccountingRegisters[ar.Name] = ar

		case "chart_of_accounts_mapping":
			rm := rawChartOfAccountsMapping{}
			if !strictUnmarshal(fel, data, &rm) {
				continue
			}
			m := parseChartOfAccountsMapping(fel, rm)
			if m == nil || !claim(fel, "ChartOfAccountsMapping", m.Name, f.rel) {
				continue
			}
			for i, re := range rm.Entries {
				if re.Script != "" {
					coaMappingScriptFiles = append(coaMappingScriptFiles, coaMappingScriptRef{
						mapping: m.Name, idx: i, path: path.Join(root, re.Script),
					})
				}
			}
			reg.ChartsOfAccountsMappings[m.Name] = m

		case "document_extension":
			rx := rawDocumentExtension{}
			if !strictUnmarshal(fel, data, &rx) {
				continue
			}
			x := parseDocumentExtension(fel, rx)
			if x == nil || !claim(fel, "DocumentExtension", x.Name, f.rel) {
				continue
			}
			docExts[x.Name] = x
			docExtFile[x.Name] = f.rel

		case "":
			fel.addf("kind", "kind ko'rsatilmagan va papka nomidan aniqlab bo'lmadi %s", unknownKindList())
		default:
			fel.addf("kind", unknownKindMsg+": %q %s", kind, unknownKindList())
		}
	}

	// Tengo skriptlarini o'qish — deterministik tartibda (hash barqaror bo'lsin).
	for _, name := range sortedKeys(scriptFiles) {
		p := scriptFiles[name]
		src, rerr := fs.ReadFile(fsys, p)
		if rerr != nil {
			el.withFile(p).addf("", "Document.%s uchun skript fayli o'qilmadi: %v", name, rerr)
			continue
		}
		reg.Documents[name].TengoScript = string(src)
		fmt.Fprintf(hash, "%s\x00%d\x00", p, len(src))
		hash.Write(src)
		need.scanScript(p, string(src))
	}

	// HTTP servis ishlovchilari skriptlari (fayl tartibida — hash barqaror).
	for _, ref := range httpScriptFiles {
		src, rerr := fs.ReadFile(fsys, ref.path)
		if rerr != nil {
			el.withFile(ref.path).addf("", "HTTPService.%s uchun skript fayli o'qilmadi: %v", ref.service, rerr)
			continue
		}
		reg.HTTPServices[ref.service].Handlers[ref.idx].TengoScript = string(src)
		fmt.Fprintf(hash, "%s\x00%d\x00", ref.path, len(src))
		hash.Write(src)
		need.scanScript(ref.path, string(src))
	}

	// Processor skriptlarini o'qish — deterministik tartibda (hash barqaror bo'lsin).
	for _, name := range sortedKeys(processorScriptFiles) {
		p := processorScriptFiles[name]
		src, rerr := fs.ReadFile(fsys, p)
		if rerr != nil {
			el.withFile(p).addf("", "Processor.%s uchun skript fayli o'qilmadi: %v", name, rerr)
			continue
		}
		reg.Processors[name].TengoScript = string(src)
		fmt.Fprintf(hash, "%s\x00%d\x00", p, len(src))
		hash.Write(src)
		need.scanScript(p, string(src))
	}

	// CalculationType formula skriptlarini o'qish — chart nomi, keyin tur nomi
	// bo'yicha deterministik tartibda (hash barqaror bo'lsin). rt.Name
	// parseChartOfCalculations'da rad etilgan (bo'sh/takrorlangan) bo'lishi
	// mumkin — shu holda cc.Types[rt.Name] mavjud emas, xato yig'ilmasdan
	// jimgina o'tkazib yuboriladi (Parse bosqichida allaqachon xato qo'shilgan).
	sort.Slice(calcTypeScriptFiles, func(i, j int) bool {
		if calcTypeScriptFiles[i].chart != calcTypeScriptFiles[j].chart {
			return calcTypeScriptFiles[i].chart < calcTypeScriptFiles[j].chart
		}
		return calcTypeScriptFiles[i].typ < calcTypeScriptFiles[j].typ
	})
	for _, ref := range calcTypeScriptFiles {
		chart, ok := reg.ChartsOfCalculations[ref.chart]
		if !ok {
			continue
		}
		t, ok := chart.Types[ref.typ]
		if !ok {
			continue
		}
		src, rerr := fs.ReadFile(fsys, ref.path)
		if rerr != nil {
			el.withFile(ref.path).addf("", "ChartOfCalculations.%s.%s uchun skript fayli o'qilmadi: %v", ref.chart, ref.typ, rerr)
			continue
		}
		t.TengoScript = string(src)
		fmt.Fprintf(hash, "%s\x00%d\x00", ref.path, len(src))
		hash.Write(src)
		need.scanScript(ref.path, string(src))
	}

	// based_on fill skriptlarini o'qish — hujjat nomi, keyin indeks bo'yicha
	// deterministik tartibda (hash barqaror bo'lsin).
	sort.Slice(basedOnScriptFiles, func(i, j int) bool {
		if basedOnScriptFiles[i].doc != basedOnScriptFiles[j].doc {
			return basedOnScriptFiles[i].doc < basedOnScriptFiles[j].doc
		}
		return basedOnScriptFiles[i].idx < basedOnScriptFiles[j].idx
	})
	for _, ref := range basedOnScriptFiles {
		src, rerr := fs.ReadFile(fsys, ref.path)
		if rerr != nil {
			el.withFile(ref.path).addf("", "Document.%s based_on[%d] uchun skript fayli o'qilmadi: %v", ref.doc, ref.idx, rerr)
			continue
		}
		reg.Documents[ref.doc].BasedOn[ref.idx].FillScript = string(src)
		fmt.Fprintf(hash, "%s\x00%d\x00", ref.path, len(src))
		hash.Write(src)
		need.scanScript(ref.path, string(src))
	}

	// ChartOfAccountsMapping entry skriptlarini o'qish — mapping nomi, keyin
	// indeks bo'yicha deterministik tartibda (hash barqaror bo'lsin).
	sort.Slice(coaMappingScriptFiles, func(i, j int) bool {
		if coaMappingScriptFiles[i].mapping != coaMappingScriptFiles[j].mapping {
			return coaMappingScriptFiles[i].mapping < coaMappingScriptFiles[j].mapping
		}
		return coaMappingScriptFiles[i].idx < coaMappingScriptFiles[j].idx
	})
	for _, ref := range coaMappingScriptFiles {
		src, rerr := fs.ReadFile(fsys, ref.path)
		if rerr != nil {
			el.withFile(ref.path).addf("", "ChartOfAccountsMapping.%s entries[%d] uchun skript fayli o'qilmadi: %v", ref.mapping, ref.idx, rerr)
			continue
		}
		reg.ChartsOfAccountsMappings[ref.mapping].Entries[ref.idx].TengoScript = string(src)
		fmt.Fprintf(hash, "%s\x00%d\x00", ref.path, len(src))
		hash.Write(src)
		need.scanScript(ref.path, string(src))
	}

	// Parse bosqichida xato bo'lsa, Link'ka o'tishning ma'nosi yo'q:
	// yarim qurilgan sxemadan chiqadigan xatolar shovqindan boshqa narsa emas.
	if len(errs) > 0 {
		return nil, platformHint(sortErrors(errs))
	}
	reg.NeededPlatform = need

	// Hujjat kengaytmalari (B40) — hujjatlarning post_* ro'yxatlariga Link'dan oldin qo'shiladi.
	if len(docExts) > 0 {
		applyDocumentExtensions(el, reg, docExts, docExtFile)
		if len(errs) > 0 {
			return nil, sortErrors(errs)
		}
		reg.DocumentExtensions = docExts
	}

	// ---- 2-bosqich: LINK ----
	fileOf := make(map[string]string, len(taken))
	for _, o := range taken {
		fileOf[o.kind+"."+o.name] = o.file
	}
	link(el, reg, fileOf)
	if len(errs) > 0 {
		return nil, sortErrors(errs)
	}

	// ---- 3-bosqich: FINALIZE ----
	// Lookup map'lar FAQAT shu yerda quriladi: Link FieldDef'larga resolved
	// pointer yozadi, map esa qiymat nusxasini saqlaydi. Tartib teskari bo'lsa,
	// map'dagi nusxalarda resolved nil bo'lib qolardi.
	finalize(reg)

	// ---- 4-bosqich: `query:` manbali hisobotlar (2026-09-23) ----
	// So'rov matni FAQAT shu yerda tahlil qilinadi: u sxemaning finalize'dan
	// keyingi lookup map'lariga tayanadi va `query` paketi orqali bajariladi
	// (metadata uni import qila olmaydi — qarang report_query.go).
	checkDefaultConstants(el, reg, fileOf)
	checkFeatures(el, reg, fileOf) // 2026-12-12: funksional opsiyalar
	checkFieldLogic(el, reg, fileOf)
	linkJournals(el, reg, fileOf)
	linkExchangePlans(el, reg, fileOf)
	linkOneCSync(el, reg, fileOf)
	linkScheduledJobs(el, reg, fileOf)
	linkTelegramBots(el, reg, fileOf)
	linkPhoneLines(el, reg, fileOf)
	linkUpdateHandlers(el, reg, fileOf)
	applyAppEdition(el, reg, fileOf)
	checkMinPlatform(el, reg, fileOf)
	if reg.App != nil {
		// Logo / icon fayli sxemada bo'lishi shart (B44): yo'q faylga havola - yuklash xatosi.
		for _, p := range []struct{ field, v string }{{"logo", reg.App.Logo}, {"icon", reg.App.Icon}, {"exe_icon", reg.App.ExeIcon}} {
			if p.v == "" {
				continue
			}
			if _, err := fs.Stat(fsys, path.Join(root, p.v)); err != nil {
				el.withFile(fileOf["App.app"]).addf(p.field, "App: %s fayli topilmadi: %s", p.field, p.v)
			}
		}
		// P9: konfiguratsiya ma'lumot migratsiya skriptlarini o'qish.
		for i := range reg.App.Migrations {
			m := &reg.App.Migrations[i]
			b, err := fs.ReadFile(fsys, path.Join(root, m.Script))
			if err != nil {
				el.withFile(fileOf["App.app"]).addf(fmt.Sprintf("migrations[%d].script", i), "App: migratsiya skripti o'qilmadi (%s): %v", m.Script, err)
				continue
			}
			m.Source = string(b)
		}
	}
	// Excel blanklar (B30): fayl o'qiladi, o'rinbosarlari tekshiriladi.
	loadPrintTemplates(el, reg, fileOf, func(p string) ([]byte, error) { return fs.ReadFile(fsys, path.Join(root, p)) }, xlsx.Placeholders)
	linkSubsystems(el, reg, fileOf)
	resolveQueryReports(el, reg, fileOf)
	checkFeatureReports(el, reg, fileOf)
	resolveDatasets(el, reg, fileOf)
	checkDashboardDatasets(el, reg, fileOf)
	checkDatasetRowRules(el, reg, fileOf)
	checkCharts(el, reg, fileOf)
	checkDashboardQueryTotals(el, reg, fileOf)
	checkReportDrills(el, reg, fileOf)
	linkRelated(el, reg, fileOf) // 2026-12-18: so'rov hisobotlari parametrlari tayyor bo'lgaç
	if len(errs) > 0 {
		return nil, sortErrors(errs)
	}

	// Umumiy skript modullari (2026-12-01) — versiyaga kiradi (o'zgarsa skript xatti-harakati o'zgaradi).
	mods, merr := collectModules(fsys, root)
	if merr != nil {
		return nil, SchemaErrors{{File: "modules", Msg: merr.Error()}}
	}
	reg.Modules = mods
	modNames := make([]string, 0, len(mods))
	for n := range mods {
		modNames = append(modNames, n)
	}
	sort.Strings(modNames)
	for _, n := range modNames {
		fmt.Fprintf(hash, "module:%s\x00%s\x00", n, mods[n])
		reg.NeededPlatform.scanScript("modules/"+n+".tengo", mods[n])
	}
	setPostable(el, fileOf, reg, hash.texts)
	setDraftViews(el, fileOf, reg)
	if len(errs) > 0 {
		return nil, sortErrors(errs)
	}

	reg.Version = hex.EncodeToString(hash.Sum(nil))[:32]
	// Foydalanuvchi qo'llanmasi (B80) - versiyaga kirmaydi, xatosi faqat ogohlantirish.
	reg.Help, reg.HelpWarnings = collectHelp(fsys, root, reg)
	return reg, nil
}

// collectModules — `<root>/modules/*.tengo` (ichki papkalarsiz). Nom = fayl nomi
// kengaytmasiz, identifikator bo'lishi shart (Tengo `import("nom")`).
func collectModules(fsys fs.FS, root string) (map[string]string, error) {
	dir := path.Join(root, "modules")
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("modules papkasini o'qib bo'lmadi: %v", err)
	}
	out := map[string]string{}
	for _, e := range entries {
		if e.IsDir() || strings.ToLower(path.Ext(e.Name())) != ".tengo" {
			continue
		}
		name := strings.TrimSuffix(e.Name(), path.Ext(e.Name()))
		if !identRe.MatchString(name) {
			return nil, fmt.Errorf("modules/%s: modul nomi identifikator bo'lishi kerak (harf/raqam/pastki chiziq)", e.Name())
		}
		data, err := fs.ReadFile(fsys, path.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("modules/%s: %v", e.Name(), err)
		}
		out[name] = string(data)
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Fayllarni yig'ish
// ---------------------------------------------------------------------------

type schemaFile struct{ full, rel string }

// basedOnScriptRef — bitta based_on fill skriptining fayl manzili, o'qishdan
// oldin (Parse bosqichida) yig'iladi, keyin deterministik tartibda o'qiladi.
type basedOnScriptRef struct {
	doc  string
	idx  int
	path string
}

// calcTypeScriptRef — bitta CalculationType formula skriptining fayl manzili
// (chart nomi + tur nomi bo'yicha, deterministik o'qish uchun).
type calcTypeScriptRef struct {
	chart string
	typ   string
	path  string
}

// coaMappingScriptRef — bitta ChartOfAccountsMapping entry skriptining fayl
// manzili (mapping nomi + indeks bo'yicha, deterministik o'qish uchun).
type coaMappingScriptRef struct {
	mapping string
	idx     int
	path    string
}

func collectSchemaFiles(fsys fs.FS, root string) ([]schemaFile, error) {
	var out []schemaFile
	err := fs.WalkDir(fsys, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && p != root {
				return fs.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(path.Ext(p))
		if ext != ".yaml" && ext != ".yml" {
			return nil
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(p, root), "/")
		out = append(out, schemaFile{full: p, rel: rel})
		return nil
	})
	if err != nil {
		return nil, err
	}
	// WalkDir alifbo tartibida yuradi, lekin aniqlik uchun yana saralaymiz:
	// Version hash fayllar tartibiga bog'liq.
	sort.Slice(out, func(i, j int) bool { return out[i].rel < out[j].rel })
	return out, nil
}

// InferKind - kind ko'rsatilmagan bo'lsa, papka nomidan aniqlaydi (`irmoq check` ham şu bilan).
func InferKind(rel string) string {
	parts := strings.Split(rel, "/")
	if len(parts) < 2 {
		return ""
	}
	switch strings.ToLower(parts[len(parts)-2]) {
	case "catalogs", "catalog":
		return "catalog"
	case "registers", "register":
		return "register"
	case "information_registers", "information_register":
		return "information_register"
	case "documents", "document":
		return "document"
	case "charts_of_characteristics", "chart_of_characteristics":
		return "chart_of_characteristics"
	case "processors", "processor":
		return "processor"
	case "reports", "report":
		return "report"
	case "dashboards", "dashboard":
		return "dashboard"
	case "datasets", "dataset":
		return "dataset"
	case "bi_charts":
		return "chart"
	case "constants":
		return "constants"
	case "journals", "journal":
		return "journal"
	case "exchange_plans", "exchange_plan":
		return "exchange_plan"
	case "scheduled", "scheduled_jobs", "scheduled_job":
		return "scheduled_job"
	case "updates", "update_handlers", "update_handler":
		return "update_handler"
	case "extensions", "document_extensions":
		return "document_extension"
	case "http_services", "http_service":
		return "http_service"
	case "subsystems", "subsystem":
		return "subsystem"
	case "roles", "role":
		return "role"
	case "tasks", "task":
		return "task"
	case "charts_of_calculations", "chart_of_calculations":
		return "chart_of_calculations"
	case "calculation_registers", "calculation_register":
		return "calculation_register"
	case "subconto_types", "subconto_type":
		return "subconto_type"
	case "charts_of_accounts", "chart_of_accounts", "charts":
		return "chart_of_accounts"
	case "accounting_registers", "accounting_register":
		return "accounting_register"
	case "chart_of_accounts_mappings", "chart_of_accounts_mapping":
		return "chart_of_accounts_mapping"
	}
	return ""
}

// strictUnmarshal — noma'lum YAML kalitlarini ham xato deb hisoblaydi.
// Sabab: "dimension:" o'rniga "dimensions:" yozilgan xato jimgina yutilib,
// keyin runtime'da tushunarsiz xatoga aylanmasin.
func strictUnmarshal(el errorList, data []byte, out any) bool {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil {
		el.addf("", "YAML xatosi: %v", yamlMsg(err))
		return false
	}
	// Bitta fayl - bitta obyekt. `---` dan keyingi ikkinçi YAML hujjat avval jim taşlab yuborilar edi: muallif
	// ikkinçi obyektni yozgan deb öylar, dastur esa uni umuman körmas edi (2026-12-27 sinovi).
	var extra yaml.Node
	if err := dec.Decode(&extra); err == nil && extra.Kind != 0 && !(len(extra.Content) == 1 && extra.Content[0].Tag == "!!null") {
		el.addf("", "faylda ikkinchi YAML hujjat bor (%d-qator, `---` dan keyin): bitta faylda bitta obyekt - ikkinchisini alohida faylga ko'chiring", extra.Line)
		return false
	}
	el.need.scan(el.file, data, out)
	return documentIntsOK(el, data, out)
}

// ---------------------------------------------------------------------------
// Parse: obyektlar
// ---------------------------------------------------------------------------

func parseCatalog(el errorList, rc rawCatalog) *CatalogDef {
	if !checkObjectName(el, "name", "Catalog", rc.Name) {
		return nil
	}
	c := &CatalogDef{Name: rc.Name, Synonyms: parseSynonyms(el, "synonyms", "Catalog."+rc.Name, rc.Synonyms), History: rc.History}
	c.Attributes = parseFields(el, "attributes", rc.Attributes)
	if rc.Hierarchical {
		// Ierarxiya (2026-12-01): implicit rekvizitlar — `parent` (shu ma'lumotnomadagi guruh, faqat guruh
		// tanlanadi) va `is_group` (element emas, papka). Oddiy FieldDef — DDL, API, forma, import o'zgarishsiz.
		for _, f := range c.Attributes {
			if f.Name == HierarchyParent || f.Name == HierarchyIsGroup {
				el.addf("attributes", "Catalog.%s: hierarchical: true da %q nomi band (implicit rekvizit)", rc.Name, f.Name)
			}
		}
		c.Hierarchical = true
		label := CatalogLabelField(c.Attributes)
		for i := range c.Attributes {
			if f := &c.Attributes[i]; f.Name != label && !f.Optional {
				f.GroupOptional = true
			}
		}
		c.Attributes = append(c.Attributes,
			FieldDef{Name: HierarchyParent, Type: TypeRef, RefTarget: "Catalog." + rc.Name, Optional: true,
				Synonyms:     LocalizedString{"en": "Group", "ru": "Группа", "uz-Cyrl": "Гуруҳ", "uz-Latn": "Guruh"},
				ChoiceFilter: []ChoiceCondition{{Field: HierarchyIsGroup, Value: "true", HasValue: true}}},
			FieldDef{Name: HierarchyIsGroup, Type: TypeBool,
				Synonyms: LocalizedString{"en": "Is a group", "ru": "Это группа", "uz-Cyrl": "Гуруҳ (папка)", "uz-Latn": "Guruh (papka)"}},
		)
	}
	if owner := strings.TrimPrefix(strings.TrimSpace(rc.Owner), "Catalog."); owner != "" {
		// B70: egasi rekviziti - birinchi (formada tepada), barqaror id (migratsiya yangi ustun deb o'ylamasin).
		for _, f := range c.Attributes {
			if strings.EqualFold(f.Name, OwnerField) {
				el.addf("attributes", "Catalog.%s: owner: da %q nomi band (egasi rekviziti)", rc.Name, OwnerField)
			}
		}
		if strings.EqualFold(owner, rc.Name) {
			el.addf("owner", "Catalog.%s: ma'lumotnoma o'ziga bo'ysunmaydi (guruhlar uchun hierarchical: true)", rc.Name)
		}
		c.Owner = owner
		c.Attributes = append([]FieldDef{{Name: OwnerField, ID: "owner", Type: TypeRef, RefTarget: "Catalog." + owner,
			Synonyms: LocalizedString{"en": "Owner", "ru": "Владелец", "uz-Cyrl": "Эгаси", "uz-Latn": "Egasi"}}}, c.Attributes...)
	}
	c.Form = parseForm(el, "Catalog", rc.Name, rc.Form, c.Attributes, nil, nil)
	c.ListForm = parseListForm(el, "Catalog."+rc.Name, rc.ListForm, c.Attributes)
	c.Related = parseRelated(el, "Catalog."+rc.Name, rc.Related, func(n string) bool { _, ok := fieldIn(c.Attributes, n); return ok })
	c.PrintForms = parsePrintForms(el, c.PrintOwner(), rc.PrintForms)
	c.CommandPanel = parseCommandPanel(el, "Catalog."+rc.Name, rc.CommandPanel, nil, c.PrintForms, c.Related)
	c.OrderBy = parseOrderBy(el, "order_by", rc.OrderBy, c.Attributes, map[string]DataType{"created_at": TypeTimestamp})
	c.ListFormat = parseListFormat(el, "Catalog."+rc.Name, rc.ListFormat, c.Attributes, nil, false)
	c.Indexes = parseIndexes(el, "indexes", rc.Indexes, c.Attributes, nil)
	c.SearchFields, c.SearchSet = parseSearchFields(el, "search_fields", rc.SearchFields, c.Attributes, nil, nil)
	c.BeforeWrite = checkHookScript(el, "before_write", rc.BeforeWrite)
	c.BeforeDelete = checkHookScript(el, "before_delete", rc.BeforeDelete)
	c.OneC = parseOneCSync(el, "Catalog."+rc.Name, rc.OneC)
	return c
}

func parseRegister(el errorList, rr rawRegister) *RegisterDef {
	if !checkObjectName(el, "name", "Register", rr.Name) {
		return nil
	}
	r := &RegisterDef{Name: rr.Name, Synonyms: parseSynonyms(el, "synonyms", "Register."+rr.Name, rr.Synonyms)}

	kind, ok := ParseRegisterKind(rr.Type)
	if !ok {
		el.addf("type", "Register.%s: noma'lum tur %q (balance | turnover)", rr.Name, rr.Type)
	}
	r.Kind = kind

	r.Dimensions = parseFields(el, "dimensions", rr.Dimensions)
	r.Resources = parseFields(el, "resources", rr.Resources)
	r.Attributes = parseFields(el, "attributes", rr.Attributes)
	if r.Kind != KindBalance {
		rejectNonNegative(el, "Register."+rr.Name+" (type: "+r.Kind.String()+")", r.Resources)
	}

	if rr.Totals != nil && rr.Totals.Enabled {
		if r.Kind != KindBalance {
			el.addf("totals", "Register.%s: totals faqat balance turidagi registr uchun (turi: %s)", rr.Name, r.Kind)
		}
		r.Totals = true
	}

	if len(rr.Dimensions) == 0 {
		el.addf("dimensions", "Register.%s: kamida bitta o'lchov bo'lishi kerak", rr.Name)
	}
	if len(rr.Resources) == 0 {
		el.addf("resources", "Register.%s: kamida bitta resurs bo'lishi kerak", rr.Name)
	}
	for i, f := range r.Resources {
		if f.Type != TypeUnknown && !f.Type.IsNumeric() {
			el.addf(fmt.Sprintf("resources[%d].type", i),
				"Register.%s: resurs faqat son bo'lishi mumkin (int | decimal), berilgani: %s", rr.Name, f.Type)
		}
	}
	for i, f := range r.Dimensions {
		if f.Type != TypeUnknown && !f.Type.IsDimensionable() {
			el.addf(fmt.Sprintf("dimensions[%d].type", i),
				"Register.%s: o'lchov faqat diskret tip bo'lishi mumkin (uuid | int | string | timestamp | bool | ref), decimal taqiqlangan (tenglik/lock-hash beqarorligi), berilgani: %s",
				rr.Name, f.Type)
		}
	}

	// O'lchov / resurs / rekvizit nomlari bir-biri bilan ham to'qnashmasligi kerak:
	// ular bitta jadvalning ustunlariga aylanadi.
	checkFieldNameCollisions(el, "Register."+rr.Name,
		namedGroup{"dimensions", r.Dimensions},
		namedGroup{"resources", r.Resources},
		namedGroup{"attributes", r.Attributes},
	)

	r.LockDimensionOrder = parseLockOrder(el, r, rr.LockOrder)
	r.LockBy = parseLockBy(el, r, rr.LockBy)
	if r.Sequence = rr.Sequence; r.Sequence != nil && r.Kind != KindBalance {
		el.addf("sequence", "Register.%s: sequence faqat balance turidagi registr uçun", rr.Name)
	}
	r.SequenceBy = parseSequenceBy(el, r, rr.SequenceBy)
	return r
}

// parseLockBy — lock_by o'lchovlarning bo'sh bo'lmagan, takrorsiz qism-to'plami
// bo'lishi shart. Faqat balance registr (turnover'da qulf yo'q).
func parseLockBy(el errorList, r *RegisterDef, given []string) []string {
	if len(given) == 0 {
		return nil
	}
	if r.Kind != KindBalance {
		el.addf("lock_by", "Register.%s: lock_by faqat balance turidagi registr uchun", r.Name)
		return nil
	}
	seen := make(map[string]bool, len(given))
	out := make([]string, 0, len(given))
	for i, n := range given {
		if _, ok := r.dimMapOrScan(n); !ok {
			el.addf(fmt.Sprintf("lock_by[%d]", i), "Register.%s: %q o'lchovlar orasida yo'q", r.Name, n)
			continue
		}
		if seen[n] {
			el.addf(fmt.Sprintf("lock_by[%d]", i), "Register.%s: %q takrorlangan", r.Name, n)
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

// parseSequenceBy - sequence_by qulf kaliti ölçovlarining takrorsiz qismi: qulfdan tor guruh bölsa, bitta hujjat öqigan
// qoldiq bir neça guruhga tegişli bölib qolardi. Sana va `Document.*` ölçovi guruh emas.
func parseSequenceBy(el errorList, r *RegisterDef, given []string) []string {
	if len(given) == 0 {
		return nil
	}
	if on, _ := r.SequenceRule(); !on {
		el.addf("sequence_by", "Register.%s: sequence_by faqat natijasi tartibga bog'liq registrda (lock_by yoki sequence: true) maʼnoli", r.Name)
		return nil
	}
	out := make([]string, 0, len(given))
	for i, n := range given {
		at := fmt.Sprintf("sequence_by[%d]", i)
		d, ok := r.dimMapOrScan(n)
		switch {
		case !ok:
			el.addf(at, "Register.%s: %q o'lchovlar orasida yo'q", r.Name, n)
		case !slices.Contains(r.LockDims(), n):
			el.addf(at, "Register.%s: %q lock_by ölçovlari orasida bölişi kerak (lock_by: %v)", r.Name, n, r.LockBy)
		case d.Type == TypeTimestamp || d.IsAnyDocRef():
			el.addf(at, "Register.%s: %q - sana va Document.* ölçovi böyiça guruhlab bölmaydi", r.Name, n)
		case slices.Contains(out, n):
			el.addf(at, "Register.%s: %q takrorlangan", r.Name, n)
		default:
			out = append(out, n)
		}
	}
	return out
}

// dimMapOrScan — parse bosqichida (dimMap hali qurilmagan) o'lchovni nomi bo'yicha topadi.
func (r *RegisterDef) dimMapOrScan(name string) (FieldDef, bool) {
	for _, d := range r.Dimensions {
		if d.Name == name {
			return d, true
		}
	}
	return FieldDef{}, false
}

// parseLockOrder — lock_order o'lchovlar to'plamining aniq permutatsiyasi
// ekanini tekshiradi. Deadlock'siz tartiblash shunga tayanadi, shuning uchun
// "yetishmayapti" yoki "ortiqcha" holatlar jim o'tkazib yuborilmaydi.
func parseLockOrder(el errorList, r *RegisterDef, given []string) []string {
	dimNames := make([]string, 0, len(r.Dimensions))
	dimSet := make(map[string]bool, len(r.Dimensions))
	for _, d := range r.Dimensions {
		if d.Name != "" {
			dimNames = append(dimNames, d.Name)
			dimSet[d.Name] = true
		}
	}

	if len(given) == 0 {
		if r.Kind == KindBalance {
			el.addf("lock_order",
				"Register.%s: balance registr uchun lock_order majburiy (deterministik lock tartibi shunga tayanadi)", r.Name)
			return nil
		}
		// Turnover registrda qoldiq tekshiruvi yo'q, lock ham kerak emas.
		return nil
	}

	seen := make(map[string]bool, len(given))
	out := make([]string, 0, len(given))
	for i, n := range given {
		switch {
		case !dimSet[n]:
			el.addf(fmt.Sprintf("lock_order[%d]", i), "Register.%s: %q o'lchovlar orasida yo'q", r.Name, n)
		case seen[n]:
			el.addf(fmt.Sprintf("lock_order[%d]", i), "Register.%s: %q takrorlangan", r.Name, n)
		default:
			seen[n] = true
			out = append(out, n)
		}
	}
	for _, n := range dimNames {
		if !seen[n] {
			el.addf("lock_order", "Register.%s: %q o'lchovi lock_order'da ko'rsatilmagan", r.Name, n)
		}
	}
	return out
}

// parseInformationRegister — Ma'lumot registri (§6.3, 2026-08-21 qaror).
// RegisterDef'dan farqli: Kind yo'q, Fields (Resources emas) istalgan tipda
// bo'lishi mumkin. Periodic ko'rsatilmasa — standart true (eski
// PeriodicRegisterDef xulqi bilan orqaga moslik). AuditTrail faqat
// Periodic == false bo'lganda ma'noli — aks holda xato (periodik rejim
// allaqachon append-only, alohida audit jurnaliga hojat yo'q).
func parseInformationRegister(el errorList, rp rawInformationRegister) *InformationRegisterDef {
	if !checkObjectName(el, "name", "InformationRegister", rp.Name) {
		return nil
	}
	r := &InformationRegisterDef{Name: rp.Name, AuditTrail: rp.AuditTrail, Recorder: rp.Recorder, Synonyms: parseSynonyms(el, "synonyms", "InformationRegister."+rp.Name, rp.Synonyms)}
	if rp.Periodic == nil {
		r.Periodic = true
	} else {
		r.Periodic = *rp.Periodic
	}
	r.Dimensions = parseFields(el, "dimensions", rp.Dimensions)
	r.Fields = parseFields(el, "fields", rp.Fields)

	if len(rp.Dimensions) == 0 {
		el.addf("dimensions", "InformationRegister.%s: kamida bitta o'lchov bo'lishi kerak", rp.Name)
	}
	if len(rp.Fields) == 0 {
		el.addf("fields", "InformationRegister.%s: kamida bitta maydon bo'lishi kerak (masalan narx, kurs)", rp.Name)
	}
	for i, f := range r.Dimensions {
		if f.Type != TypeUnknown && !f.Type.IsDimensionable() {
			el.addf(fmt.Sprintf("dimensions[%d].type", i),
				"InformationRegister.%s: o'lchov faqat diskret tip bo'lishi mumkin (uuid | int | string | timestamp | bool | ref), decimal taqiqlangan (tenglik/lock-hash beqarorligi), berilgani: %s",
				rp.Name, f.Type)
		}
	}
	if r.AuditTrail && r.Periodic {
		el.addf("audit_trail", "InformationRegister.%s: audit_trail faqat periodic: false bilan birga ishlatiladi (periodik rejim allaqachon append-only, tarix jadvalning o'zida saqlanadi)", rp.Name)
	}

	// O'lchov / maydon nomlari bir-biri bilan to'qnashmasligi kerak: ular
	// bitta jadvalning ustunlariga aylanadi.
	checkFieldNameCollisions(el, "InformationRegister."+rp.Name,
		namedGroup{"dimensions", r.Dimensions},
		namedGroup{"fields", r.Fields},
	)
	return r
}

// scriptGlobalNames — hujjat skriptlari (o'tkazish, asosida kiritish, on_change) global'lari:
// tabel qismi nomi ular bilan bir xil bo'lmasligi kerak (businesslogic/run.go, fill.go, onchange.go).
var scriptGlobalNames = map[string]bool{
	"header": true, "prefetch": true, "balances": true, "query": true, "ledger_balances": true,
	"document_id": true, "period": true, "operative": true, "decimal": true, "reject": true,
	"movements": true, "entries": true, "records": true, "calculations": true, "constants": true,
	"source": true, "fill": true, "row": true, "set_header": true, "set_row": true, "import": true,
	// 0.60.4 (C-F42): keyin qöşilgan global'lar röyxatga kirmay qolgan edi - `notify` nomli bölim skriptdagi
	// notify(...) ni jim bekitardi. Röyxat tölaligini businesslogic.TestScriptGlobalNamesReserved tekşiradi.
	"allocate": true, "notify": true, "link": true, "outbox": true, "user_message": true, "doc_movements": true,
	"onec": true, "onec_ref": true, "section_rows": true, "set_rows": true, "add_row": true, "clear_rows": true, "stop_timer": true,
	// tayyor funksiyalar
	"is_filled": true, "to_num": true, "min_of": true, "max_of": true, "percent_of": true, "group_sum": true,
	"value_table": true, "sort_by": true, "find_rows": true, "index_by": true, "fmt_num": true, "fmt_date": true,
	"amount_in_words": true, "text_distance": true, "text_similarity": true, "year_start": true, "year_end": true,
	"quarter_start": true, "quarter_end": true, "week_start": true, "week_end": true, "day_start": true,
	"day_end": true, "year_of": true, "month_of": true, "day_of": true, "weekday_of": true, "calc_formula": true,
}

// ScriptGlobalReserved - tabel qismi şu nom bilan atalmaydi (hujjat skriptlarining global'i).
func ScriptGlobalReserved(name string) bool { return scriptGlobalNames[strings.ToLower(name)] }

func parseDocument(el errorList, rd rawDocument) *DocumentDef {
	if !checkObjectName(el, "name", "Document", rd.Name) {
		return nil
	}
	d := &DocumentDef{
		Name:            rd.Name,
		Synonyms:        parseSynonyms(el, "synonyms", "Document."+rd.Name, rd.Synonyms),
		TabularSections: make(map[string][]FieldDef, len(rd.TabularSections)),
	}
	d.HeaderFields = parseFields(el, "header", rd.Header)
	d.SectionSynonyms = parseSectionSynonyms(el, rd.Name, rd.SectionSynonyms, rd.TabularSections)
	if len(rd.Header) == 0 {
		el.addf("header", "Document.%s: sarlavha maydonlari bo'sh", rd.Name)
	}

	for _, sec := range sortedKeys(rd.TabularSections) {
		if !identRe.MatchString(sec) || len(sec) > maxIdentLen {
			el.addf("tabular_sections."+sec, "Document.%s: tabel qismi nomi noto'g'ri (identifikator, <=%d belgi)", rd.Name, maxIdentLen)
			continue
		}
		if scriptGlobalNames[strings.ToLower(sec)] {
			// Tabel qismi skriptda shu nom bilan global bo'ladi — o'rnatilgan global'ni bekitardi (2026-12-01, O5).
			el.addf("tabular_sections."+sec, "Document.%s: tabel qismi nomi %q skript global'i bilan to'qnashadi (boshqa nom tanlang)", rd.Name, sec)
			continue
		}
		fields := parseFields(el, "tabular_sections."+sec, rd.TabularSections[sec])
		if len(fields) == 0 {
			el.addf("tabular_sections."+sec, "Document.%s: tabel qismi bo'sh", rd.Name)
		}
		d.TabularSections[sec] = fields
		d.TabularOrder = append(d.TabularOrder, sec)
	}
	// Sarlavha va tabel qismi nomlari alohida jadvallarga ketadi, shuning uchun
	// ular orasida to'qnashuv muammo emas — faqat guruh ichida tekshiramiz
	// (buni parseFields allaqachon qiladi).

	// ---- states (§10.1, State Machine) ----
	// IXTIYORIY: bo'sh bo'lsa, hujjatda State Machine yo'q. Tartib saqlanadi —
	// birinchisi boshlang'ich holat. Strukturaviy o'tish grafigi YO'Q (2026-08-21
	// qaror) — bu yerda faqat nomlar to'g'ri identifikator va takrorlanmagan
	// bo'lishi tekshiriladi.
	d.States = dedupStrings(el, "states", "Document."+rd.Name, rd.States)
	for i, s := range d.States {
		if !identRe.MatchString(s) || len(s) > maxIdentLen {
			el.addf(fmt.Sprintf("states[%d]", i),
				"Document.%s: holat nomi %q identifikator bo'lishi kerak (<=%d belgi)", rd.Name, s, maxIdentLen)
		}
	}
	d.StateSynonyms = parseValueSynonyms(el, "state_synonyms", "Document."+rd.Name, "holat", rd.StateSynonyms, d.States)
	d.StateRoute = parseStateRoute(el, rd.Name, rd.StateRoute, d.States)
	d.Approval = parseApproval(el, rd.Name, rd.Approval)

	d.PostRegisters = dedupStrings(el, "post_registers", "Document."+rd.Name, rd.PostRegisters)
	d.PostLedgers = dedupStrings(el, "post_ledgers", "Document."+rd.Name, rd.PostLedgers)
	d.PostInfoRegisters = dedupStrings(el, "post_info_registers", "Document."+rd.Name, rd.PostInfoRegisters)
	d.PostCalcRegisters = dedupStrings(el, "post_calc_registers", "Document."+rd.Name, rd.PostCalcRegisters)

	switch {
	case rd.Script != "" && rd.ScriptInline != "":
		el.addf("script", "Document.%s: script va script_inline birga berilmaydi", rd.Name)
	case rd.ScriptInline != "":
		d.TengoScript = rd.ScriptInline
	case rd.Script == "" && (len(d.PostRegisters) > 0 || len(d.PostLedgers) > 0 || len(d.PostInfoRegisters) > 0 || len(d.PostCalcRegisters) > 0):
		el.addf("script", "Document.%s: post_registers/post_ledgers/post_info_registers/post_calc_registers berilgan, lekin Tengo skripti yo'q", rd.Name)
	}

	// ---- based_on ("Асосида яратиш", §6.5) ----
	// Har based_on yozuvi FieldDef emas, shuning uchun indekslar rd.BasedOn
	// bilan bir xil tartibda saqlanadi — Parse bosqichida yig'ilgan fayl
	// skript yo'llari (basedOnScriptFiles) shu indeksga qarab yoziladi, shuning
	// uchun xato bo'lsa ham qatorni tashlab yubormaymiz (append doim bajariladi).
	seenSource := make(map[string]bool, len(rd.BasedOn))
	for i, rb := range rd.BasedOn {
		p := fmt.Sprintf("based_on[%d]", i)
		bo := BasedOnDef{SourceName: rb.Source}

		switch {
		case rb.OneC != "":
			bo.SourceName = ""
			bo.OneC = parseOneCBasedOn(el, "Document."+rd.Name, p, rb)
			k := "onec:" + strings.ToLower(rb.OneC+"/"+bo.OneC.Object)
			if seenSource[k] {
				el.addf(p+".object", "Document.%s: based_on 1C manbasi %s/%s takrorlangan", rd.Name, rb.OneC, bo.OneC.Object)
			}
			seenSource[k] = true
		case rb.Source == "":
			el.addf(p+".source", "Document.%s: based_on[%d].source bo'sh", rd.Name, i)
		case seenSource[rb.Source]:
			el.addf(p+".source", "Document.%s: based_on manbasi %q takrorlangan", rd.Name, rb.Source)
		default:
			seenSource[rb.Source] = true
		}

		switch {
		case rb.Script != "" && rb.ScriptInline != "":
			el.addf(p+".script", "Document.%s: based_on[%d] uchun script va script_inline birga berilmaydi", rd.Name, i)
		case rb.ScriptInline != "":
			bo.FillScript = rb.ScriptInline
		case rb.Script == "":
			el.addf(p+".script", "Document.%s: based_on[%d] (%s) uchun to'ldirish skripti (script yoki script_inline) majburiy", rd.Name, i, rb.Source+rb.Object)
		}
		d.BasedOn = append(d.BasedOn, bo)
	}

	// ---- hujjat sanasi (2026-12-06, 1C "Дата документа"): har hujjatda tizim ustuni `date` ----
	for i, f := range d.HeaderFields {
		if strings.EqualFold(f.Name, DocumentDateColumn) {
			el.addf(fmt.Sprintf("header[%d].name", i), "Document.%s: %q - hujjat sanasi uchun tizim maydoni (har hujjatda bor), sarlavhada e'lon qilinmaydi", rd.Name, f.Name)
		}
	}

	// ---- numbering (hujjat raqami, 2026-09-17) ----
	d.Numbering = parseNumbering(el, rd.Name, rd.Numbering, d.HeaderFields)
	orderExtra := map[string]DataType{"created_at": TypeTimestamp, "posted": TypeBool, DocumentDateColumn: TypeTimestamp}
	if d.Numbering != nil {
		orderExtra["number"] = TypeString
	}
	if len(rd.States) > 0 {
		orderExtra["state"] = TypeEnum
	}
	d.OrderBy = parseOrderBy(el, "order_by", rd.OrderBy, d.HeaderFields, orderExtra)
	d.Indexes = parseIndexes(el, "indexes", rd.Indexes, append(slices.Clip(d.HeaderFields), FieldDef{Name: DocumentDateColumn, Type: TypeTimestamp}), d.TabularSections)
	var searchExtra []string
	if d.Numbering != nil {
		searchExtra = []string{"number"}
	}
	d.SearchFields, d.SearchSet = parseSearchFields(el, "search_fields", rd.SearchFields, d.HeaderFields, searchExtra, d.TabularSections)
	d.BeforeWrite = checkHookScript(el, "before_write", rd.BeforeWrite)
	d.PostQuestion = checkHookScript(el, "post_question", rd.PostQuestion)
	d.BeforeDelete = checkHookScript(el, "before_delete", rd.BeforeDelete)
	d.BeforeUnpost = checkHookScript(el, "before_unpost", rd.BeforeUnpost)
	d.OnOpen = checkHookScript(el, "on_open", rd.OnOpen)
	d.PostExternal = parsePostExternal(el, rd.Name, rd.PostExternal, d.HeaderFields)
	d.Pos = parsePos(el, rd.Name, rd.Pos, d.HeaderFields, d.TabularSections)

	// ---- form (forma joylashuvi, 2026-09-18) ----
	d.Form = parseForm(el, "Document", rd.Name, rd.Form, d.HeaderFields, d.TabularSections, FormSystemFields(d.Numbering != nil))
	d.ListForm = parseListForm(el, "Document."+rd.Name, rd.ListForm, d.HeaderFields)

	// ---- print_forms (bosma shakllar, 2026-09-18) ----
	d.PrintForms = parsePrintForms(el, d.PrintOwner(), rd.PrintForms)

	d.ClosesPeriod = rd.ClosesPeriod
	d.Sequence = rd.Sequence
	d.Posting = rd.Posting
	d.IncompleteDrafts = rd.IncompleteDrafts
	d.TimeOfDay = parseTimeOfDay(el, rd.Name, rd.TimeOfDay, rd.ClosesPeriod)
	d.History = rd.History
	d.InteractiveCreate = rd.InteractiveCreate == nil || *rd.InteractiveCreate

	// ---- on_change (1C ПриИзменении, 2026-12-01) ----
	if len(rd.OnChange) > 0 {
		d.OnChange = make(map[string]string, len(rd.OnChange))
		for key, script := range rd.OnChange {
			if strings.TrimSpace(script) == "" {
				el.addf("on_change."+key, "Document.%s: skript bo'sh", rd.Name)
				continue
			}
			sec, field, inSec := strings.Cut(key, ".")
			found := false
			if inSec {
				for _, f := range d.TabularSections[sec] {
					found = found || f.Name == field
				}
			} else {
				for _, f := range d.HeaderFields {
					found = found || f.Name == key
				}
			}
			if !found {
				el.addf("on_change."+key, "Document.%s: %q — sarlavha maydoni yoki \"qism.maydon\" bo'lishi kerak", rd.Name, key)
				continue
			}
			d.OnChange[key] = script
		}
	}

	d.FormCommands = parseFormCommands(el, rd.Name, rd.FormCommands)
	d.Related = parseRelated(el, "Document."+rd.Name, rd.Related, func(n string) bool { _, ok := fieldIn(d.HeaderFields, n); return ok || n == "number" || n == "date" })
	d.CommandPanel = parseCommandPanel(el, "Document."+rd.Name, rd.CommandPanel, d.FormCommands, d.PrintForms, d.Related)
	d.Picks = parsePicks(el, rd.Name, rd.Pick)
	d.ListFormat = parseListFormat(el, "Document."+rd.Name, rd.ListFormat, d.HeaderFields, d.TabularSections, true)

	// ---- list_totals (B23, 2026-12-01) ----
	seenLT := map[string]bool{}
	for _, key := range rd.ListTotals {
		sec, field, ok := strings.Cut(key, ".")
		var def *FieldDef
		if ok {
			for i := range d.TabularSections[sec] {
				if d.TabularSections[sec][i].Name == field {
					def = &d.TabularSections[sec][i]
				}
			}
		}
		switch {
		case def == nil:
			el.addf("list_totals", "Document.%s: %q — \"qism.maydon\" ko'rinishidagi tabel qismi maydoni bo'lishi kerak", rd.Name, key)
		case def.Type != TypeDecimal:
			el.addf("list_totals", "Document.%s: %q — faqat decimal maydon yig'iladi", rd.Name, key)
		case seenLT[key]:
			el.addf("list_totals", "Document.%s: %q takrorlangan", rd.Name, key)
		default:
			seenLT[key] = true
			d.ListTotals = append(d.ListTotals, ListTotalDef{Section: sec, Field: *def})
		}
	}

	return d
}

// defaultNumberingLength — `length:` ko'rsatilmaganda tartib raqamining xona
// soni (999999 tagacha — kichik/o'rta biznesda bir davr uchun yetarli, va
// sig'maganda ANIQ xato beriladi, qarang NumberingDef.Format).
const defaultNumberingLength = 6

// parseNumbering — `numbering:` bo'limini o'qiydi va tekshiradi. nil qaytsa,
// hujjatda raqam yo'q (pay-as-you-go: `number` ustuni ham yaratilmaydi).
//
// `number` nomli sarlavha maydoni bilan to'qnashuv ANIQ xato bilan rad
// etiladi — reservedFieldNames'ga "number"ni QO'SHIB bo'lmaydi, chunki
// raqamlash e'lon qilmagan mavjud sxemalarda "number" oddiy, qonuniy maydon
// nomi (masalan qo'lda kiritiladigan tashqi hujjat raqami).
func parseNumbering(el errorList, docName string, rn *rawNumbering, header []FieldDef) *NumberingDef {
	if rn == nil {
		return nil
	}
	n := &NumberingDef{Prefix: rn.Prefix, Length: rn.Length, Period: NumberingYear, BasePrefix: rn.BasePrefix}

	if rn.Period != "" {
		p, ok := ParseNumberingPeriod(rn.Period)
		if !ok {
			el.addf("numbering.period", "Document.%s: numbering.period %q noma'lum (none, year yoki month)", docName, rn.Period)
		} else {
			n.Period = p
		}
	}

	switch rn.Assign {
	case "", "create":
	case "post":
		n.AssignOnPost = true
	default:
		el.addf("numbering.assign", "Document.%s: numbering.assign %q noma'lum (create yoki post)", docName, rn.Assign)
	}

	if n.Length == 0 {
		n.Length = defaultNumberingLength
	}
	if n.Length < 1 || n.Length > maxNumberingLength {
		el.addf("numbering.length", "Document.%s: numbering.length %d — 1..%d oralig'ida bo'lishi kerak", docName, n.Length, maxNumberingLength)
		n.Length = defaultNumberingLength
	}

	if len(n.Prefix) > maxNumberingPrefix {
		el.addf("numbering.prefix", "Document.%s: numbering.prefix %d ta belgidan uzun (chegara %d)", docName, len(n.Prefix), maxNumberingPrefix)
	}
	if strings.ContainsFunc(n.Prefix, func(r rune) bool { return r <= 0x20 || r == 0x22 || r == 0x27 }) {
		el.addf("numbering.prefix", "Document.%s: numbering.prefix'da bo'sh joy yoki qo'shtirnoq bo'lmasligi kerak (%q)", docName, n.Prefix)
	}

	for _, f := range header {
		if strings.EqualFold(f.Name, colNumberField) {
			el.addf("numbering", "Document.%s: numbering e'lon qilingan, shuning uchun %q nomli sarlavha maydoni bo'lishi mumkin emas (bu ustunni engine o'zi to'ldiradi)", docName, f.Name)
		}
	}
	return n
}

// colNumberField — raqam yoziladigan ustun nomi (storage qatlamida ham AYNAN
// shu, qarang storage/postgres/ddl.go va storage/sqlite/ddl.go — colNumber).
const colNumberField = "number"

// parseTask — Ички Топшириқ (§10.2). Document'ga o'xshab HeaderFields'ni
// qayta ishlatadi, lekin TabularSections/PostRegisters/BasedOn/Script YO'Q —
// Task Tengo skripti emas, sof ma'lumot yozuvi (bazada saqlanadi, implicit
// `completed` ustuni bilan).
func parseTask(el errorList, rt rawTask) *TaskDef {
	if !checkObjectName(el, "name", "Task", rt.Name) {
		return nil
	}
	t := &TaskDef{Name: rt.Name, Synonyms: parseSynonyms(el, "synonyms", "Task."+rt.Name, rt.Synonyms)}
	t.HeaderFields = parseFields(el, "header", rt.Header)
	if len(rt.Header) == 0 {
		el.addf("header", "Task.%s: sarlavha maydonlari bo'sh", rt.Name)
	}
	return t
}

// ---------------------------------------------------------------------------
// Parse: Plan vidov harakteristik (ПВХ, §7.1)
// ---------------------------------------------------------------------------

// parseChartOfCharacteristics — CatalogDef.Attributes bilan bir xil
// mexanizmni (parseFields) qayta ishlatadi: har xususiyat oddiy FieldDef.
func parseChartOfCharacteristics(el errorList, rcc rawChartOfCharacteristics) *ChartOfCharacteristicsDef {
	if !checkObjectName(el, "name", "ChartOfCharacteristics", rcc.Name) {
		return nil
	}
	c := &ChartOfCharacteristicsDef{Name: rcc.Name}
	c.Characteristics = parseFields(el, "characteristics", rcc.Characteristics)
	if len(rcc.Characteristics) == 0 {
		el.addf("characteristics", "ChartOfCharacteristics.%s: kamida bitta xususiyat bo'lishi kerak", rcc.Name)
	}
	return c
}

// ---------------------------------------------------------------------------
// Parse: Обработка (§8.2)
// ---------------------------------------------------------------------------

func parseProcessor(el errorList, rp rawProcessor) *ProcessorDef {
	if !checkObjectName(el, "name", "Processor", rp.Name) {
		return nil
	}
	p := &ProcessorDef{Name: rp.Name, Synonyms: parseSynonyms(el, "synonyms", "Processor."+rp.Name, rp.Synonyms)}
	// `type: file` (2026-12-08) - faqat ishlov parametri: umumiy tahlilda string sifatida o'tadi, so'ng
	// format: file belgisi qo'yiladi (boshqa obyektlarda bu tur yo'q - typeByName'da ham yo'q).
	params := make([]rawField, len(rp.Params))
	fileParams := map[string]bool{}
	for i, rf := range rp.Params {
		if rf.Type == "file" {
			if rf.Format != "" || rf.Length != 0 || rf.Pattern != "" {
				el.addf(fmt.Sprintf("params[%d]", i), "Processor.%s: %q - type: file bilan format, length va pattern berilmaydi", rp.Name, rf.Name)
			}
			rf.Type, rf.Format, rf.Length, rf.Pattern = "string", "", 0, ""
			fileParams[rf.Name] = true
		}
		params[i] = rf
	}
	p.Params = parseFields(el, "params", params)
	for i := range p.Params {
		if fileParams[p.Params[i].Name] {
			p.Params[i].Format = FormatFile
		}
	}
	if len(rp.Result) > 0 {
		p.Result = parseFields(el, "result", rp.Result)
		if rp.Background {
			el.addf("result", "Processor.%s: result (o'qish va belgilash) background bilan birga ishlatilmaydi", rp.Name)
		}
	}

	// DocumentDef'dan farqli: skript SHARTSIZ majburiy — Processor'ning butun
	// mazmuni shu skriptda, "skriptsiz Processor" ma'nosiz.
	switch {
	case rp.Script != "" && rp.ScriptInline != "":
		el.addf("script", "Processor.%s: script va script_inline birga berilmaydi", rp.Name)
	case rp.ScriptInline != "":
		p.TengoScript = rp.ScriptInline
	case rp.Script == "":
		el.addf("script", "Processor.%s: Tengo skripti (script yoki script_inline) majburiy", rp.Name)
	}
	p.Background = rp.Background
	if t := rp.AITool; t != nil {
		desc := strings.TrimSpace(t.Description)
		mode := t.Mode
		if mode == "" {
			mode = AIToolRead
		}
		switch {
		case desc == "":
			el.addf("ai_tool.description", "Processor.%s: ai_tool.description majburiy - SI asbobni shu tavsif bo'yicha tanlaydi", rp.Name)
		case len([]rune(desc)) > 1000:
			el.addf("ai_tool.description", "Processor.%s: ai_tool.description 1000 belgidan oshmasin", rp.Name)
		}
		if mode != AIToolRead && mode != AIToolWrite {
			el.addf("ai_tool.mode", "Processor.%s: ai_tool.mode %q noto'g'ri (read | write)", rp.Name, t.Mode)
		}
		if rp.Background {
			el.addf("ai_tool", "Processor.%s: ai_tool background ishlov bilan ishlatilmaydi (SI javobni kutadi)", rp.Name)
		}
		if len(fileParams) > 0 {
			el.addf("ai_tool", "Processor.%s: ai_tool fayl parametri (type: file) bor ishlov bilan ishlatilmaydi", rp.Name)
		}
		p.AITool = &ProcessorAITool{Description: desc, Mode: mode}
	}
	if rp.Timeout != "" {
		d, err := time.ParseDuration(rp.Timeout)
		switch {
		case !rp.Background:
			el.addf("timeout", "Processor.%s: timeout faqat background: true bilan (oddiy ishlov %s ichida tugaydi)", rp.Name, "60s")
		case err != nil:
			el.addf("timeout", "Processor.%s: timeout %q noto'g'ri (misol: 30m, 2h)", rp.Name, rp.Timeout)
		case d < time.Second || d > MaxBackgroundTimeout:
			el.addf("timeout", "Processor.%s: timeout 1s..%s oralig'ida bo'lishi kerak", rp.Name, MaxBackgroundTimeout)
		default:
			p.Timeout = d
		}
	}
	return p
}

// ---------------------------------------------------------------------------
// Parse: Ish haqi va hisob-kitoblar (§9)
// ---------------------------------------------------------------------------

func parseChartOfCalculations(el errorList, rc rawChartOfCalculations) *ChartOfCalculationsDef {
	if !checkObjectName(el, "name", "ChartOfCalculations", rc.Name) {
		return nil
	}
	if len(rc.Types) == 0 {
		el.addf("types", "ChartOfCalculations.%s: bo'sh — kamida bitta hisob-kitob turi kerak", rc.Name)
	}

	c := &ChartOfCalculationsDef{Name: rc.Name, Synonyms: parseSynonyms(el, "synonyms", "ChartOfCalculations."+rc.Name, rc.Synonyms), Types: make(map[string]*CalculationTypeDef, len(rc.Types))}
	for i, rt := range rc.Types {
		p := fmt.Sprintf("types[%d]", i)
		if !checkObjectName(el, p+".name", "CalculationType", rt.Name) {
			continue
		}
		if _, dup := c.Types[rt.Name]; dup {
			el.addf(p+".name", "ChartOfCalculations.%s: hisob-kitob turi %q takrorlangan", rc.Name, rt.Name)
			continue
		}

		seen := make(map[string]bool, len(rt.Displaces))
		out := make([]string, 0, len(rt.Displaces))
		for j, d := range rt.Displaces {
			switch {
			case d == rt.Name:
				el.addf(fmt.Sprintf("%s.displaces[%d]", p, j),
					"ChartOfCalculations.%s: %s o'zini o'zi siqib chiqara olmaydi", rc.Name, rt.Name)
			case seen[d]:
				el.addf(fmt.Sprintf("%s.displaces[%d]", p, j),
					"ChartOfCalculations.%s: %s uchun %q takrorlangan", rc.Name, rt.Name, d)
			default:
				seen[d] = true
				out = append(out, d)
			}
		}
		ct := &CalculationTypeDef{Name: rt.Name, Prorate: rt.Prorate, Displaces: out, Synonyms: parseSynonyms(el, p+".synonyms", "CalculationType."+rt.Name, rt.Synonyms)}
		switch {
		case rt.Script != "" && rt.ScriptInline != "":
			el.addf(p+".script", "ChartOfCalculations.%s: %s uchun script va script_inline birga berilmaydi", rc.Name, rt.Name)
		case rt.ScriptInline != "":
			ct.TengoScript = rt.ScriptInline
		}
		// rt.Script != "" holati Parse'dan keyin, deterministik tartibda
		// (calcTypeScriptFiles orqali) o'qiladi — bu yerda faqat yig'iladi.
		c.Types[rt.Name] = ct
	}
	return c
}

func parseCalculationRegister(el errorList, rr rawCalculationRegister) *CalculationRegisterDef {
	if !checkObjectName(el, "name", "CalculationRegister", rr.Name) {
		return nil
	}
	if rr.Chart == "" {
		el.addf("chart", "CalculationRegister.%s: chart ko'rsatilmagan", rr.Name)
	}

	r := &CalculationRegisterDef{Name: rr.Name, ChartName: rr.Chart, Synonyms: parseSynonyms(el, "synonyms", "CalculationRegister."+rr.Name, rr.Synonyms)}
	r.Resources = parseFields(el, "resources", rr.Resources)
	rejectNonNegative(el, "CalculationRegister."+rr.Name, r.Resources)
	r.Attributes = parseFields(el, "attributes", rr.Attributes)
	r.DisplaceBy = dedupStrings(el, "displace_by", "CalculationRegister."+rr.Name, rr.DisplaceBy)
	for i, n := range r.DisplaceBy {
		found := false
		for _, f := range r.Attributes {
			found = found || f.Name == n
		}
		if !found {
			el.addf(fmt.Sprintf("displace_by[%d]", i), "CalculationRegister.%s: displace_by'da %q rekviziti yo'q (faqat attributes'dagi nomlar)", rr.Name, n)
		}
	}

	if len(rr.Resources) == 0 {
		el.addf("resources", "CalculationRegister.%s: kamida bitta resurs kerak (masalan summa)", rr.Name)
	}
	for i, f := range r.Resources {
		if f.Type != TypeUnknown && !f.Type.IsNumeric() {
			el.addf(fmt.Sprintf("resources[%d].type", i),
				"CalculationRegister.%s: resurs faqat son bo'lishi mumkin (int | decimal), berilgani: %s", rr.Name, f.Type)
		}
	}

	checkFieldNameCollisions(el, "CalculationRegister."+rr.Name,
		namedGroup{"resources", r.Resources},
		namedGroup{"attributes", r.Attributes},
	)

	// calculation_type / period_start / period_end / registration_period —
	// engine implicit ustunlari, YAML orqali qayta e'lon qilib bo'lmaydi.
	for _, g := range []namedGroup{{"resources", r.Resources}, {"attributes", r.Attributes}} {
		for _, f := range g.fields {
			if f.Name == "" {
				continue
			}
			if _, bad := implicitCalculationColumns[strings.ToLower(f.Name)]; bad {
				el.addf(g.path, "CalculationRegister.%s: %q — engine'ning implicit ustuni (calculation_type | period_start | period_end | registration_period), foydalanib bo'lmaydi", rr.Name, f.Name)
			}
		}
	}

	return r
}

// ---------------------------------------------------------------------------
// Parse: Buxgalteriya yadrosi
// ---------------------------------------------------------------------------

func parseSubcontoType(el errorList, rt rawSubcontoType) *SubcontoTypeDef {
	if !checkObjectName(el, "name", "SubcontoType", rt.Name) {
		return nil
	}
	if len(rt.AllowedRefs) == 0 {
		el.addf("allowed_refs", "SubcontoType.%s: kamida bitta ref ko'rsatilishi kerak", rt.Name)
	}
	seen := make(map[string]bool, len(rt.AllowedRefs))
	out := make([]string, 0, len(rt.AllowedRefs))
	for i, r := range rt.AllowedRefs {
		if seen[r] {
			el.addf(fmt.Sprintf("allowed_refs[%d]", i), "SubcontoType.%s: %q takrorlangan", rt.Name, r)
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	return &SubcontoTypeDef{Name: rt.Name, Synonyms: parseSynonyms(el, "synonyms", "SubcontoType."+rt.Name, rt.Synonyms), AllowedRefs: out}
}

func parseChartOfAccounts(el errorList, rc rawChartOfAccounts) *ChartOfAccountsDef {
	if !checkObjectName(el, "name", "ChartOfAccounts", rc.Name) {
		return nil
	}
	if len(rc.Accounts) == 0 {
		el.addf("accounts", "ChartOfAccounts.%s: bo'sh — kamida bitta hisob kerak", rc.Name)
	}

	c := &ChartOfAccountsDef{Name: rc.Name, Synonyms: parseSynonyms(el, "synonyms", "ChartOfAccounts."+rc.Name, rc.Synonyms), Accounts: make(map[string]*AccountDef, len(rc.Accounts))}
	byCode := make(map[string]*AccountDef, len(rc.Accounts))

	for i, ra := range rc.Accounts {
		p := fmt.Sprintf("accounts[%d]", i)
		if !checkObjectName(el, p+".name", "Account", ra.Name) {
			continue
		}
		if _, dup := c.Accounts[ra.Name]; dup {
			el.addf(p+".name", "ChartOfAccounts.%s: hisob %q takrorlangan", rc.Name, ra.Name)
			continue
		}

		switch {
		case ra.Code == "":
			el.addf(p+".code", "ChartOfAccounts.%s: %s hisobining kodi bo'sh", rc.Name, ra.Name)
		default:
			if prev, dup := byCode[ra.Code]; dup {
				el.addf(p+".code", "ChartOfAccounts.%s: kod %q takrorlangan (%s va %s)", rc.Name, ra.Code, prev.Name, ra.Name)
			}
		}
		if ra.Title == "" {
			el.addf(p+".title", "ChartOfAccounts.%s: %s hisobining title'i bo'sh", rc.Name, ra.Name)
		}
		if ra.IsGroup && len(ra.RequiredSubconto) > 0 {
			el.addf(p+".required_subconto", "ChartOfAccounts.%s: %s — guruh hisob, unga provodka yozilmaydi, required_subconto ma'nosiz", rc.Name, ra.Name)
		}

		reqSeen := make(map[string]bool, len(ra.RequiredSubconto))
		reqOut := make([]string, 0, len(ra.RequiredSubconto))
		for j, s := range ra.RequiredSubconto {
			if reqSeen[s] {
				el.addf(fmt.Sprintf("%s.required_subconto[%d]", p, j), "ChartOfAccounts.%s: %s uchun %q takrorlangan", rc.Name, ra.Name, s)
				continue
			}
			reqSeen[s] = true
			reqOut = append(reqOut, s)
		}

		isActive := true
		if ra.IsActive != nil {
			isActive = *ra.IsActive
		}

		a := &AccountDef{
			Name: ra.Name, Code: ra.Code, Title: ra.Title,
			IsGroup: ra.IsGroup, IsActive: isActive,
			ParentName: ra.Parent, RequiredSubconto: reqOut,
			offBalance: ra.OffBalance, OffBalance: ra.OffBalance != nil && *ra.OffBalance,
		}
		c.Accounts[ra.Name] = a
		if ra.Code != "" {
			if _, dup := byCode[ra.Code]; !dup {
				byCode[ra.Code] = a
			}
		}
	}

	c.byCode = byCode
	return c
}

func parseAccountingRegister(el errorList, rr rawAccountingRegister) *AccountingRegisterDef {
	if !checkObjectName(el, "name", "AccountingRegister", rr.Name) {
		return nil
	}
	if rr.Chart == "" {
		el.addf("chart", "AccountingRegister.%s: chart ko'rsatilmagan", rr.Name)
	}

	r := &AccountingRegisterDef{Name: rr.Name, ChartName: rr.Chart, Synonyms: parseSynonyms(el, "synonyms", "AccountingRegister."+rr.Name, rr.Synonyms)}
	r.Resources = parseFields(el, "resources", rr.Resources)
	rejectNonNegative(el, "AccountingRegister."+rr.Name, r.Resources)
	r.Attributes = parseFields(el, "attributes", rr.Attributes)
	r.Totals = rr.Totals != nil && rr.Totals.Enabled

	if len(rr.Resources) == 0 {
		el.addf("resources", "AccountingRegister.%s: kamida bitta resurs kerak (masalan amount)", rr.Name)
	}
	for i, f := range r.Resources {
		if f.Type != TypeUnknown && !f.Type.IsNumeric() {
			el.addf(fmt.Sprintf("resources[%d].type", i),
				"AccountingRegister.%s: resurs faqat son bo'lishi mumkin (int | decimal), berilgani: %s", rr.Name, f.Type)
		}
	}

	checkFieldNameCollisions(el, "AccountingRegister."+rr.Name,
		namedGroup{"resources", r.Resources},
		namedGroup{"attributes", r.Attributes},
	)

	// debit_account / credit_account / subconto_dt / subconto_ct — engine
	// implicit ustunlari, YAML orqali qayta e'lon qilib bo'lmaydi.
	for _, g := range []namedGroup{{"resources", r.Resources}, {"attributes", r.Attributes}} {
		for _, f := range g.fields {
			if f.Name == "" {
				continue
			}
			if _, bad := implicitAccountingColumns[strings.ToLower(f.Name)]; bad {
				el.addf(g.path, "AccountingRegister.%s: %q — engine'ning implicit ustuni (debit_account | credit_account | subconto_dt | subconto_ct), foydalanib bo'lmaydi", rr.Name, f.Name)
			}
		}
	}

	return r
}

// parseChartOfAccountsMapping — Multi-COA tarjima sxemasi (2026-09-05,
// qarang: coa_mapping.go). Bu bosqichda faqat XOM matnlar tekshiriladi
// (source_chart/target_chart/source/target string sifatida); haqiqiy
// *AccountDef'larga hal qilish Link bosqichida (charts hali to'liq
// yuklanmagan bo'lishi mumkin).
func parseChartOfAccountsMapping(el errorList, rm rawChartOfAccountsMapping) *ChartOfAccountsMappingDef {
	if !checkObjectName(el, "name", "ChartOfAccountsMapping", rm.Name) {
		return nil
	}
	if rm.SourceChart == "" {
		el.addf("source_chart", "ChartOfAccountsMapping.%s: source_chart ko'rsatilmagan", rm.Name)
	}
	if rm.TargetChart == "" {
		el.addf("target_chart", "ChartOfAccountsMapping.%s: target_chart ko'rsatilmagan", rm.Name)
	}
	if rm.SourceChart != "" && rm.SourceChart == rm.TargetChart {
		el.addf("target_chart", "ChartOfAccountsMapping.%s: source_chart va target_chart bir xil (%q) bo'lishi mumkin emas", rm.Name, rm.SourceChart)
	}
	if len(rm.Entries) == 0 {
		el.addf("entries", "ChartOfAccountsMapping.%s: bo'sh — kamida bitta mapping yozuvi kerak", rm.Name)
	}

	m := &ChartOfAccountsMappingDef{
		Name: rm.Name, SourceChartName: rm.SourceChart, TargetChartName: rm.TargetChart,
	}

	// Manba hisob nomi butun mapping bo'ylab (barcha yozuvlar orasida) FAQAT
	// bitta yozuvga tegishli bo'lishi kerak — aks holda qaysi nishonga
	// tushishi noaniq bo'lib qolardi (N:1 — ha, N:M — yo'q).
	sourceOwner := make(map[string]int, len(rm.Entries))

	for i, re := range rm.Entries {
		p := fmt.Sprintf("entries[%d]", i)
		if len(re.Source) == 0 {
			el.addf(p+".source", "ChartOfAccountsMapping.%s: entries[%d].source bo'sh — kamida bitta manba hisob kerak", rm.Name, i)
		}
		if re.Target == "" {
			el.addf(p+".target", "ChartOfAccountsMapping.%s: entries[%d].target ko'rsatilmagan", rm.Name, i)
		}
		if re.Script != "" && re.ScriptInline != "" {
			el.addf(p+".script", "ChartOfAccountsMapping.%s: entries[%d] uchun script va script_inline birga berilmaydi", rm.Name, i)
		}

		seenInEntry := make(map[string]bool, len(re.Source))
		srcOut := make([]string, 0, len(re.Source))
		for j, s := range re.Source {
			if s == "" {
				el.addf(fmt.Sprintf("%s.source[%d]", p, j), "ChartOfAccountsMapping.%s: entries[%d].source[%d] bo'sh", rm.Name, i, j)
				continue
			}
			if seenInEntry[s] {
				el.addf(fmt.Sprintf("%s.source[%d]", p, j), "ChartOfAccountsMapping.%s: entries[%d] ichida %q takrorlangan", rm.Name, i, s)
				continue
			}
			seenInEntry[s] = true
			if prev, dup := sourceOwner[s]; dup {
				el.addf(fmt.Sprintf("%s.source[%d]", p, j), "ChartOfAccountsMapping.%s: manba hisob %q entries[%d] va entries[%d] ikkalasida ham bor — bitta hisob faqat bitta yozuvga tegishli bo'lishi kerak", rm.Name, s, prev, i)
				continue
			}
			sourceOwner[s] = i
			srcOut = append(srcOut, s)
		}

		m.Entries = append(m.Entries, AccountMappingDef{
			SourceNames: srcOut, TargetName: re.Target, TengoScript: re.ScriptInline,
		})
	}

	return m
}

// ---------------------------------------------------------------------------
// Parse: maydonlar
// ---------------------------------------------------------------------------

func parseFields(el errorList, path string, raw []rawField) []FieldDef {
	return parseFieldsOpt(el, path, raw, false)
}

// parseFieldsOpt — allowReserved: xizmat ustunlari nomlari (period, date, id ...) ruxsat - BI nusxa jadvalida
// xizmat ustunlari yo'q (0.30 BI-1).
func parseFieldsOpt(el errorList, path string, raw []rawField, allowReserved bool) []FieldDef {
	out := make([]FieldDef, 0, len(raw))
	seen := make(map[string]int, len(raw))
	seenID := make(map[string]int, len(raw))

	for i, rf := range raw {
		p := fmt.Sprintf("%s[%d]", path, i)
		f := FieldDef{
			Name:              rf.Name,
			ID:                rf.ID,
			RefTarget:         rf.Ref,
			Refs:              rf.Refs,
			Length:            rf.Length,
			Precision:         rf.Precision,
			Scale:             rf.Scale,
			IsIndexed:         rf.Indexed,
			Values:            rf.Values,
			DefaultConstant:   rf.DefaultConstant,
			Multiline:         rf.Multiline,
			AutoSingle:        rf.AutoSingle,
			NonNegative:       rf.NonNegative.ptr(),
			NonNegativeUnless: rf.NonNegative.Unless,
			Format:            rf.Format,
			Synonyms:          parseSynonyms(el, p+".synonyms", "maydon "+rf.Name, rf.Synonyms),
		}

		switch {
		case rf.Name == "":
			el.addc(p+".name", "name_empty", []any{"n", i + 1}, "maydon nomi bo'sh")
		case !identRe.MatchString(rf.Name):
			el.addc(p+".name", "name_bad", []any{"name", rf.Name}, "%q — identifikator bo'lishi kerak (harf/raqam/pastki chiziq, raqam bilan boshlanmaydi)", rf.Name)
		case len(rf.Name) > maxIdentLen:
			el.addc(p+".name", "name_long", []any{"name", rf.Name, "max", maxIdentLen}, "%q juda uzun (%d belgi, ruxsat: %d)", rf.Name, len(rf.Name), maxIdentLen)
		default:
			low := strings.ToLower(rf.Name)
			if _, bad := reservedFieldNames[low]; bad && !allowReserved {
				el.addc(p+".name", "name_reserved", []any{"name", rf.Name}, "%q — engine'ning xizmat ustuni, foydalanib bo'lmaydi", rf.Name)
			}
			if pgSystemColumns[low] {
				el.addc(p+".name", "name_reserved", []any{"name", rf.Name}, "%q — PostgreSQL jadvalining tizim ustuni (jadval yaratilmaydi), boşqa nom bering", rf.Name)
			}
			if _, bad := sqlReservedWords[low]; bad {
				el.addc(p+".name", "name_reserved", []any{"name", rf.Name}, "%q — SQL zaxira so'zi (jadval ustuni bo'la olmaydi), boshqa nom bering, masalan %q", rf.Name, rf.Name+"_ref")
			}
			if prev, dup := seen[low]; dup {
				el.addc(p+".name", "name_dup", []any{"name", rf.Name}, "%q takrorlanmoqda (avval %s[%d] da)", rf.Name, path, prev)
			} else {
				seen[low] = i
			}
		}

		if rf.ID != "" {
			switch {
			case !fieldIDRe.MatchString(rf.ID):
				el.addf(p+".id", "%q — id faqat lotin harf/raqam/tire/pastki chiziqdan iborat bo'lishi kerak", rf.ID)
			case len(rf.ID) > maxIdentLen:
				el.addf(p+".id", "%q juda uzun (%d belgi, ruxsat: %d)", rf.ID, len(rf.ID), maxIdentLen)
			default:
				if prev, dup := seenID[rf.ID]; dup {
					el.addf(p+".id", "id %q takrorlanmoqda (avval %s[%d] da)", rf.ID, path, prev)
				} else {
					seenID[rf.ID] = i
				}
			}
		}

		t, ok := ParseDataType(rf.Type)
		if !ok {
			if rf.Type == "" {
				el.addf(p+".type", "tip ko'rsatilmagan")
			} else {
				el.addf(p+".type", "noma'lum tip %q", rf.Type)
			}
		}
		f.Type = t
		parseFieldPattern(el, p, &f, t, rf)
		if len(rf.ValueSynonyms) > 0 {
			if t != TypeEnum {
				el.addf(p+".value_synonyms", "maydon %s: value_synonyms faqat type: enum uchun (tip: %s)", rf.Name, t)
			} else {
				f.ValueSynonyms = parseValueSynonyms(el, p+".value_synonyms", "maydon "+rf.Name, "enum qiymati", rf.ValueSynonyms, rf.Values)
			}
		}
		if len(rf.ChoiceFilter) > 0 {
			if t != TypeRef {
				el.addf(p+".choice_filter", "maydon %s: choice_filter faqat type: ref uchun (tip: %s)", rf.Name, t)
			}
			for j, rc := range rf.ChoiceFilter {
				cp := fmt.Sprintf("%s.choice_filter[%d]", p, j)
				c := ChoiceCondition{Field: rc.Field, EqualsField: rc.EqualsField}
				if rc.Value != nil {
					c.Value, c.HasValue = *rc.Value, true
				}
				if len(rc.InHierarchy) > 0 {
					if rc.Field != "" || rc.EqualsField != "" || rc.Value != nil {
						el.addf(cp, "choice_filter: in_hierarchy boshqa shartlar (field, equals_field, value) bilan birga berilmaydi")
					}
					for k, n := range rc.InHierarchy {
						if strings.TrimSpace(n) == "" {
							el.addf(fmt.Sprintf("%s.in_hierarchy[%d]", cp, k), "choice_filter: in_hierarchy'da bo'sh hisob nomi")
						}
					}
					for k, n := range rc.Except {
						if strings.TrimSpace(n) == "" {
							el.addf(fmt.Sprintf("%s.except[%d]", cp, k), "choice_filter: except'da böş hisob nomi")
						}
					}
					c.InHierarchy = append([]string(nil), rc.InHierarchy...)
					c.Except = append([]string(nil), rc.Except...)
					f.ChoiceFilter = append(f.ChoiceFilter, c)
					continue
				}
				if len(rc.Except) > 0 {
					el.addf(cp+".except", "choice_filter: except faqat in_hierarchy bilan birga beriladi")
				}
				switch {
				case rc.Field == "":
					el.addf(cp+".field", "choice_filter: field (nishon ma'lumotnoma rekviziti) majburiy")
				case !identRe.MatchString(rc.Field):
					el.addf(cp+".field", "%q — identifikator bo'lishi kerak", rc.Field)
				}
				if (rc.EqualsField != "") == c.HasValue {
					el.addf(cp, "choice_filter: equals_field va value dan AYNAN bittasi berilishi kerak")
				}
				f.ChoiceFilter = append(f.ChoiceFilter, c)
			}
		}
		checkFieldFormat(el, p+".format", &f)
		parseFieldLogic(el, p, &f, rf)
		validateFieldShape(el, p, f)
		if rf.Multiline && f.Type != TypeString {
			el.addf(p+".multiline", "%q: multiline faqat string maydon uchun", rf.Name)
		}
		f.DeadlineWarn = parseDeadlineWarn(el, p+".deadline_warn", f, rf.DeadlineWarn)
		if rf.NonNegative.Err != "" {
			el.addf(p+".non_negative", "%q: %s", rf.Name, rf.NonNegative.Err)
		}
		if rf.NonNegative.Set && path != "resources" {
			el.addf(p+".non_negative", "%q: non_negative faqat qoldiq registri (register, type: balance) resursida", rf.Name)
		}
		if rf.AutoSingle && (f.Type != TypeRef || !strings.HasPrefix(f.RefTarget, "Catalog.")) {
			el.addf(p+".auto_single", "%q: auto_single faqat ma'lumotnomaga havola (ref: Catalog.X) uchun", rf.Name)
		}
		if rf.Optional {
			// string — bo'sh "" (NOT NULL); qolgan turlar (2026-12-01, O5) — NULL. bool (har doim
			// true/false) va ПВХ (o'zi ixtiyoriy) uchun ma'nosiz.
			if f.Type == TypeBool || (f.Type == TypeRef && strings.HasPrefix(f.RefTarget, "ChartOfCharacteristics.")) {
				el.addf(p+".optional", "%q: optional bool va ПВХ maydoni uchun qo'llanmaydi", rf.Name)
			}
			f.Optional = true
		}
		out = append(out, f)
	}
	return out
}

// validateFieldShape — tipga mos kelmaydigan atributlarni ushlaydi.
func validateFieldShape(el errorList, p string, f FieldDef) {
	if f.Type == TypeRef && f.RefTarget == "" && len(f.Refs) == 0 {
		el.addc(p+".ref", "ref_missing", []any{"name", f.Name}, "type: ref uchun ref majburiy (masalan \"Catalog.Items\" yoki \"Document.*\")")
	}
	if f.Type == TypeRef && f.RefTarget != "" && len(f.Refs) > 0 {
		el.addf(p+".refs", "ref va refs bir vaqtda berilmaydi")
	}
	if f.Type != TypeRef && f.RefTarget != "" {
		el.addf(p+".ref", "ref faqat type: ref uchun beriladi (tip: %s)", f.Type)
	}
	if f.Type != TypeRef && len(f.Refs) > 0 {
		el.addf(p+".refs", "refs faqat type: ref uchun beriladi (tip: %s)", f.Type)
	}

	if f.Length != 0 && f.Type != TypeString {
		el.addf(p+".length", "length faqat type: string uchun beriladi (tip: %s)", f.Type)
	}
	if f.Length < 0 {
		el.addf(p+".length", "length manfiy bo'lishi mumkin emas")
	}
	if f.Length > maxStringLength {
		el.addc(p+".length", "length_big", []any{"name", f.Name, "max", maxStringLength}, "length juda katta (%d, ruxsat: %d) - çeklanmagan matn uçun length yozmang", f.Length, maxStringLength)
	}

	if f.Type == TypeDecimal {
		switch {
		case f.Precision <= 0:
			el.addc(p+".precision", "precision_missing", []any{"name", f.Name}, "type: decimal uchun precision > 0 bo'lishi shart")
		case f.Precision > maxDecimalPrecision:
			el.addc(p+".precision", "precision_big", []any{"name", f.Name, "max", maxDecimalPrecision}, "precision juda katta (%d, ruxsat: %d)", f.Precision, maxDecimalPrecision)
		}
		switch {
		case f.Scale < 0:
			el.addf(p+".scale", "scale manfiy bo'lishi mumkin emas")
		case f.Precision > 0 && f.Scale > f.Precision:
			el.addc(p+".scale", "scale_big", []any{"name", f.Name}, "scale (%d) precision'dan (%d) katta bo'lishi mumkin emas", f.Scale, f.Precision)
		}
	} else {
		if f.Precision != 0 {
			el.addf(p+".precision", "precision faqat type: decimal uchun beriladi (tip: %s)", f.Type)
		}
		if f.Scale != 0 {
			el.addf(p+".scale", "scale faqat type: decimal uchun beriladi (tip: %s)", f.Type)
		}
	}

	// type: enum — §12.2 "Перечисления" (2026-08-21 qaror): mahalliy, maydonga
	// biriktirilgan qiymatlar ro'yxati (nomlangan/qayta ishlatiladigan mustaqil
	// kind emas).
	if f.Type == TypeEnum {
		if len(f.Values) == 0 {
			el.addc(p+".values", "values_missing", []any{"name", f.Name}, "type: enum uchun values majburiy (kamida bitta qiymat)")
		}
		seen := make(map[string]bool, len(f.Values))
		for i, v := range f.Values {
			vp := fmt.Sprintf("%s.values[%d]", p, i)
			switch {
			case !identRe.MatchString(v):
				el.addc(vp, "value_bad", []any{"name", f.Name, "value", v}, "enum qiymati %q identifikator bo'lishi kerak (harf/raqam/pastki chiziq, raqam bilan boshlanmaydi)", v)
			case len(v) > maxIdentLen:
				el.addf(vp, "enum qiymati %q juda uzun (%d belgi, ruxsat: %d)", v, len(v), maxIdentLen)
			case seen[v]:
				el.addc(vp, "value_dup", []any{"name", f.Name, "value", v}, "enum qiymati %q takrorlangan", v)
			default:
				seen[v] = true
			}
		}
	} else if len(f.Values) > 0 {
		el.addf(p+".values", "values faqat type: enum uchun beriladi (tip: %s)", f.Type)
	}
}

type namedGroup struct {
	path   string
	fields []FieldDef
}

func checkFieldNameCollisions(el errorList, obj string, groups ...namedGroup) {
	owner := make(map[string]string)
	for _, g := range groups {
		for _, f := range g.fields {
			if f.Name == "" {
				continue
			}
			low := strings.ToLower(f.Name)
			if prev, ok := owner[low]; ok && prev != g.path {
				el.addf(g.path, "%s: %q nomi %s ichida ham bor — bitta jadvalning ustunlari to'qnashadi", obj, f.Name, prev)
				continue
			}
			owner[low] = g.path
		}
	}
}

func checkObjectName(el errorList, p, kind, name string) bool {
	switch {
	case name == "":
		el.addf(p, "%s nomi bo'sh", kind)
	case !identRe.MatchString(name):
		el.addf(p, "%s nomi identifikator bo'lishi kerak: %q", kind, name)
	case len(name) > maxIdentLen:
		el.addf(p, "%s nomi juda uzun (%d belgi, ruxsat: %d)", kind, len(name), maxIdentLen)
	default:
		return true
	}
	return false
}

func dedupStrings(el errorList, p, obj string, in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if seen[s] {
			el.addf(p, "%s: %q takrorlangan", obj, s)
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// ---------------------------------------------------------------------------
// Link
// ---------------------------------------------------------------------------

// link — barcha xom havolalarni pointer'ga aylantiradi. Shundan keyin runtime'da
// birorta ham string lookup qolmaydi: Ref(...) = to'g'ridan-to'g'ri dereference.
// checkOwnerCycles - A ning egasi B, B ning egasi A bölsa ikkalasiga ham birinçi element yozib bölmaydi: ega
// majburiy, u esa hali yöq (C-F44). Özi öziga ega bölişini parseCatalog rad etadi.
func checkOwnerCycles(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	reported := map[string]bool{}
	for _, start := range sortedKeys(reg.Catalogs) {
		chain := []string{start}
		for cur := start; !reported[cur]; {
			c := reg.Catalogs[cur]
			if c == nil || c.Owner == "" || c.Owner == cur || len(chain) > len(reg.Catalogs) {
				break // egasi yöq yoki aylana bundan keyinda - uni öz elementidan boşlanganda topiladi
			}
			cur = c.Owner
			chain = append(chain, cur)
			if cur != start {
				continue
			}
			for _, n := range chain {
				reported[n] = true
			}
			el.withFile(fileOf["Catalog."+start]).addf("owner", "egalik aylanasi: %s - birorta element yaratib bölmaydi", strings.Join(chain, " -> "))
		}
	}
}

func link(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	checkDocumentTableNames(el, reg, fileOf)
	checkOwnerCycles(el, reg, fileOf)
	resolveGroup := func(fel errorList, obj, path string, fields []FieldDef) {
		for i := range fields {
			if fields[i].Type != TypeRef {
				continue
			}
			// P10 tarkibiy hujjat havolasi hozircha faqat jamg'aruvchi registr maydonlarida ishlaydi (posting
			// yozadi va tekshiradi); ma'lumotnoma, hujjat va boshqalarda API/UI uni bilmaydi (2026-12-06).
			if fields[i].IsAnyDocRef() && !strings.HasPrefix(obj, "Register.") {
				fel.addf(fmt.Sprintf("%s[%d].ref", path, i), "%s: \"Document.*\" / refs hozircha faqat jamg'aruvchi registr (kind: register) maydonlarida ishlatiladi", obj)
				continue
			}
			if len(fields[i].Refs) > 0 {
				for j, r := range fields[i].Refs {
					kind, dname, ok := strings.Cut(r, ".")
					if !ok || kind != "Document" || dname == "" || dname == "*" {
						fel.addf(fmt.Sprintf("%s[%d].refs[%d]", path, i, j), "%s: refs faqat \"Document.<Nom>\" bo'lishi mumkin: %q", obj, r)
						continue
					}
					if _, found := reg.Documents[dname]; !found {
						fel.addf(fmt.Sprintf("%s[%d].refs[%d]", path, i, j), "%s: Document.%s topilmadi", obj, dname)
					}
				}
				fields[i].resolved = "Document.*"
				continue
			}
			target, err := resolveRef(reg, fields[i].RefTarget)
			if err != "" {
				fel.addf(fmt.Sprintf("%s[%d].ref", path, i), "%s: %s", obj, err)
				continue
			}
			fields[i].resolved = target
			autoOwnerFilter(fields, i)
			checkChoiceFilter(fel, obj, fmt.Sprintf("%s[%d]", path, i), fields, i)
		}
	}

	for _, name := range sortedKeys(reg.Catalogs) {
		c := reg.Catalogs[name]
		fel := el.withFile(fileOf["Catalog."+name])
		resolveGroup(fel, "Catalog."+name, "attributes", c.Attributes)
	}

	for i := range reg.Constants {
		c := &reg.Constants[i]
		fel := el.withFile(fileOf["Constant."+c.Field.Name])
		one := []FieldDef{c.Field}
		resolveGroup(fel, "Constant."+c.Field.Name, "constants", one)
		c.Field = one[0]
	}

	for _, name := range sortedKeys(reg.Registers) {
		r := reg.Registers[name]
		fel := el.withFile(fileOf["Register."+name])
		resolveGroup(fel, "Register."+name, "dimensions", r.Dimensions)
		resolveGroup(fel, "Register."+name, "resources", r.Resources)
		resolveGroup(fel, "Register."+name, "attributes", r.Attributes)
		linkNonNegativeUnless(fel, reg, "Register."+name, r.Resources)
		// P10: tarkibiy havola ikkinchi ustun `<nom>_type` ni oladi - shu nomli maydon bilan to'qnashmasin.
		names := map[string]bool{}
		for _, grp := range [][]FieldDef{r.Dimensions, r.Resources, r.Attributes} {
			for _, f := range grp {
				names[strings.ToLower(f.Name)] = true
			}
		}
		for _, grp := range [][]FieldDef{r.Dimensions, r.Resources, r.Attributes} {
			for _, f := range grp {
				if f.IsAnyDocRef() && names[strings.ToLower(f.Name)+"_type"] {
					fel.addf("dimensions", "Register.%s: %q tarkibiy havolasi %q ustunini egallaydi - shu nomli maydon bo'lmasligi kerak", name, f.Name, f.Name+"_type")
				}
			}
		}
	}

	for _, name := range sortedKeys(reg.InformationRegisters) {
		r := reg.InformationRegisters[name]
		fel := el.withFile(fileOf["InformationRegister."+name])
		resolveGroup(fel, "InformationRegister."+name, "dimensions", r.Dimensions)
		resolveGroup(fel, "InformationRegister."+name, "fields", r.Fields)
	}

	for _, name := range sortedKeys(reg.ChartsOfCharacteristics) {
		c := reg.ChartsOfCharacteristics[name]
		fel := el.withFile(fileOf["ChartOfCharacteristics."+name])
		resolveGroup(fel, "ChartOfCharacteristics."+name, "characteristics", c.Characteristics)
	}

	for _, name := range sortedKeys(reg.Processors) {
		p := reg.Processors[name]
		fel := el.withFile(fileOf["Processor."+name])
		resolveGroup(fel, "Processor."+name, "params", p.Params)
		resolveGroup(fel, "Processor."+name, "result", p.Result)
	}

	for _, name := range sortedKeys(reg.Reports) {
		linkReport(el.withFile(fileOf["Report."+name]), reg, reg.Reports[name])
	}

	for _, name := range sortedKeys(reg.Dashboards) {
		linkDashboard(el.withFile(fileOf["Dashboard."+name]), reg, reg.Dashboards[name])
	}

	linkStateRoutes(el, reg, fileOf)
	linkApprovals(el, reg, fileOf)
	linkPos(el, reg, fileOf)

	for _, name := range sortedKeys(reg.Roles) {
		linkRole(el.withFile(fileOf["Role."+name]), reg, reg.Roles[name])
		linkRowRules(el.withFile(fileOf["Role."+name]), reg, reg.Roles[name])
		linkHiddenFields(el.withFile(fileOf["Role."+name]), reg, reg.Roles[name])
	}

	// ---- ПВР: Displaces peer-nom hal qilish (chart ichida, xuddi shu chart) ----
	for _, cname := range sortedKeys(reg.ChartsOfCalculations) {
		chart := reg.ChartsOfCalculations[cname]
		fel := el.withFile(fileOf["ChartOfCalculations."+cname])
		for _, tname := range sortedKeys(chart.Types) {
			t := chart.Types[tname]
			t.displaces = t.displaces[:0]
			for i, dname := range t.Displaces {
				d, ok := chart.Types[dname]
				if !ok {
					fel.addf(fmt.Sprintf("types[%s].displaces[%d]", tname, i),
						"ChartOfCalculations.%s: %s uchun CalculationType.%s topilmadi", cname, tname, dname)
					continue
				}
				t.displaces = append(t.displaces, d)
			}
		}
		names := append([]string(nil), sortedKeys(chart.Types)...)
		chart.order = names

		// Displaces grafida sikl bor-yo'qligini tekshiramiz (§9, oldin
		// "hozircha YO'Q" deb qayd etilgan edi — calculations.go'ga qarang).
		// Bu — daraxt emas, umumiy yo'naltirilgan graf (bitta tur bir nechta
		// turni siqib chiqarishi mumkin), shuning uchun ChartOfAccounts'dagi
		// bitta-ota kabi emas, klassik 3-holatli (oq/kul/qora) DFS ishlatiladi.
		// Sikl business ma'noda ma'nosiz: A B'ni siqib chiqarsa-yu, B ham
		// (to'g'ridan-to'g'ri yoki bilvosita) A'ni siqib chiqarsa, ustuvorlik
		// aniqlanmaydi.
		type visitState uint8
		const (
			unvisited visitState = iota
			visiting
			done
		)
		status := make(map[*CalculationTypeDef]visitState, len(chart.Types))
		var walk func(t *CalculationTypeDef)
		walk = func(t *CalculationTypeDef) {
			if status[t] != unvisited {
				return
			}
			status[t] = visiting
			for _, d := range t.displaces {
				if status[d] == visiting {
					fel.addf(fmt.Sprintf("types[%s].displaces", t.Name),
						"ChartOfCalculations.%s: %s -> %s siqib chiqarish grafida sikl bor", cname, t.Name, d.Name)
					continue
				}
				walk(d)
			}
			status[t] = done
		}
		for _, tname := range sortedKeys(chart.Types) {
			walk(chart.Types[tname])
		}
	}

	// ---- CalculationRegister: chart + Resources/Attributes ref'lari ----
	for _, name := range sortedKeys(reg.CalculationRegisters) {
		r := reg.CalculationRegisters[name]
		fel := el.withFile(fileOf["CalculationRegister."+name])
		if r.ChartName != "" {
			chart, ok := reg.ChartsOfCalculations[r.ChartName]
			if !ok {
				fel.addf("chart", "CalculationRegister.%s: ChartOfCalculations.%s topilmadi", name, r.ChartName)
			} else {
				r.chart = chart
			}
		}
		resolveGroup(fel, "CalculationRegister."+name, "resources", r.Resources)
		resolveGroup(fel, "CalculationRegister."+name, "attributes", r.Attributes)
	}

	for _, name := range sortedKeys(reg.Tasks) {
		t := reg.Tasks[name]
		fel := el.withFile(fileOf["Task."+name])
		resolveGroup(fel, "Task."+name, "header", t.HeaderFields)
	}

	for _, r := range reg.Registers {
		r.recorders = map[string]*DocumentDef{}
	}
	for _, name := range sortedKeys(reg.Documents) {
		d := reg.Documents[name]
		fel := el.withFile(fileOf["Document."+name])
		resolveGroup(fel, "Document."+name, "header", d.HeaderFields)
		for _, sec := range d.TabularOrder {
			resolveGroup(fel, "Document."+name, "tabular_sections."+sec, d.TabularSections[sec])
		}
		d.postRegs = d.postRegs[:0]
		for i, rn := range d.PostRegisters {
			r, ok := reg.Registers[rn]
			if !ok {
				fel.addf(fmt.Sprintf("post_registers[%d]", i),
					"Document.%s: Register.%s topilmadi", name, rn)
				continue
			}
			d.postRegs = append(d.postRegs, r)
			r.recorders[name] = d
		}
		if w := d.writesOrdered(); w != "" && d.Sequence != nil && !*d.Sequence {
			fel.addf("sequence", "Document.%s: sequence: false bölmaydi - hujjat tartibga bog'liq Register.%s ga yozadi", name, w)
		}
		d.postLedgers = d.postLedgers[:0]
		for i, ln := range d.PostLedgers {
			ar, ok := reg.AccountingRegisters[ln]
			if !ok {
				fel.addf(fmt.Sprintf("post_ledgers[%d]", i),
					"Document.%s: AccountingRegister.%s topilmadi", name, ln)
				continue
			}
			d.postLedgers = append(d.postLedgers, ar)
		}
		d.postInfoRegs = d.postInfoRegs[:0]
		for i, in := range d.PostInfoRegisters {
			ir, ok := reg.InformationRegisters[in]
			if !ok {
				fel.addf(fmt.Sprintf("post_info_registers[%d]", i),
					"Document.%s: InformationRegister.%s topilmadi", name, in)
				continue
			}
			if !ir.Recorder {
				fel.addf(fmt.Sprintf("post_info_registers[%d]", i),
					"Document.%s: InformationRegister.%s hujjatga bo'ysunmaydi — uning YAML'iga `recorder: true` qo'shing (mustaqil registrga faqat API orqali yoziladi)", name, in)
				continue
			}
			d.postInfoRegs = append(d.postInfoRegs, ir)
		}
		d.postCalcRegs = d.postCalcRegs[:0]
		for i, cn := range d.PostCalcRegisters {
			cr, ok := reg.CalculationRegisters[cn]
			if !ok {
				fel.addf(fmt.Sprintf("post_calc_registers[%d]", i),
					"Document.%s: CalculationRegister.%s topilmadi", name, cn)
				continue
			}
			d.postCalcRegs = append(d.postCalcRegs, cr)
		}
		for i := range d.BasedOn {
			bo := &d.BasedOn[i]
			if bo.OneC != nil {
				linkOneCBasedOn(fel, reg, d, i, bo.OneC)
				continue
			}
			if bo.SourceName == "" {
				continue // bo'sh source — Parse bosqichida allaqachon xato qayd etilgan
			}
			src, ok := reg.Documents[bo.SourceName]
			if !ok {
				fel.addf(fmt.Sprintf("based_on[%d].source", i),
					"Document.%s: manba sifatida ko'rsatilgan Document.%s topilmadi", name, bo.SourceName)
				continue
			}
			bo.source = src
		}
	}

	linkAccounting(el, reg, fileOf, resolveGroup)
	linkPicks(el, reg, fileOf) // tabel ustunlari va registr o'lchovlari hal qilingandan keyin
	linkPrintForms(el, reg, fileOf)
	linkHTMLTemplates(el, reg, fileOf)
}

// linkAccounting — Buxgalteriya yadrosining havolalarini hal qiladi:
// SubcontoType.allowed_refs -> pointer, Account.parent -> pointer (+ ierarxiya
// va sikl tekshiruvi), Account.required_subconto -> SubcontoTypeDef,
// AccountingRegister.chart -> ChartOfAccountsDef.
func linkAccounting(el errorList, reg *SchemaRegistry, fileOf map[string]string, resolveGroup func(errorList, string, string, []FieldDef)) {
	// ---- SubcontoType.allowed_refs ----
	for _, name := range sortedKeys(reg.SubcontoTypes) {
		st := reg.SubcontoTypes[name]
		fel := el.withFile(fileOf["SubcontoType."+name])
		st.allowedTargets = st.allowedTargets[:0]
		for i, raw := range st.AllowedRefs {
			target, errMsg := resolveRef(reg, raw)
			if errMsg != "" {
				fel.addf(fmt.Sprintf("allowed_refs[%d]", i), "SubcontoType.%s: %s", name, errMsg)
				continue
			}
			st.allowedTargets = append(st.allowedTargets, target)
		}
	}

	// ---- ChartOfAccounts: parent, ierarxiya/sikl, required_subconto ----
	for _, cname := range sortedKeys(reg.ChartsOfAccounts) {
		chart := reg.ChartsOfAccounts[cname]
		fel := el.withFile(fileOf["ChartOfAccounts."+cname])

		for _, aname := range sortedKeys(chart.Accounts) {
			a := chart.Accounts[aname]
			if a.ParentName == "" {
				continue
			}
			parent, ok := chart.Accounts[a.ParentName]
			if !ok {
				fel.addf(fmt.Sprintf("accounts[%s].parent", aname),
					"ChartOfAccounts.%s: %s uchun ota hisob %q topilmadi", cname, aname, a.ParentName)
				continue
			}
			if parent == a {
				fel.addf(fmt.Sprintf("accounts[%s].parent", aname),
					"ChartOfAccounts.%s: %s o'zini o'ziga ota qilib bo'lmaydi", cname, aname)
				continue
			}
			if !parent.IsGroup {
				fel.addf(fmt.Sprintf("accounts[%s].parent", aname),
					"ChartOfAccounts.%s: %s ota sifatida %s'ni ko'rsatgan, lekin %s guruh emas (is_group: true bo'lishi kerak)",
					cname, aname, a.ParentName, a.ParentName)
			}
			a.parent = parent
			parent.children = append(parent.children, a)
		}

		// Ierarxiyada sikl bor-yo'qligini bir marta, deterministik tartibda
		// tekshiramiz (har qirrani bittadan ko'rib chiqamiz — O(N)).
		type visitState uint8
		const (
			unvisited visitState = iota
			visiting
			done
		)
		status := make(map[*AccountDef]visitState, len(chart.Accounts))
		var walk func(a *AccountDef)
		walk = func(a *AccountDef) {
			if status[a] != unvisited {
				return
			}
			status[a] = visiting
			if p := a.parent; p != nil {
				if status[p] == visiting {
					fel.addf(fmt.Sprintf("accounts[%s].parent", a.Name),
						"ChartOfAccounts.%s: %s -> %s ierarxiyasida sikl bor", cname, a.Name, p.Name)
				} else {
					walk(p)
				}
				// Belgi butun şoxda bir xil: aks holda guruh jamida balans va balansdan taşqari summa aralaşadi. Ota yuqorida
				// allaqaçon hal qilingan, yozilmagan belgi undan olinadi.
				if a.offBalance != nil && *a.offBalance != p.OffBalance {
					fel.addf(fmt.Sprintf("accounts[%s].off_balance", a.Name),
						"ChartOfAccounts.%s: %s uchun off_balance: %t, ota hisobi %s da esa %t - belgi butun guruhda bir xil bölişi kerak (uni guruhning özida yozing)",
						cname, a.Name, *a.offBalance, p.Name, p.OffBalance)
				}
				a.OffBalance = p.OffBalance
			}
			status[a] = done
		}
		for _, aname := range sortedKeys(chart.Accounts) {
			walk(chart.Accounts[aname])
		}

		for _, aname := range sortedKeys(chart.Accounts) {
			a := chart.Accounts[aname]
			a.requiredSubconto = a.requiredSubconto[:0]
			for i, sname := range a.RequiredSubconto {
				st, ok := reg.SubcontoTypes[sname]
				if !ok {
					fel.addf(fmt.Sprintf("accounts[%s].required_subconto[%d]", aname, i),
						"ChartOfAccounts.%s: %s uchun SubcontoType.%s topilmadi", cname, aname, sname)
					continue
				}
				a.requiredSubconto = append(a.requiredSubconto, st)
			}
		}

		names := append([]string(nil), sortedKeys(chart.Accounts)...)
		sort.SliceStable(names, func(i, j int) bool {
			ai, aj := chart.Accounts[names[i]], chart.Accounts[names[j]]
			if ai.Code != aj.Code {
				return ai.Code < aj.Code
			}
			return names[i] < names[j]
		})
		chart.order = names
	}

	// ---- AccountingRegister.chart, Resources/Attributes ref'lari ----
	for _, name := range sortedKeys(reg.AccountingRegisters) {
		r := reg.AccountingRegisters[name]
		fel := el.withFile(fileOf["AccountingRegister."+name])

		if r.ChartName != "" {
			chart, ok := reg.ChartsOfAccounts[r.ChartName]
			if !ok {
				fel.addf("chart", "AccountingRegister.%s: ChartOfAccounts.%s topilmadi", name, r.ChartName)
			} else {
				r.chart = chart
			}
		}
		resolveGroup(fel, "AccountingRegister."+name, "resources", r.Resources)
		resolveGroup(fel, "AccountingRegister."+name, "attributes", r.Attributes)
	}

	// ---- ChartOfAccountsMapping: source_chart/target_chart, entries, to'liq qamrov ----
	for _, name := range sortedKeys(reg.ChartsOfAccountsMappings) {
		m := reg.ChartsOfAccountsMappings[name]
		fel := el.withFile(fileOf["ChartOfAccountsMapping."+name])

		var srcChart, tgtChart *ChartOfAccountsDef
		if m.SourceChartName != "" {
			c, ok := reg.ChartsOfAccounts[m.SourceChartName]
			if !ok {
				fel.addf("source_chart", "ChartOfAccountsMapping.%s: ChartOfAccounts.%s topilmadi", name, m.SourceChartName)
			} else {
				srcChart = c
				m.sourceChart = c
			}
		}
		if m.TargetChartName != "" {
			c, ok := reg.ChartsOfAccounts[m.TargetChartName]
			if !ok {
				fel.addf("target_chart", "ChartOfAccountsMapping.%s: ChartOfAccounts.%s topilmadi", name, m.TargetChartName)
			} else {
				tgtChart = c
				m.targetChart = c
			}
		}
		if srcChart == nil || tgtChart == nil {
			continue // manba yoki nishon chart topilmadi — hisob-tekshiruv ma'nosiz
		}

		covered := make(map[string]bool, len(srcChart.Accounts))
		for i := range m.Entries {
			e := &m.Entries[i]
			p := fmt.Sprintf("entries[%d]", i)

			e.sources = e.sources[:0]
			for j, sname := range e.SourceNames {
				a, ok := srcChart.Accounts[sname]
				if !ok {
					fel.addf(fmt.Sprintf("%s.source[%d]", p, j), "ChartOfAccountsMapping.%s: ChartOfAccounts.%s'da hisob %q topilmadi", name, m.SourceChartName, sname)
					continue
				}
				if a.IsGroup {
					fel.addf(fmt.Sprintf("%s.source[%d]", p, j), "ChartOfAccountsMapping.%s: %q — guruh hisob, unga provodka yozilmaydi, tarjima qilib bo'lmaydi", name, sname)
					continue
				}
				e.sources = append(e.sources, a)
				covered[sname] = true
			}

			if e.TargetName != "" {
				a, ok := tgtChart.Accounts[e.TargetName]
				switch {
				case !ok:
					fel.addf(p+".target", "ChartOfAccountsMapping.%s: ChartOfAccounts.%s'da hisob %q topilmadi", name, m.TargetChartName, e.TargetName)
				case a.IsGroup:
					fel.addf(p+".target", "ChartOfAccountsMapping.%s: %q — guruh hisob, unga provodka yozilmaydi, nishon bo'la olmaydi", name, e.TargetName)
				default:
					e.target = a
				}
			}
		}

		// To'liq qamrov: source chart'dagi HAR BIR leaf hisob biror mapping
		// yozuvida ishtirok etishi SHART — aks holda "jimgina tarjima
		// qilinmay qolgan provodka" xavfi runtime'gacha ko'rinmay qolardi.
		for _, aname := range sortedKeys(srcChart.Accounts) {
			a := srcChart.Accounts[aname]
			if a.IsGroup || covered[aname] {
				continue
			}
			fel.addf("entries", "ChartOfAccountsMapping.%s: ChartOfAccounts.%s'dagi leaf hisob %q hech qanday mapping yozuvida yo'q — to'liq qamrov talab qilinadi", name, m.SourceChartName, aname)
		}

		m.bySource = make(map[string]int, len(m.Entries))
		for i, e := range m.Entries {
			for _, a := range e.sources {
				m.bySource[a.Name] = i
			}
		}
	}
}

// resolveRef — "Catalog.Items" ko'rinishidagi havolani obyektga bog'laydi.
func resolveRef(reg *SchemaRegistry, raw string) (any, string) {
	kind, name, ok := strings.Cut(raw, ".")
	if !ok || kind == "" || name == "" {
		return nil, fmt.Sprintf("ref formati noto'g'ri: %q (kutilgani \"Catalog.X\" yoki \"Document.X\")", raw)
	}
	switch kind {
	case "Catalog":
		if c, found := reg.Catalogs[name]; found {
			return c, ""
		}
		return nil, fmt.Sprintf("Catalog.%s topilmadi", name)
	case "Document":
		if name == "*" {
			return "Document.*", ""
		}
		if d, found := reg.Documents[name]; found {
			return d, ""
		}
		return nil, fmt.Sprintf("Document.%s topilmadi", name)
	case "ChartOfCharacteristics":
		if c, found := reg.ChartsOfCharacteristics[name]; found {
			return c, ""
		}
		return nil, fmt.Sprintf("ChartOfCharacteristics.%s topilmadi", name)
	case "ChartOfAccounts":
		// 2026-09-18 (hisoblar rejasi 1C modeli): hujjatda "hisob" maydoni —
		// buxgalter formada hisobni tanlaydi (oldindan belgilangan yoki
		// dasturda qo'shilgan), skript uni `debit: header.account` deb yozadi.
		if c, found := reg.ChartsOfAccounts[name]; found {
			return c, ""
		}
		return nil, fmt.Sprintf("ChartOfAccounts.%s topilmadi", name)
	default:
		return nil, fmt.Sprintf("ref turi noma'lum: %q (Catalog | Document | ChartOfCharacteristics | ChartOfAccounts)", kind)
	}
}

// ---------------------------------------------------------------------------
// Finalize
// ---------------------------------------------------------------------------

func finalize(reg *SchemaRegistry) {
	for _, c := range reg.Catalogs {
		c.attrMap = indexFields(c.Attributes)
	}
	for _, r := range reg.Registers {
		r.dimMap = indexFields(r.Dimensions)
		r.resMap = indexFields(r.Resources)
		r.attrMap = indexFields(r.Attributes)
	}
	for _, r := range reg.InformationRegisters {
		r.dimMap = indexFields(r.Dimensions)
		r.fieldMap = indexFields(r.Fields)
	}
	for _, c := range reg.ChartsOfCharacteristics {
		c.charMap = indexFields(c.Characteristics)
	}
	for _, p := range reg.Processors {
		p.paramMap = indexFields(p.Params)
	}
	for _, r := range reg.CalculationRegisters {
		r.resMap = indexFields(r.Resources)
		r.attrMap = indexFields(r.Attributes)
	}
	for _, t := range reg.Tasks {
		t.headerMap = indexFields(t.HeaderFields)
	}
	for _, d := range reg.Documents {
		d.headerMap = indexFields(d.HeaderFields)
		d.tableMaps = make(map[string]map[string]FieldDef, len(d.TabularSections))
		for sec, fields := range d.TabularSections {
			d.tableMaps[sec] = indexFields(fields)
		}
	}
	for _, r := range reg.AccountingRegisters {
		r.resMap = indexFields(r.Resources)
		r.attrMap = indexFields(r.Attributes)
	}
	buildDependencyGraph(reg)
}

// buildDependencyGraph — Боғланиш дарахти (§6.4). Header va TabularSections
// ichidagi barcha Ref(Document.X) maydonlari Link bosqichida allaqachon
// *DocumentDef pointer'iga hal qilingan (FieldDef.resolved) — bu yerda yangi
// sxema shart emas, faqat mavjud pointer'lar bir marta yig'iladi va har ikki
// yo'nalishda (DependsOn / Dependents) deterministik (nom bo'yicha) tartibda
// saqlanadi. O'z-o'ziga ishora (masalan sторно hujjat o'z turiga Ref bo'lsa)
// ATAYLAB chiqarib tashlanadi — daraxt aylanma bo'lib qolmasin.
func buildDependencyGraph(reg *SchemaRegistry) {
	for _, name := range sortedKeys(reg.Documents) {
		d := reg.Documents[name]
		seen := make(map[*DocumentDef]bool)
		collect := func(fields []FieldDef) {
			for _, f := range fields {
				target, ok := f.RefDocument()
				if !ok || target == d || seen[target] {
					continue
				}
				seen[target] = true
				d.dependsOn = append(d.dependsOn, target)
			}
		}
		collect(d.HeaderFields)
		for _, sec := range d.TabularOrder {
			collect(d.TabularSections[sec])
		}
		sort.Slice(d.dependsOn, func(i, j int) bool { return d.dependsOn[i].Name < d.dependsOn[j].Name })
	}

	for _, name := range sortedKeys(reg.Documents) {
		d := reg.Documents[name]
		for _, target := range d.dependsOn {
			target.dependents = append(target.dependents, d)
		}
	}
	for _, name := range sortedKeys(reg.Documents) {
		d := reg.Documents[name]
		sort.Slice(d.dependents, func(i, j int) bool { return d.dependents[i].Name < d.dependents[j].Name })
	}
}

func indexFields(fields []FieldDef) map[string]FieldDef {
	m := make(map[string]FieldDef, len(fields))
	for _, f := range fields {
		m[f.Name] = f
	}
	return m
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// checkChoiceFilter — Link'da choice_filter shartlarini tekshiradi: nishon Catalog bo'lishi, Field
// nishon rekvizitlarida bo'lishi, EqualsField esa shu maydonlar guruhidagi BOSHQA maydon bo'lishi shart.
func checkChoiceFilter(el errorList, obj, path string, group []FieldDef, idx int) {
	f := group[idx]
	if len(f.ChoiceFilter) == 0 {
		return
	}
	if chart, ok := f.resolved.(*ChartOfAccountsDef); ok {
		// 0.44: hisoblar rejasiga havola - faqat in_hierarchy; hisob nomi yoki kodi, nomga keltiriladi.
		for j, c := range f.ChoiceFilter {
			cp := fmt.Sprintf("%s.choice_filter[%d]", path, j)
			if len(c.InHierarchy) == 0 {
				el.addf(cp, "%s: hisoblar rejasiga havolada choice_filter faqat in_hierarchy bilan (maydon %s)", obj, f.Name)
				continue
			}
			for i, names := range [][]string{c.InHierarchy, c.Except} {
				key := []string{"in_hierarchy", "except"}[i]
				for k, n := range names {
					a, ok := chart.Account(n)
					if !ok {
						a, ok = chart.AccountByCode(n)
					}
					if !ok {
						el.addf(fmt.Sprintf("%s.%s[%d]", cp, key, k), "%s: ChartOfAccounts.%s'da %q hisobi yo'q (nom yoki kod)", obj, chart.Name, n)
						continue
					}
					names[k] = a.Name
				}
			}
		}
		return
	}
	target, ok := f.resolved.(*CatalogDef)
	if !ok {
		el.addf(path+".choice_filter", "%s: choice_filter faqat Catalog yoki ChartOfAccounts havolasi uchun (maydon %s)", obj, f.Name)
		return
	}
	for j, c := range f.ChoiceFilter {
		cp := fmt.Sprintf("%s.choice_filter[%d]", path, j)
		if len(c.InHierarchy) > 0 {
			el.addf(cp+".in_hierarchy", "%s: in_hierarchy faqat hisoblar rejasiga havola uchun (maydon %s)", obj, f.Name)
			continue
		}
		found := false
		for _, a := range target.Attributes {
			if strings.EqualFold(a.Name, c.Field) {
				found = true
				if c.HasValue {
					if msg := choiceValueProblem(a, c.Value); msg != "" {
						el.addf(cp+".value", "%s: maydon %s, Catalog.%s.%s: %s", obj, f.Name, target.Name, a.Name, msg)
					}
				}
				break
			}
		}
		if c.Field != "" && !found {
			el.addf(cp+".field", "%s: Catalog.%s'da %q rekviziti yo'q", obj, target.Name, c.Field)
		}
		if c.EqualsField == "" {
			continue
		}
		sib := false
		for k, g := range group {
			if k != idx && strings.EqualFold(g.Name, c.EqualsField) {
				sib = true
				break
			}
		}
		if !sib {
			el.addf(cp+".equals_field", "%s: equals_field %q — shu obyektning boshqa maydoni bo'lishi kerak", obj, c.EqualsField)
		}
	}
}

// checkDefaultConstants — `default_constant:` (2026-12-01) mavjud konstantaga ishora
// qilishi va turi (havolasi bilan) maydonnikiga teng bo'lishi shart.
func checkDefaultConstants(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	check := func(fel errorList, obj, path string, fields []FieldDef) {
		for i, f := range fields {
			if f.DefaultConstant == "" {
				continue
			}
			c, ok := reg.Constant(f.DefaultConstant)
			p := fmt.Sprintf("%s[%d].default_constant", path, i)
			switch {
			case !ok:
				fel.addf(p, "%s: konstanta %q topilmadi", obj, f.DefaultConstant)
			case c.Field.Type != f.Type || c.Field.RefTarget != f.RefTarget:
				fel.addf(p, "%s.%s: konstanta %q turi mos emas (%s %s / %s %s)", obj, f.Name, f.DefaultConstant, c.Field.Type, c.Field.RefTarget, f.Type, f.RefTarget)
			}
		}
	}
	for _, name := range sortedKeys(reg.Catalogs) {
		check(el.withFile(fileOf["Catalog."+name]), "Catalog."+name, "attributes", reg.Catalogs[name].Attributes)
	}
	for _, name := range sortedKeys(reg.Documents) {
		d := reg.Documents[name]
		fel := el.withFile(fileOf["Document."+name])
		check(fel, "Document."+name, "header", d.HeaderFields)
		for _, sec := range d.TabularOrder {
			check(fel, "Document."+name, "tabular_sections."+sec, d.TabularSections[sec])
		}
	}
}

// RefField — hal qilingan havola maydoni (2026-12-01; so'rov hisoboti ustunlari uchun:
// query paketi FieldDef.resolved'ni o'zi o'rnata olmaydi). target: "Catalog.Items" va h.k.
func (reg *SchemaRegistry) RefField(name, target string) (FieldDef, bool) {
	obj, msg := resolveRef(reg, target)
	if msg != "" {
		return FieldDef{}, false
	}
	return FieldDef{Name: name, Type: TypeRef, RefTarget: target, resolved: obj}, true
}

// autoOwnerFilter — B70: bo'ysunuvchi ma'lumotnomaga havola (choice_filter'siz) va shu maydonlar guruhida egasiga
// AYNAN BITTA havola bo'lsa - tanlov avtomatik shu ega bo'yicha (egasi tanlanmagan - ro'yxat bo'sh). Bir nechta
// bo'lsa avtomatik shart qo'yilmaydi (sxema muallifi choice_filter bilan aniq ko'rsatadi).
func autoOwnerFilter(fields []FieldDef, idx int) {
	target, ok := fields[idx].resolved.(*CatalogDef)
	if !ok || target.Owner == "" || len(fields[idx].ChoiceFilter) > 0 {
		return
	}
	src := ""
	for k, g := range fields {
		if k == idx || g.Type != TypeRef || !strings.EqualFold(strings.TrimPrefix(g.RefTarget, "Catalog."), target.Owner) || !strings.HasPrefix(g.RefTarget, "Catalog.") {
			continue
		}
		if src != "" {
			return
		}
		src = g.Name
	}
	if src != "" {
		fields[idx].ChoiceFilter = []ChoiceCondition{{Field: OwnerField, EqualsField: src, Required: true}}
	}
}

// checkDocumentTableNames - hujjat va tabel qismi jadvallari nomi toqnaşmasin. Jadval nomi kiçik harfda
// "document_<hujjat>" va "document_<hujjat>_<bölim>" (storage: safeIdent): `rows` va `Rows` bölimlari yoki
// `Sale_rows` hujjati bilan `Sale` hujjatining `rows` bölimi bitta jadvalga tuşadi. Avval bunday sxema tekşiruvdan
// ötib, dastur işga tuşişda "table document_sale_rows already exists" bilan yiqilar edi (2026-12-27 sinovi).
func checkDocumentTableNames(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	names := make([]string, 0, len(reg.Documents))
	for name := range reg.Documents {
		names = append(names, name)
	}
	sort.Strings(names)
	owner := map[string]string{}
	claim := func(table, what, doc string) {
		table = strings.ToLower(table)
		if prev, taken := owner[table]; taken {
			el.withFile(fileOf["Document."+doc]).addf("tabular_sections", "%s va %s bitta jadvalga tushadi (%s) - birining nomini o'zgartiring", prev, what, table)
			return
		}
		owner[table] = what
	}
	for _, name := range names {
		claim("document_"+name, "Document."+name, name)
	}
	for _, name := range names {
		for _, sec := range reg.Documents[name].TabularOrder {
			claim("document_"+name+"_"+sec, "Document."+name+" bo'limi "+sec, name)
		}
	}
}
