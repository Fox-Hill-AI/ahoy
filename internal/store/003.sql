-- The number that people call to reach a line, when somebody last heard the test
-- line of 911 over it, and when a captain last said that the address was right.
-- Where 911 was switched on before, a captain has said so.
ALTER TABLE lines ADD COLUMN number TEXT NOT NULL DEFAULT '';
ALTER TABLE lines ADD COLUMN tested INTEGER NOT NULL DEFAULT 0;
ALTER TABLE lines ADD COLUMN confirmed INTEGER NOT NULL DEFAULT 0;
UPDATE lines SET confirmed = created WHERE emergency = 1;
