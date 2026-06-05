ALTER TABLE tutti_members DROP CONSTRAINT IF EXISTS tutti_members_status_check;
ALTER TABLE tutti_members ADD CONSTRAINT tutti_members_status_check
  CHECK (status IN ('approved','playing','left','kicked','spectator'));
ALTER TABLE tutti_rooms DROP COLUMN IF EXISTS pin_hash;
ALTER TABLE tutti_rooms DROP COLUMN IF EXISTS private_mode;
