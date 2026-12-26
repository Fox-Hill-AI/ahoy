CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value BLOB NOT NULL
) STRICT, WITHOUT ROWID;

CREATE TABLE homes (
  id            TEXT PRIMARY KEY,
  name          TEXT NOT NULL,
  tz            TEXT NOT NULL,
  keep_log      INTEGER NOT NULL DEFAULT 30,
  keep_messages INTEGER NOT NULL DEFAULT 30,
  created       INTEGER NOT NULL
) STRICT;

CREATE TABLE people (
  id             TEXT PRIMARY KEY,
  home_id        TEXT NOT NULL REFERENCES homes(id) ON DELETE CASCADE,
  name           TEXT NOT NULL,
  flag           TEXT NOT NULL,
  grown          INTEGER NOT NULL,
  captain        INTEGER NOT NULL,
  rules          TEXT NOT NULL,
  chose_flag     INTEGER NOT NULL DEFAULT 0,
  look           TEXT NOT NULL DEFAULT '{}',
  also_ring      INTEGER NOT NULL DEFAULT 0,
  takes_messages INTEGER NOT NULL DEFAULT 1,
  created        INTEGER NOT NULL
) STRICT;
CREATE INDEX people_home ON people(home_id);

-- A device is signed in with a random key. Only the key's hash is kept.
CREATE TABLE devices (
  id        TEXT PRIMARY KEY,
  person_id TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  key_hash  BLOB NOT NULL UNIQUE,
  name      TEXT NOT NULL,
  kind      TEXT NOT NULL,
  app       TEXT NOT NULL DEFAULT '',
  push      TEXT NOT NULL DEFAULT '',
  created   INTEGER NOT NULL,
  last_seen INTEGER NOT NULL
) STRICT;
CREATE INDEX devices_person ON devices(person_id);

-- One person in somebody's crew. Two people on this server know each other only
-- when both directions exist, each kept by its own family.
CREATE TABLE contacts (
  id          TEXT PRIMARY KEY,
  owner_id    TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  person_id   TEXT REFERENCES people(id) ON DELETE CASCADE,
  number      TEXT NOT NULL DEFAULT '',
  line_id     TEXT REFERENCES lines(id) ON DELETE SET NULL,
  name        TEXT NOT NULL DEFAULT '',
  flag        TEXT NOT NULL DEFAULT '',
  grown       INTEGER NOT NULL,
  allow_in    INTEGER NOT NULL DEFAULT 1,
  allow_out   INTEGER NOT NULL DEFAULT 1,
  always      INTEGER NOT NULL DEFAULT 0,
  max_minutes INTEGER NOT NULL DEFAULT 0,
  pos         INTEGER NOT NULL,
  created     INTEGER NOT NULL,
  CHECK ((person_id IS NULL) <> (number = ''))
) STRICT;
CREATE UNIQUE INDEX contacts_pair ON contacts(owner_id, person_id) WHERE person_id IS NOT NULL;
CREATE UNIQUE INDEX contacts_number ON contacts(owner_id, number) WHERE number <> '';
CREATE INDEX contacts_person ON contacts(person_id);

CREATE TABLE invites (
  id         TEXT PRIMARY KEY,
  token_hash BLOB NOT NULL UNIQUE,
  home_id    TEXT NOT NULL REFERENCES homes(id) ON DELETE CASCADE,
  person_id  TEXT REFERENCES people(id) ON DELETE CASCADE,
  kind       TEXT NOT NULL,
  name       TEXT NOT NULL,
  grown      INTEGER NOT NULL DEFAULT 0,
  created    INTEGER NOT NULL,
  expires    INTEGER NOT NULL
) STRICT;

CREATE TABLE lines (
  id        TEXT PRIMARY KEY,
  home_id   TEXT NOT NULL REFERENCES homes(id) ON DELETE CASCADE,
  name      TEXT NOT NULL,
  server    TEXT NOT NULL,
  transport TEXT NOT NULL,
  username  TEXT NOT NULL,
  auth_user TEXT NOT NULL,
  password  TEXT NOT NULL,
  caller_id TEXT NOT NULL,
  country   TEXT NOT NULL,
  prefix    TEXT NOT NULL DEFAULT '',
  register  INTEGER NOT NULL,
  rings     TEXT NOT NULL,
  address   TEXT NOT NULL DEFAULT '',
  emergency INTEGER NOT NULL DEFAULT 0,
  created   INTEGER NOT NULL
) STRICT;

-- Names are copied in, so the log still reads well after somebody is removed.
CREATE TABLE calls (
  id          TEXT PRIMARY KEY,
  from_id     TEXT REFERENCES people(id) ON DELETE SET NULL,
  to_id       TEXT REFERENCES people(id) ON DELETE SET NULL,
  from_peer   TEXT NOT NULL,
  to_peer     TEXT NOT NULL,
  from_counts INTEGER NOT NULL DEFAULT 0,
  to_counts   INTEGER NOT NULL DEFAULT 0,
  started     INTEGER NOT NULL,
  seconds     INTEGER NOT NULL DEFAULT 0,
  why         TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX calls_from ON calls(from_id, started);
CREATE INDEX calls_to ON calls(to_id, started);

CREATE TABLE messages (
  id        TEXT PRIMARY KEY,
  person_id TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  from_peer TEXT NOT NULL,
  mime      TEXT NOT NULL,
  sound     BLOB NOT NULL,
  seconds   INTEGER NOT NULL,
  wave      TEXT NOT NULL DEFAULT '',
  created   INTEGER NOT NULL,
  heard     INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE INDEX messages_person ON messages(person_id, created);

-- What a kid asked the captains for and nobody has answered yet.
CREATE TABLE asks (
  id        TEXT PRIMARY KEY,
  person_id TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  kind      TEXT NOT NULL,
  name      TEXT NOT NULL DEFAULT '',
  created   INTEGER NOT NULL
) STRICT;
CREATE INDEX asks_person ON asks(person_id);
