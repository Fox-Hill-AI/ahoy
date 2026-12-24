-- The number that people call to reach a line, when somebody last heard the test
-- line of 911 over it, and when a captain last said that the address was right.
-- Where 911 was switched on before, a captain has said so. Some calling services
-- have their test line at another number than 933.
ALTER TABLE lines ADD COLUMN number TEXT NOT NULL DEFAULT '';
ALTER TABLE lines ADD COLUMN tested INTEGER NOT NULL DEFAULT 0;
ALTER TABLE lines ADD COLUMN confirmed INTEGER NOT NULL DEFAULT 0;
ALTER TABLE lines ADD COLUMN test_number TEXT NOT NULL DEFAULT '';
UPDATE lines SET confirmed = created WHERE emergency = 1;
-- A telephone without keys can't dial 911, and the Helm says so.
ALTER TABLE devices ADD COLUMN no_keys INTEGER NOT NULL DEFAULT 0;
