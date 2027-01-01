# lock.sh - check.sh va band.sh uçun qulf (source qilinadi). Qulfni operatsion tizim uşlaydi: egasi qanday tugasa ham
# (kill -9, kompyuter öçişi) özi böşaydi, eskirgan qulfni taniş va öçiriş kerak emas.
#   exec 9>>fayl; os_lock 9          navbat kutadi
#   exec 9>>fayl; os_lock 9 nowait   band bölsa 1 qaytaradi
# Çiqiş kodi: 0 - olindi, 1 - band, boşqasi - qulflab bölmadi. Git for Windows'da flock dasturi yöq, perl bor.
os_lock() {
  if command -v flock >/dev/null 2>&1; then
    flock ${2:+-n} "$1"
  else
    perl -e 'use Fcntl ":flock"; open(my $f, ">&=", $ARGV[0]) or exit 2;
      exit 0 if flock($f, $ARGV[1] ? LOCK_EX | LOCK_NB : LOCK_EX); exit($!{EWOULDBLOCK} || $!{EAGAIN} ? 1 : 2)' "$1" "${2:-}"
  fi
}
