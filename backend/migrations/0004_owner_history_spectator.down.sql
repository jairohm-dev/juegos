ALTER TABLE rooms DROP COLUMN IF EXISTS original_owner_id;
-- Nota: Postgres no permite DROP VALUE de un enum sin recrear el tipo.
-- Si necesitas remover 'spectator', habría que migrar manualmente.
