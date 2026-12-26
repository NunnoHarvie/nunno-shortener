-- Rebuild only links. The migration runner temporarily disables FK actions
-- on its private connection and checks all references before committing.
CREATE TABLE links_new(
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    alias TEXT NOT NULL, dest TEXT NOT NULL, title TEXT NOT NULL,
    folder TEXT, tags TEXT, fav INTEGER, enabled INTEGER, deleted INTEGER DEFAULT 0,
    starts INTEGER, ends INTEGER, cap INTEGER, used INTEGER DEFAULT 0,
    pass TEXT DEFAULT '', opts TEXT NOT NULL, created INTEGER, updated INTEGER,
    clicks INTEGER DEFAULT 0, last INTEGER DEFAULT 0, checked INTEGER DEFAULT 0,
    healthy INTEGER DEFAULT 0, failures INTEGER DEFAULT 0, status TEXT DEFAULT 'Unknown',
    expired_sent INTEGER DEFAULT 0,
    legacy_shared INTEGER NOT NULL DEFAULT 0,
    domain TEXT GENERATED ALWAYS AS (lower(json_extract(opts,'$.Domain'))) VIRTUAL NOT NULL CHECK(domain <> ''),
    UNIQUE(alias,domain)
);

-- Preserve the old shared routes until the alias is explicitly split or moved.
INSERT INTO links_new SELECT links.*,1 FROM links;
UPDATE sqlite_sequence SET seq=max(seq,coalesce((SELECT seq FROM sqlite_sequence WHERE name='links'),0))
 WHERE name='links_new';
DROP TABLE links;
ALTER TABLE links_new RENAME TO links;
CREATE INDEX listing ON links(deleted,id DESC);
CREATE INDEX checks ON links(deleted,checked);

-- Once split, never fall back to the other domain, even after purge.
CREATE TRIGGER split_alias AFTER INSERT ON links BEGIN
    UPDATE links SET legacy_shared=0 WHERE alias=NEW.alias AND legacy_shared=1;
END;
CREATE TRIGGER move_alias AFTER UPDATE OF alias,opts ON links
WHEN OLD.alias<>NEW.alias OR OLD.domain<>NEW.domain BEGIN
    UPDATE links SET legacy_shared=0 WHERE alias=NEW.alias AND legacy_shared=1;
END;
PRAGMA user_version=3;
