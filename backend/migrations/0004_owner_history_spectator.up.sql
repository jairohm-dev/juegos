-- 0004: registrar el dueño ORIGINAL de la sala (para re-promoverlo si vuelve),
--       y permitir que ciertos miembros sean "espectadores" (no juegan).

-- Espectadores: nuevo valor del enum room_member_status.
ALTER TYPE room_member_status ADD VALUE IF NOT EXISTS 'spectator';

-- Dueño original — nunca cambia tras la creación de la sala.
ALTER TABLE rooms ADD COLUMN IF NOT EXISTS original_owner_id UUID REFERENCES users(id);

-- Backfill: para salas existentes, el original_owner es el owner actual.
UPDATE rooms SET original_owner_id = owner_id WHERE original_owner_id IS NULL;

ALTER TABLE rooms ALTER COLUMN original_owner_id SET NOT NULL;
