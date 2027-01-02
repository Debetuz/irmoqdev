# SI yordamchi va MCP server (B33, 2026-12-01)

OneBase "ИИ-помощник" va `onebase mcp` namunasi asosida. Ikki mustaqil qism:

1. **Baza ichidagi chat** - buxgalter yoki rahbar o'z ma'lumoti bo'yicha savol beradi ("Omborda qanday qoldiq bor?").
2. **`irmoq mcp`** - konfiguratsiya yozayotgan tashqi SI agent (Claude Code, Cursor va boshqa MCP mijozlari) uchun asboblar.

## 1. Chat

### Yoqish

Standart holda SI **o'chiq**: admin yoqmaguncha hech qanday ma'lumot tashqi xizmatga ketmaydi.
Tizim menyusi -> **ИИ-помощник** (`#/ai`, faqat admin):

| Maydon | Qiymat |
|---|---|
| Protokol | `anthropic` (Claude) yoki `openai` (OpenAI-mos: DeepSeek, OpenAI, lokal Ollama / LM Studio) |
| Xizmat manzili | `anthropic` uchun bo'sh (standart manzil); `openai` uchun majburiy: `https://api.deepseek.com/v1`, `http://localhost:11434/v1` |
| Model | `anthropic` uchun standart `claude-opus-5-5`; `openai` uchun provayder modeli nomi |
| Kalit | bazada saqlanadi, qayta ko'rsatilmaydi; `${env:NOM}` - muhit o'zgaruvchisidan |

"Сохранить и проверить" - qisqa sinov so'rovi (baza ma'lumotisiz). Sozlama `irmoq_settings` jadvalida
(`ai_config`): sxema papkasiga, konfiguratsiya eksportiga va versiyalar tarixiga kirmaydi; zaxira nusxa
(`-backup`) va SQLite -> PostgreSQL ko'chirishda baza bilan birga ketadi.

**Maxfiylik.** Chat yoqilganda savol matni va model so'ragan so'rov natijalari sozlangan provayderga
yuboriladi. Lokal model (Ollama, LM Studio) bilan ma'lumot kompyuterdan chiqmaydi.

### Kim foydalanadi

- Admin - har doim.
- Rol - `permissions: {system: [ai]}` (Konfigurator rol dizaynerida "Чат ИИ-помощника").
- Ochiq rejimda (foydalanuvchilar yaratilmagan) - hamma.

### Model nimani ko'radi

Model bazani **faqat o'qiydi**, yagona yo'l - so'rov tili (`docs/query_language.md`):

| Asbob | Vazifasi |
|---|---|
| `describe_data` | foydalanuvchi o'qiy oladigan manbalar (nomi, sarlavhasi, virtual jadvallari) yoki tanlangan manbalar ustunlari |
| `run_query` | bitta so'rov; eng ko'pi 200 qator, 30 soniya |

Ruxsatlar:

- So'rov tegadigan **har bir manba** (FROM/JOIN, havola bo'ylab o'tish `r.item.title`, ichki so'rovlar)
  foydalanuvchi rollari bo'yicha o'qish ruxsatidan o'tadi (`storage.PlanSources`). So'rov konsolidan farqi
  shu: konsol `query` ruxsati bilan hamma narsani o'qiydi.
- **Qator cheklovi (RLS) yoki yashirin maydoni bor** foydalanuvchiga ma'lumot asboblari umuman berilmaydi
  (so'rov tili ularni aylanib o'tardi): chat ishlaydi, lekin ma'lumot bo'yicha javob bermaydi.
- Yozish yo'li yo'q: model hujjat yarata olmaydi, o'tkaza olmaydi, o'zgartira olmaydi.

Chegaralar: suhbat 40 xabargacha, bitta xabar 8000 belgigacha, bir savolda 8 ta asbob chaqiruvi.
Suhbat tarixi serverda saqlanmaydi (faqat brauzer sahifasida). Har chat so'rovi server jurnaliga yoziladi
(foydalanuvchi, qadamlar soni, tokenlar).

### API

```
GET  /api/v1/ai/settings        admin; kalit qaytarilmaydi (has_key)
PUT  /api/v1/ai/settings        {enabled, protocol, base_url, model, api_key?, clear_key?}
POST /api/v1/ai/settings/test
POST /api/v1/ai/chat            {messages: [{role: user|assistant, text}], lang}
                                -> {text, steps: [{tool, input, summary, error}], usage, truncated, data_access}
```

Xato kodlari: `ai_disabled` (409), `ai_provider` (502: kalit, chegara, tarmoq). `/api/v1/metadata` -> `me.ai`.

### Provayderlar (`internal/llm`)

- `anthropic` - rasmiy Go SDK (`github.com/anthropics/anthropic-sdk-go/v2`). Anthropic'ning o'z manzilida va
  mos modellarda rad etilgan so'rov server tomonda zaxira modelga yo'naltiriladi (`fallbacks: "default"`);
  hisob buni qabul qilmasa - parametrsiz qayta uriniladi.
- `openai` - stdlib HTTP, `POST <base_url>/chat/completions`, function calling.
- `gemini` - stdlib HTTP, `POST <base_url>/v1beta/models/<model>:generateContent`; rasm, PDF va ovoz ilovalari.

**Qayta uriniş** (`retry.go`, 2027-01-02). Server band bölsa (408, 409, 429, 5xx) yoki aloqa uzilsa, `openai` va `gemini` sörovni yana köpi bilan ikki
marta yuboradi: 1 va 2 soniyadan keyin yoki server aytgan vaqtda (`Retry-After`, Gemini'da javob tanasidagi `retryDelay`). Quyidagilarda urinilmaydi,
xato darhol aytiladi: kalit yoki model xato; pul yoki kunlik limit tugagan; server 10 soniyadan uzoq kutişni sörasa; sörov boşlanganiga 30 soniyadan
oşgan bölsa. Takrorlanadigani bitta HTTP sörov: bajarilgan asbob ikkinçi marta çaqirilmaydi. `anthropic` da buni SDK'ning özi qiladi.

## 2. MCP server

```
irmoq mcp -schema <papka> [-overlay <qatlam>] [-db <baza.db>]
```

stdio transporti; jurnal stderr'ga. Faqat o'qiydi; sxema har chaqiruvda diskdan qayta yuklanadi.

| Asbob | Vazifasi |
|---|---|
| `check` | konfiguratsiyani yuklaydi va tekshiradi (har tahrirdan keyin) |
| `describe` | obyektlar ro'yxati yoki bitta manba ustunlari, havolalari, virtual jadvallari |
| `query` | so'rovni sxema bilan tekshiradi; `-db` berilgan bo'lsa bajaradi (200 qatorgacha) |
| `langref` | Tengo skript API ma'lumotnomasi (kontekst bo'yicha) |
| `check_script` | Tengo sintaksisini tekshiradi |

Mijoz sozlamasi (Claude Code, `.mcp.json`):

```json
{
  "mcpServers": {
    "irmoq": { "command": "irmoq", "args": ["mcp", "-schema", "C:/loyiha/configs/savdo", "-db", "C:/loyiha/savdo.db"] }
  }
}
```

## Hali yo'q

- Chat hujjat yoki ma'lumotnoma qoralamasini tayyorlashi (foydalanuvchi tasdig'i bilan) - keyingi qadam.
- Javobni oqim (streaming) bilan ko'rsatish; kunlik token chegarasi; chat auditi alohida jadvalda.
- Tengo skriptida `ai.ask(...)` (OneBase `ЗапросИИ`), hujjatni rasmdan tanish.
- Konfiguratordagi SI yordamchi (B56) - alohida band.
- MCP: yozish asboblari (ataylab yo'q), PostgreSQL bazasida `query`.
