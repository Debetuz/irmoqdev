# IRMOQ - loyiha xotirasi (CLAUDE.md)

> **Asked to BUILD A PROGRAM (accounting, trade, cash, warehouse...) on IRMOQ, not to change the platform?**
> Stop here and follow [`docs/BUILD_APP.md`](docs/BUILD_APP.md) only. No Go, no C/C++ compiler, no `go build`:
> `new-app.cmd <Name>` creates and builds the program (~50 MB .exe), `build-app.cmd <Name>` rebuilds it.

Bu fayl har sessiyada töliq yuklanadi, şuning uçun QISQA turadi (çegara - 200 qator, `version/docs_test.go`).

| Nima kerak | Qayerda |
|---|---|
| Buzilmaydigan qoidalar (raqamlangan) | `AGENTS.md` - platforma kodiga tegişdan OLDIN öqing |
| Nima uçun şunday qaror qilingan | `docs/qarorlar_tarixi.md` - faqat kerakli bölimni öqing (`grep -n '^## '`) |
| Mexanizm bormi, kodi va testi qayerda | `docs/PATTERNS.md` |
| Versiyalarda nima özgargan | `CHANGELOG.md` |
| Qolgan işlar | `docs/irmoq_improvement_plan.md` (`[ ]` bandlar) |
| Paket tafsilotlari | `<paket>/README.md`, `<paket>/doc.go` |

Kod va hujjatlardagi "CLAUDE.md, «bölim nomi»" havolalari `docs/qarorlar_tarixi.md` dagi şu nomli bölimni bildiradi.

## Loyiha nima

IRMOQ - Go + Tengo + PostgreSQL/SQLite biznes platformasi: 1C:Enterprise mantig'i (metadata, registrlar, ötkaziş,
hujjat aylanişi) YAML sxema va Tengo skriptda eʼlon qilinadi, natija - bitta `.exe` yoki server. Dasturçi
bölmagan mutaxassis SI yordamida öz dasturini yasay olişi - asosiy maqsad.

```
YAML sxema -> metadata/ ("nima") -> storage/ {postgres, sqlite} ("qanday")
              businesslogic/ (Tengo) + posting/ + document/ -> api/ (HTTP + örnatilgan UI) -> standalone/, cmd/irmoq
```

Yuqori qatlam SQL/dialektni bilmaydi: bog'laniş faqat `storage.Record`/`Query` va neytral xatolar
(`storage.ErrDuplicate`, `ErrNotFound`, `ErrStaleState`, ...) orqali.

## Muzlatilgan qarorlar (qayta söralmaydi, loyiha egasisiz özgartirilmaydi)

1. Mamlakat yoki soha qoidasi Go'da qotirilmaydi - YAML va Tengo'da (AGENTS 3).
2. Pul va miqdorda float yöq - JSON'da ham decimal MATN (AGENTS 1).
3. Skript tili - Tengo, inglizça sintaksis; öz skript tili va TypeScript yöq (AGENTS 4). Sörov tili - alohida, `query/`.
4. Yadro CGO'siz; CGO faqat `-tags webview` oynasida (AGENTS 2).
5. UI - vanilla JS + `go:embed`; Node, npm, freymvork, taşqi JS kutubxona yöq. Monaco - faqat Konfiguratorda.
6. Registrlar Append-Only: UPDATE yöq, DELETE faqat ötkazişni bekor qilişda `recorder_id` böyiça (AGENTS 8).
7. Işlatilmagan `kind:` uçun jadval ham, xarajat ham yöq (pay-as-you-go).
8. Sxema yuklaş: Parse -> Link -> Finalize; xato - işga tuşişda, işlayotganda emas.
9. Mijoz bazasi va konfiguratsiyasi yangi platformada oçilişi şart: format qadami, sxema tili faqat kengayadi
   (AGENTS 18, 19). Hali mijoz yöq: eski Savdo bazalari qöllanmaydi, birinçi mijoz çiqsa qayta köriladi (2026-12-25).
10. Asosiy namuna - Go'dagi OneBase, ikkinçisi - 1C.

**Yangi `kind:` qöşişdan oldin:** (a) mavjud `kind` içida bölim yoki maydon bölib sig'maydimi? (b) yangi Go tipi
şartmi yoki `FieldDef`/`parseFields` yetadimi? (c) uni işlatmagan foydalanuvçiga xarajati nolmi? (d) README'da
qaysi qatlamga tuşadi: asosiy (catalog, document, register, chart_of_accounts, accounting_register) yoki
kengaytma? Yönaliş tarixda hal qilinmagan bölsa - taxmin qilinmaydi, loyiha egasidan söraladi.

**Boşlanmaydi (alohida qarorsiz):** WebAssembly, vizual dasturlaş, tarixni qisqartiriş (свёртка), taşqi baza (FDW),
litsenziya kaliti, bulut varianti, NSFO.

## Iş tartibi

- **Har sessiya öz worktree va şoxçasida işlaydi** (AGENTS.md, "One session, one worktree"):
  `powershell -File scripts\new-worktree.ps1 <nom>`. Asosiy papkada (`main`) kod özgartirilmaydi - u yerda
  boşqa sessiyaning commit qilinmagan işi bölişi mumkin. Begona faylni commit, stash, qaytariş - taqiq.
- **Papkalar köpaymasin (2026-12-27, bitta kompyuterda 18 ta papka yiğilib qolgan edi):**
  - bitta iş - bitta sessiya - bitta papka. Kod yozadigan ikki sessiya bitta papkada işlamaydi; faqat öqiydigan
    sessiya (savol-javob, tahlil) boşqasi bilan bir papkada işlaşi mumkin;
  - bir vaqtda kod yozadigan sessiya 2-3 tadan oşmasin, har biriga boşqa qism berilsin. Boşlaşdan oldin
    `git worktree list` ni qarang: şu iş boşqa papkada ketayotgan bölsa, yangisini oçmang, loyiha egasiga ayting;
  - main'ga va relizga faqat bitta sessiya (navbatçi) tegadi, qolganlari öz şoxçasiga commit qilib, unga "tayyor" deb xeşini beradi.
    Navbatçi işlarni `yigma-<versiya>` ga yiğadi: `check.sh full`, push, GitHub CI yaşil, keyin main'ga (`--ff-only`) va teg;
  - şoxça main'ga kirgaç, papka yopiladi: loyiha egasidan sörab, `git worktree remove <papka>` (`--force` siz, Explorer'dan
    emas). Oldin `git status --ignored` ni qarang: git kuzatmaydigan fayllar (`apps/`, `dist/`, baza) ham öçadi. Şoxça qoladi.
- Reja bandini boşlaşdan oldin band qiling: `bash scripts/band.sh take O81`; yangi band raqami - `band.sh new "<matn>"`
  (raqamni özingiz tanlamang: boşqa papkadagi hali qöşilmagan band bilan töqnaşadi).
- Commit, push, reliz - faqat loyiha egasi söraganda. Muallif `IRMOQ Dev`, SI belgisi (Co-Authored-By) yöq.
- Şaxs ismi yozilmaydi: kod, izoh, hujjat, commit va sessiyalararo xabarda "loyiha egasi" deyiladi, qaror esa
  "loyiha qarori" va sanasi bilan belgilanadi.
- Çat - özbek KIRILL yozuvida. Hujjat, commit, CHANGELOG, yangi izohlar - yangi lotin (ş ç ö ğ ʼ).
- Bitta özgariş - bitta commit; xato avval yiqiladigan test bilan körsatiladi, keyin tuzatiladi.
- "Matn sifatida töğri" - "işlaydi" degani emas: skript, DDL, `.exe` va UI haqiqatan işga tuşirib tekşiriladi.
- UI özgarsa: `IRMOQ_UITEST=1 go test ./internal/uitest` va brauzerda köriş; matn - 4 katalogda (`api/ui/i18n`).

Tekşiruv (har commitdan oldin):

```
bash scripts/check.sh quick   # iş davomida: yig'iş, vet, gofmt, özgargan testlar
bash scripts/check.sh full    # commitdan oldin: hamma test, brauzer, PostgreSQL (özi oçadi va yopadi)
```

Xatolar va har qismga bir qator yakun çiqadi. Çiqiş kodi 3 - yuk ostida yiqilib, yolg'iz ötgan test bor: hisobotda ayting; 4 - PostgreSQL topilmadi, uning
testlari yurmadi: commit va reliz uçun yetarli emas. Qölda yuritsangiz va `IRMOQ_TEST_DATABASE_URL` bölmasa, PostgreSQL testlari
ötkazib yuboriladi (SKIP) - buni ham ayting.

## Yangi qarorni qayerga yoziş

- Tarix va "nega" -> `docs/qarorlar_tarixi.md` OXIRIGA, `## <mavzu> (YYYY-AA-KK)`.
- Hamma bajarişi şart bölgan qoida -> `AGENTS.md` (raqamlangan, inglizça).
- Bu faylga - faqat yuqoridagi röyxatlar özgarsa.
