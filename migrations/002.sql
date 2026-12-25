CREATE INDEX first_seen ON events(visitor, ts) WHERE link IS NOT NULL AND result>=300;
PRAGMA user_version=2;
