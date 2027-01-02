# IRMOQ Linux'da: VPS, mini-PK, Raspberry Pi, Android (Termux)

IRMOQ 0.38 dan har relizda Linux uçun bitta fayl bor: `irmoq-linux-amd64` (oddiy server, kompyuter) va
`irmoq-linux-arm64` (Raspberry Pi 4/5, ARM server, Android telefon). C kompilyator va boşqa kutubxona kerak emas.
Linux'da nativ oyna yo'q: dastur brauzer orqali işlatiladi.

## Örnatiş

```sh
curl -fsSL https://raw.githubusercontent.com/Debetuz/irmoqdev/main/scripts/install-linux.sh | sh
```

Skript protsessorni aniqlaydi, oxirgi relizni `~/.local/bin/irmoq` ga (Termux'da `$PREFIX/bin/irmoq`) yuklaydi.
Aniq versiya: `IRMOQ_VERSION=0.38.0`, boşqa papka: `IRMOQ_DIR=/opt/irmoq`.

## Tayyor dasturni Linux uçun yiğiş

Konfiguratsiya Windows'da yiğiladi, asos sifatida Linux fayli beriladi:

```bat
irmoq pack -schema apps\UyMulk\config -base irmoq-linux-arm64 -out UyMulk-linux
```

Natija (`UyMulk-linux`) Linux'ga köçiriladi:

```sh
chmod +x UyMulk-linux
./UyMulk-linux -addr 127.0.0.1:8080
```

Baza fayli dastur yonida yaratiladi (`UyMulk-linux.db`). Zaxira, yangilaş va boşqa bayroqlar Windows'dagidek.

## Muhim: internetga oçişdan oldin foydalanuvçi yarating

Foydalanuvçilar yaratilmagan baza (oçiq rejim) faqat şu kompyuterning özidan (`127.0.0.1`) oçiladi. Tarmoqdan,
tunnel (Cloudflare Tunnel, ngrok) yoki proksi (nginx) orqali kelgan so'rov rad etiladi. Avval şu kompyuterda
(yoki SSH tunnel bilan) "Система -> Пользователи" bölimida administrator yarating, keyin internetga oçing.
Iloji bo'lsa ikki bosqiçli kiriş (TOTP) ni yoqing.

Ekransiz server yoki Docker uçun boşqa yöl bor: parolni faylga yozib, yölini `IRMOQ_ADMIN_PASSWORD_FILE` da bering (Docker secret ham böladi).
Foydalanuvçisi yöq bazada dastur işga tuşganda `admin` şu parol bilan yaratiladi. Foydalanuvçi bor bölsa fayl öqilmaydi, yaʼni parolni almaştirmaydi.

## Noutbukni serverga ulaş

Sxemada almaşuv rejasi (`kind: exchange_plan`) bölsa: serverda «Maʼlumot almaşuvi» sahifasida «Kompyuter ulaş» ni bosib kod oling, noutbukdagi
dasturda şu sahifada «Boş bazaga ulaş» ga qöying. Ikkala tomonda dastur versiyasi bir xil bölsin. Keyin bazalar özi sinxronlanadi.

## VPS (systemd)

`/etc/systemd/system/uymulk.service`:

```ini
[Unit]
Description=UyMulk (IRMOQ)
After=network-online.target

[Service]
User=irmoq
WorkingDirectory=/opt/uymulk
ExecStart=/opt/uymulk/UyMulk-linux -addr 127.0.0.1:8080
Restart=always

[Install]
WantedBy=multi-user.target
```

```sh
sudo systemctl enable --now uymulk
```

HTTPS uçun oldiga nginx/Caddy qöying yoki Cloudflare Tunnel işlating (port oçmasdan). Bunda dasturga proksi manzilini ayting:
`-trusted-proxy 127.0.0.1` (yoki `IRMOQ_TRUSTED_PROXY`, bir neçtasi vergul bilan). Şunda xato parollar çeklovi har mijozning öz
manzili böyiça sanaladi. Bayroq bölmasa `127.0.0.1` dan kelgan urinişlar har foydalanuvçi uçun alohida sanaladi. nginx mijoz manzilini
öziga qöşib yuborişi kerak: `proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;`.

## Android telefon (Termux)

1. Termux'ni F-Droid'dan örnating (Google Play'dagisi eskirgan).
2. Termux'da:

   ```sh
   pkg install curl
   curl -fsSL https://raw.githubusercontent.com/Debetuz/irmoqdev/main/scripts/install-linux.sh | sh
   termux-wake-lock
   ./UyMulk-linux -addr 127.0.0.1:8080
   ```

3. Telefon sozlamalarida Termux uçun batareya tejaşni öçiring. Android 12+ da uzoq işlaydigan jarayonlarni
   tizim to'xtatmasligi uçun "phantom process killer" ni öçiriş kerak bo'lişi mumkin (ADB orqali).
4. Telefon işga tuşganda avtomatik boşlaş - Termux:Boot ilovasi.

DNS va sertifikatlar: Termux'da `/etc/resolv.conf` va standart sertifikatlar yo'q. IRMOQ bu holatni özi aniqlaydi:
DNS uçun `$PREFIX/etc/resolv.conf` dagi server (bo'lmasa 1.1.1.1), sertifikatlar uçun `$PREFIX/etc/tls/cert.pem`
olinadi (`internal/netfix`). Telegram bot, yangilaş va 1C bilan ulaniş şu tufayli işlaydi.

Telegram bot oq IP talab qilmaydi (xabarlarni dasturning özi so'rab oladi), shuning uçun mobil internetda ham işlaydi.
Brauzerdan taşqaridan kiriş kerak bo'lsa - Cloudflare Tunnel (`cloudflared` arm64) yoki Tailscale.

## Çeklovlar

- Linux, macOS uçun nativ oyna (`irmoq-gui`) yo'q - brauzer.
- Windows xizmati (`irmoq service`) faqat Windows'da; Linux'da systemd.
- `irmoq` ning özi (Launcher) Linux'da ham işlaydi, lekin brauzerni özi oça olmasa manzilni qöl bilan oçing.
