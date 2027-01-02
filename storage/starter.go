package storage

// SettingStarterPrefix - starter/<Maʼlumotnoma>/<id>: yozuvni odam emas, konfiguratsiya migratsiyasi (migrate.ensure_catalog) qöşgan.
// Belgi yozuv bilan bitta tranzaksiyada qöyiladi. Uni tarixdan bilib bölmaydi: Excel, işlov yoki taşqi tizim orqali kiritilgan
// yozuvning ham hodisasi yöq (api/exchange_link.go, starterRecords).
const SettingStarterPrefix = "starter/"

func StarterKey(catalog, id string) string { return SettingStarterPrefix + catalog + "/" + id }
