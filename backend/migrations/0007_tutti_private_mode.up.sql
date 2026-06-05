-- =============================================================================
-- 0007_tutti_private_mode — espejo del flujo de "sala privada" del Impostor.
--
-- Hasta ahora la sala Tutti podía ser pública o privada, pero "privada" sólo
-- la ocultaba de la lista pública (entrabas con el code). Ahora replicamos lo
-- que ya tiene el Impostor:
--   - private_mode = 'pin'      → al unirse el usuario tipea el PIN
--   - private_mode = 'approval' → el admin aprueba uno por uno
-- =============================================================================

ALTER TABLE tutti_rooms
    ADD COLUMN IF NOT EXISTS private_mode VARCHAR(20)
        CHECK (private_mode IS NULL OR private_mode IN ('pin','approval'));

ALTER TABLE tutti_rooms
    ADD COLUMN IF NOT EXISTS pin_hash VARCHAR(255);

-- 'pending' para el flujo de aprobación (el admin acepta/rechaza).
-- 'rejected' es el resultado de rechazar.
ALTER TABLE tutti_members
    DROP CONSTRAINT IF EXISTS tutti_members_status_check;

ALTER TABLE tutti_members
    ADD CONSTRAINT tutti_members_status_check
        CHECK (status IN ('approved','playing','left','kicked','spectator','pending','rejected'));
