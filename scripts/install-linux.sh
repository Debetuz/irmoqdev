#!/bin/sh
# IRMOQ'ni Linux'ga örnatiş (B83): VPS, mini-PK, Raspberry Pi, Android (Termux).
#   curl -fsSL https://raw.githubusercontent.com/Debetuz/irmoqdev/main/scripts/install-linux.sh | sh
# Muhit özgaruvçilari: IRMOQ_DIR - qayerga (standart: Termux'da $PREFIX/bin, aks holda ~/.local/bin),
# IRMOQ_VERSION - aniq versiya (masalan 0.38.0; standart - oxirgisi).
set -eu

case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) echo "Bu protsessor qöllab-quvvatlanmaydi: $(uname -m) (faqat amd64 va arm64)" >&2; exit 1 ;;
esac

if [ -n "${PREFIX:-}" ] && [ -d "${PREFIX}/bin" ]; then
  dir="${IRMOQ_DIR:-$PREFIX/bin}"
else
  dir="${IRMOQ_DIR:-$HOME/.local/bin}"
fi
mkdir -p "$dir"

if [ -n "${IRMOQ_VERSION:-}" ]; then
  url="https://github.com/Debetuz/irmoqdev/releases/download/v${IRMOQ_VERSION}/irmoq-${IRMOQ_VERSION}-linux-${arch}"
else
  url="https://github.com/Debetuz/irmoqdev/releases/latest/download/irmoq-linux-${arch}"
fi

echo "Yuklanmoqda: $url"
tmp="$dir/.irmoq.download"
if command -v curl >/dev/null 2>&1; then
  curl -fL --retry 3 -o "$tmp" "$url"
else
  wget -O "$tmp" "$url"
fi
chmod +x "$tmp"
mv -f "$tmp" "$dir/irmoq"

"$dir/irmoq" version
echo "Örnatildi: $dir/irmoq"
case ":$PATH:" in *":$dir:"*) ;; *) echo "Eslatma: $dir PATH'da yo'q - töliq yöl bilan çaqiring yoki PATH'ga qöşing." ;; esac
echo "Boşlaş: irmoq run -schema <papka> -backend sqlite -db baza.db -apply-ddl -addr 127.0.0.1:8080"
echo "Batafsil: https://github.com/Debetuz/irmoqdev/blob/main/docs/LINUX.md"
