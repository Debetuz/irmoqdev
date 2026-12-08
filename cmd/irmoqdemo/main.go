// Command irmoqdemo — IRMOQ metadata+storage qatlamlarining ishlashini
// ko'rsatuvchi kichik demo dastur.
//
// Nima qiladi:
//  1. Sxemani yuklaydi (ichiga o'rnatilgan namunaviy sxema, yoki -schema
//     flag orqali ko'rsatilgan tashqi papka) va uni to'liq tekshiradi
//     (Parse -> Link -> Finalize, metadata.LoadDir/LoadFS bilan bir xil).
//  2. Shu sxemadan haqiqiy PostgreSQL DDL (CREATE TABLE/INDEX/FK) generatsiya
//     qiladi va faylga yozadi (-out flag, standart: irmoq_ddl.sql).
//  3. Agar -db flag orqali PostgreSQL DSN berilsa: shu DDL'ni haqiqiy bazaga
//     qo'llaydi, kichik demo yozuv (Catalog.Units) qo'shadi va uni qaytarib
//     o'qiydi — StorageEngine'ning haqiqatan ishlashini isbotlaydi.
//
// Bu — IRMOQ'ning "tayyor mahsulot" (server/UI) EMAS, balki ikkita Go
// kutubxonasi (metadata, storage/postgres) qanday ishlashini ko'rsatuvchi
// kichik demo. Batafsil: repozitoriy ildizidagi CLAUDE.md.
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	// So'rov tili: `query:` manbali hisobot (metadata.ReportQueryFields hook'ini
	// init()da o'rnatadi) — usiz bunday sxema yuklanmaydi.
	_ "github.com/Debetuz/irmoqdev/bi" // dataset ko'rsatkiçlarini sxema yuklanişida tekşirish (0.30)
	_ "github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

//go:embed schema
var embeddedSchema embed.FS

func main() {
	schemaDir := flag.String("schema", "", "Tashqi sxema papkasi (ko'rsatilmasa, dasturga o'rnatilgan namunaviy sxema ishlatiladi)")
	dsn := flag.String("db", "", "PostgreSQL DSN (masalan: \"host=localhost user=irmoq password=irmoq dbname=irmoq_demo sslmode=disable\"). Bo'sh bo'lsa, bazaga ulanilmaydi — faqat DDL generatsiya qilinadi.")
	out := flag.String("out", "irmoq_ddl.sql", "Generatsiya qilingan DDL shu faylga yoziladi")
	flag.Parse()

	fmt.Println("=== IRMOQ demo ===")
	fmt.Println()

	if err := run(*schemaDir, *dsn, *out); err != nil {
		fmt.Println()
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		pauseBeforeExit()
		os.Exit(1)
	}

	pauseBeforeExit()
}

func run(schemaDir, dsn, out string) error {
	// ---- 1-qadam: sxemani yuklash ----
	var reg *metadata.SchemaRegistry
	var err error
	if schemaDir != "" {
		fmt.Printf("Sxema yuklanmoqda: %s\n", schemaDir)
		reg, err = metadata.LoadDir(schemaDir)
	} else {
		fmt.Println("Sxema yuklanmoqda: dasturga o'rnatilgan namunaviy sxema (Units/Items/Stock/Sale)")
		sub, subErr := fs.Sub(embeddedSchema, "schema")
		if subErr != nil {
			return fmt.Errorf("o'rnatilgan sxemani ochib bo'lmadi: %w", subErr)
		}
		reg, err = metadata.LoadFS(sub, ".")
	}
	if err != nil {
		return fmt.Errorf("sxema yuklashda xato:\n%w", err)
	}

	fmt.Println()
	fmt.Println("Sxema muvaffaqiyatli yuklandi:")
	fmt.Printf("  Versiya (hash): %s\n", reg.Version)
	fmt.Printf("  Catalogs:              %d\n", len(reg.Catalogs))
	fmt.Printf("  Registers:             %d\n", len(reg.Registers))
	fmt.Printf("  InformationRegisters:  %d\n", len(reg.InformationRegisters))
	fmt.Printf("  Documents:             %d\n", len(reg.Documents))
	fmt.Printf("  Tasks:                 %d\n", len(reg.Tasks))
	fmt.Printf("  ChartsOfCalculations:  %d\n", len(reg.ChartsOfCalculations))
	fmt.Printf("  ChartsOfAccounts:      %d\n", len(reg.ChartsOfAccounts))

	// ---- 2-qadam: DDL generatsiya ----
	ddl, err := postgres.GenerateDDL(reg)
	if err != nil {
		return fmt.Errorf("DDL generatsiyasida xato: %w", err)
	}
	stmts := ddl.Statements()

	sqlText := strings.Join(stmts, "\n\n") + "\n"
	if err := os.WriteFile(out, []byte(sqlText), 0o644); err != nil {
		return fmt.Errorf("DDL faylga yozilmadi: %w", err)
	}
	fmt.Println()
	fmt.Printf("DDL generatsiya qilindi: %d ta SQL operator -> %s\n", len(stmts), out)

	// ---- 3-qadam (ixtiyoriy): haqiqiy bazaga ulanish va demo yozuv ----
	if dsn == "" {
		fmt.Println()
		fmt.Println("(-db flag berilmagan — haqiqiy bazaga ulanilmadi. Sinash uchun:")
		fmt.Println(`   irmoqdemo.exe -db "host=localhost user=irmoq password=irmoq dbname=irmoq_demo sslmode=disable"`)
		fmt.Println(")")
		return nil
	}

	fmt.Println()
	fmt.Println("Bazaga ulanilmoqda...")
	eng, err := postgres.Open(dsn)
	if err != nil {
		return fmt.Errorf("bazaga ulanib bo'lmadi: %w", err)
	}
	defer eng.Close()

	ctx := context.Background()
	fmt.Printf("DDL bazaga qo'llanmoqda (%d operator)...\n", len(stmts))
	if err := postgres.ApplyDDL(ctx, eng.DB(), stmts); err != nil {
		return fmt.Errorf("DDL qo'llashda xato: %w", err)
	}
	eng.ConfigureTotals(reg)

	// Hisoblar rejasi (ChartOfAccounts) — SXEMANING O'ZI (YAML orqali e'lon
	// qilinadi), shuning uchun oddiy foydalanuvchi ma'lumotidan farqli,
	// DDL bilan bir vaqtda, IDEMPOTENT "seed" qilinadi (qarang:
	// storage/postgres/seed.go). Agar sxemada birorta ham chart_of_accounts
	// bo'lmasa — bu chaqiruv hech narsa qilmaydi (pay-as-you-go).
	if len(reg.ChartsOfAccounts) > 0 {
		fmt.Printf("Hisoblar rejasi (ChartOfAccounts) seed qilinmoqda (%d ta)...\n", len(reg.ChartsOfAccounts))
		if err := postgres.SeedAllChartsOfAccounts(ctx, eng.DB(), reg); err != nil {
			return fmt.Errorf("ChartOfAccounts seed qilishda xato: %w", err)
		}
	}

	unitID := newUUID()
	fmt.Printf("Demo yozuv qo'shilmoqda: Catalog.Units, id=%s, title=\"dona\"\n", unitID)
	if err := eng.Insert(ctx, storage.Record{
		Table:  postgres.CatalogTable("Units"),
		ID:     unitID,
		Fields: map[string]any{"title": "dona"},
	}); err != nil {
		return fmt.Errorf("Insert xatosi: %w", err)
	}

	recs, err := eng.Find(ctx, storage.Query{
		Table: postgres.CatalogTable("Units"),
		Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: unitID}},
	})
	if err != nil {
		return fmt.Errorf("Find xatosi: %w", err)
	}
	if len(recs) != 1 {
		return fmt.Errorf("kutilmagan natija: %d ta yozuv topildi, kutilgani 1", len(recs))
	}
	fmt.Printf("Qaytarib o'qildi: %+v\n", recs[0].Fields)
	fmt.Println()
	fmt.Println("Muvaffaqiyatli: metadata -> DDL -> haqiqiy PostgreSQL -> Insert -> Find, hammasi ishladi.")
	return nil
}

// newUUID — tashqi bog'liqliksiz, faqat demo uchun (v4 formatga o'xshash).
func newUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// pauseBeforeExit — Windows'da .exe'ni ikki marta bosib ishga tushirganda
// konsol darchasi natijalarni ko'rsatmasdan yopilib ketmasligi uchun.
func pauseBeforeExit() {
	fmt.Println()
	fmt.Print("Chiqish uchun Enter tugmasini bosing...")
	bufio.NewReader(os.Stdin).ReadString('\n')
}
