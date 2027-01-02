# lock.sh - check.sh va band.sh uçun qulf (source qilinadi). Qulfni operatsion tizim uşlaydi: egasi qanday tugasa ham
# (kill -9, kompyuter öçişi) özi böşaydi, eskirgan qulfni taniş va öçiriş kerak emas.
#   exec 9>>fayl; os_lock 9 ["xabar"]   navbat kutadi; band bölsa xabarni bir marta çiqaradi
# Çiqiş kodi: 0 - olindi, boşqasi - qulflab bölmadi. Git for Windows'da flock dasturi yöq, perl bor.
# Navbat qisqa urinişlar bilan kutiladi, blokirovka qiluvçi flock bilan emas: Git Bash'da egasi majburan öldirilgan qulfni u faqat
# kutuvçi yolg'iz bölsa oladi, ikkitasi esa bir-birini abadiy kutadi (TestLock_KilledOwner).
os_lock() {
  local rc said="${2:-}"
  if command -v flock >/dev/null 2>&1; then
    until flock -n "$1"; do
      rc=$?
      [ $rc -eq 1 ] || return $rc
      [ -z "$said" ] || echo "$said"
      said=""
      sleep 0.2
    done
    return 0
  fi
  perl -e 'use Fcntl ":flock"; $| = 1; open(my $f, ">&=", $ARGV[0]) or exit 2; my $said = $ARGV[1];
    until (flock($f, LOCK_EX | LOCK_NB)) {
      exit 2 unless $!{EWOULDBLOCK} || $!{EAGAIN};
      print "$said\n" if $said ne "";
      $said = "";
      select(undef, undef, undef, 0.2);
    }' "$1" "$said"
}
