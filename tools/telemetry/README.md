# IRMOQ telemetriya serveri (Cloudflare Worker + D1)

`irmoq.exe` yuboradigan anonim xabarlarni qabul qiladi va ommaviy statistika sahifasini beradi.
Nima yuborilişi: [docs/TELEMETRY.md](../../docs/TELEMETRY.md).

| Yöl | Vazifa |
|---|---|
| `POST /v1/event` | xabar (JSON, 2 KB gaça), javob 204; notoğri maydon - 400 |
| `GET /v1/stats` | jamlanma JSON |
| `GET /` | statistika sahifasi: jami, "boşqalar", egasining kompyuterlari (`tag: owner`); SI / qöl bilan; sohalar, versiyalar, OT, davlatlar, GitHub yuklab olişlari |

## Örnatiş (bir marta)

```bat
cd tools\telemetry
npx wrangler login
npx wrangler d1 create irmoq-telemetry          :: chiqqan database_id ni wrangler.toml ga yozing
npx wrangler d1 execute irmoq-telemetry --remote --file schema.sql
npx wrangler deploy
```

Manzil özgarsa `internal/telemetry/telemetry.go` dagi `DefaultURL` ni yangilang.

Ixtiyoriy: `npx wrangler secret put GITHUB_TOKEN` (faqat oçiq repozitoriyni öqiş huquqi) - server GitHub yuklab
olişlarini özi olsin. Tokensiz GitHub Cloudflare'ning umumiy IP manzillariga 403 qaytaradi; unda sahifa sonni
brauzerning özidan oladi.

## Mahalliy sinov

```bat
npx wrangler d1 execute irmoq-telemetry --local --file schema.sql
npx wrangler dev --local
set IRMOQ_TELEMETRY_URL=http://127.0.0.1:8787/v1/event
irmoq check -schema configs\savdo
```

## Maʼlumotni körish yoki tozalaş

```bat
npx wrangler d1 execute irmoq-telemetry --remote --command "SELECT event, COUNT(*) FROM events GROUP BY 1"
```

IP manzil saqlanmaydi (jadvalda bunday ustun yöq).
