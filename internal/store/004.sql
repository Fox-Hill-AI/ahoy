-- An optional second way to reach a grown-up in an Ahoy crew. line_id is
-- the one line a captain chose. Losing that line leaves the app working.
ALTER TABLE contacts ADD COLUMN fallback TEXT NOT NULL DEFAULT ''
  CHECK (fallback = '' OR (person_id IS NOT NULL AND grown = 1));
ALTER TABLE contacts ADD COLUMN fallback_in INTEGER NOT NULL DEFAULT 0
  CHECK (fallback_in = 0 OR fallback <> '');

-- A phone number belongs to one entry in a crew, whichever way it was added.
DROP INDEX contacts_number;
CREATE UNIQUE INDEX contacts_number ON contacts(owner_id, coalesce(nullif(number, ''), fallback))
  WHERE number <> '' OR fallback <> '';
