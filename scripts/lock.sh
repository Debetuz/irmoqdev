# lock.sh - check.sh va band.sh uçun qulf (source qilinadi). Qulfni operatsion tizim uşlaydi: egasi qanday tugasa ham
# (kill -9, kompyuter öçişi) özi böşaydi, eskirgan qulfni taniş va öçiriş kerak emas.
#   exec 9>>fayl; os_lock 9          navbat kutadi
#   exec 9>>fayl; os_lock 9 nowait   band bölsa 1 qaytaradi
# Çiqiş kodi: 0 - olindi, 1 - band, boşqasi - qulflab bölmadi. Git for Windows'da flock dasturi yöq, perl bor.
# Navbat qisqa urinişlar bilan kutiladi, blokirovka qiluvçi flock bilan emas: Git Bash'da egasi majburan öldirilgan qulfni u faqat
# kutuvçi yolg'iz bölsa oladi, ikkitasi esa bir-birini abadiy kutadi (TestLock_KilledOwner).
os_lock() {
  local rc
  if command -v flock >/dev/null 2>&1; then
    while :; do
      flock -n "$1" && return 0
      rc=$?
      [ $rc -eq 1 ] && [ -z "${2:-}" ] || return $rc
      sleep 0.2
    done
  fi
  perl -e 'use Fcntl ":flock"; open(my $f, ">&=", $ARGV[0]) or exit 2;
    until (flock($f, LOCK_EX | LOCK_NB)) {
      exit 2 unless $!{EWOULDBLOCK} || $!{EAGAIN};
      exit 1 if $ARGV[1];
      select(undef, undef, undef, 0.2);
    }' "$1" "${2:-}"
}
