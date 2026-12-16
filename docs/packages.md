# Konfiguratsiya paketlari (IRMOQ 0.39)

Paket - qayta işlatiladigan konfiguratsiya qismi: YAML obyektlari, Tengo modullari, yordam. Masalan
`packages/fiscal` (fiskal provayder adapterlari) va `packages/kassa` (tayyor kassa). Oddiy IRMOQ dasturiga
paket kerak emas: dastur = yadro + bitta konfiguratsiya papkasi. Paket faqat tayyor qismni olmoqçi
bo'lganda ulanadi.

## Ulaş

```yaml
# app.yaml
kind: app
packages: [kassa]
```

`requires` dagi boğliq paketlar (kassa -> fiscal) özi ulanadi. `irmoq check` ulangan paketlarni körsatadi:

```
OK: sxema 144c24445371 (...)
  paket fiscal 1.0.0 (E:\IRMOQ\Configurator\packages\fiscal)
  paket kassa 1.0.0 (E:\IRMOQ\Configurator\packages\kassa)
```

## Qanday işlaydi

Yuklaşda paket papkalari dasturning ostiga qatlam bo'lib qöyiladi (B40 qatlamlari): eng pastda paketlar
(boğliqlik tartibida), ustida dastur. Natija - bitta sxema.

- Paket fayllari **nusxa bo'lib köçmaydi**. Paket yangilansa, uni işlatadigan har dastur yangisini oladi.
- Dasturda paketdagi bilan bir xil yöldagi fayl bo'lsa, **dastur fayli ustun** - paketning bitta faylini
  şunday almaştirasiz (masalan `modules/kassa_app.tengo`).
- `irmoq pack` paket fayllarini dastur ichiga yiğadi: tayyor `.exe` ga paket papkasi kerak emas.
- Konfiguratorda dastur papkasi tahrirlanadi; paket fayllari faqat öqiladi.

## Paket qayerdan topiladi

Birinçi topilgani olinadi:

1. `IRMOQ_PACKAGES` muhit özgaruvçisi (papkalar röyxati, Windows'da `;` bilan);
2. dastur papkasidan yuqoriga qarab har `<papka>/packages/<nom>` (repozitoriyda `configs/savdo` ->
   `packages/kassa`; örnatilgan IRMOQ'da `E:\IRMOQ\Configurator\apps\X` -> `E:\IRMOQ\Configurator\packages`);
3. `irmoq.exe` yonidagi `packages/<nom>` (reliz zip'ida bor).

## Paket yozish

```
packages/<nom>/
  package.yaml          # manifest (sxema obyekti emas)
  catalogs/ documents/ registers/ modules/ subsystems/ roles/ help/ ...
  README.md
```

```yaml
kind: package
name: kassa                 # papka nomi bilan bir xil; kiçik lotin harflari, raqam, _
version: 1.0.0
min_platform: "0.39"        # ixtiyoriy
requires: [fiscal]          # ixtiyoriy
description: ...
contract:                   # ixtiyoriy: dasturdan nima kutiladi
  catalogs: {Items: [title, ikpu], Warehouses: []}
  information_registers: {Prices: [price]}
  modules: [kassa_hooks]
```

**Şartnoma** (`contract`) yuklaşdan oldin tekşiriladi va aniq xabar beradi:
`kassa paketi Catalog.Items da "ikpu" maydonini kutadi (şartnoma)` - umumiy "Catalog.Items topilmadi"
o'rniga. Halqa (`a -> b -> a`), topilmagan paket va eski platforma ham aniq xato.

Qoidalar:

- Paket modullari global'larni körmaydi: `query`, `decimal`, `constants` funksiyaga argument bo'lib beriladi
  (Savdo `pricing.tengo` namunasi).
- Dasturga boğliq joylar - alohida modulda, standart qiymat bilan; dastur uni almaştiradi
  (packages/kassa `kassa_app.tengo`).
- Dastur registrlariga yoziş - paket hujjatini `document_extension` bilan kengaytiriş (paket ular haqida
  bilmaydi).
- Obyekt nomlari dasturnikiga to'qnaşmasin: to'qnaşsa sxema xatosi.

Namunalar: `packages/fiscal`, `packages/kassa`, `packages/period_close` (oyni yopiş, 0.44), eng kiçik dasturlar
`examples/kassa-mini` va `examples/period-close-mini`.
