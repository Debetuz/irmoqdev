-- IRMOQ anonim statistika (docs/TELEMETRY.md). IP manzil saqlanmaydi.
CREATE TABLE IF NOT EXISTS events (
  id       INTEGER PRIMARY KEY AUTOINCREMENT,
  ts       TEXT NOT NULL,             -- qabul qilingan vaqt (UTC)
  event    TEXT NOT NULL,             -- install | check | run | pack
  install  TEXT NOT NULL,             -- tasodifiy o'rnatiş ID
  project  TEXT,                      -- loyiha ID (xeş)
  ver      TEXT NOT NULL DEFAULT '',
  os       TEXT NOT NULL DEFAULT '',
  arch     TEXT NOT NULL DEFAULT '',
  agent    TEXT NOT NULL DEFAULT '',  -- SI agent nomi; '' - qöl bilan
  tag      TEXT NOT NULL DEFAULT '',  -- masalan owner
  category TEXT NOT NULL DEFAULT '',
  objects  TEXT NOT NULL DEFAULT '{}',
  country  TEXT NOT NULL DEFAULT ''   -- Cloudflare aniqlagan davlat kodi
);
CREATE INDEX IF NOT EXISTS idx_events_install ON events(install);
CREATE INDEX IF NOT EXISTS idx_events_project ON events(project);
CREATE INDEX IF NOT EXISTS idx_events_ts ON events(ts);
