-- =============================================================================
-- 0005_word_hints — pistas específicas por palabra
--
-- Antes el impostor sólo veía pistas genéricas (categoría, primera letra,
-- número de letras). Aburrido porque la categoría siempre era la misma para
-- una sala.
--
-- Ahora cada palabra puede tener N pistas asociadas (frases cortas que
-- describen la palabra sin nombrarla). Cuando arranca una ronda, el backend
-- elige aleatoriamente 2-3 de esas pistas y se las muestra al impostor —
-- igual que apps tipo "Just One" / "Werewolf" / variantes del Impostor.
--
-- Adicionalmente añadimos `hint_show_word_hints` a `rooms` como toggle de
-- configuración (default ON). El admin puede apagarlo si quiere partidas
-- más difíciles.
-- =============================================================================

CREATE TABLE word_hints (
    id          UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    word_id     UUID         NOT NULL REFERENCES words(id) ON DELETE CASCADE,
    text        TEXT         NOT NULL,
    sort_order  SMALLINT     NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (word_id, text)
);

CREATE INDEX idx_word_hints_word ON word_hints(word_id);

ALTER TABLE rooms
    ADD COLUMN IF NOT EXISTS hint_show_word_hints BOOLEAN NOT NULL DEFAULT TRUE;
