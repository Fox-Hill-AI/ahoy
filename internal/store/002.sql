-- Minutes with friends are kept for each day, apart from the call log, so that a
-- family can switch the log off and the minutes still count.
CREATE TABLE friend_time (
  person_id TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  day       TEXT NOT NULL,
  seconds   INTEGER NOT NULL,
  PRIMARY KEY (person_id, day)
) STRICT, WITHOUT ROWID;
ALTER TABLE calls DROP COLUMN from_counts;
ALTER TABLE calls DROP COLUMN to_counts;

-- What the captains did at the Helm, as sentences, for the other captains.
CREATE TABLE changes (
  id      INTEGER PRIMARY KEY,
  home_id TEXT NOT NULL REFERENCES homes(id) ON DELETE CASCADE,
  who     TEXT NOT NULL,
  say     TEXT NOT NULL,
  at      INTEGER NOT NULL
) STRICT;
CREATE INDEX changes_home ON changes(home_id, at);

-- Four digits that open the Helm. Only a hash is kept; NULL for none.
ALTER TABLE homes ADD COLUMN code BLOB;
ALTER TABLE people ADD COLUMN private_messages INTEGER NOT NULL DEFAULT 0;
ALTER TABLE contacts ADD COLUMN on_break INTEGER NOT NULL DEFAULT 0;
ALTER TABLE invites ADD COLUMN always INTEGER NOT NULL DEFAULT 0;
ALTER TABLE messages ADD COLUMN listened TEXT NOT NULL DEFAULT '';
-- The other kid, when another family said yes and a captain here has the last word.
ALTER TABLE asks ADD COLUMN friend_id TEXT REFERENCES people(id) ON DELETE CASCADE;
ALTER TABLE asks ADD COLUMN note TEXT NOT NULL DEFAULT '';

UPDATE people SET rules = json_remove(json_set(rules, '$.weekMinutes', coalesce(json_extract(rules, '$.dailyMinutes'), 0), '$.endMinutes', coalesce(json_extract(rules, '$.dailyMinutes'), 0)),
  '$.dailyMinutes', '$.dayOff', '$.extraDay', '$.extra');
