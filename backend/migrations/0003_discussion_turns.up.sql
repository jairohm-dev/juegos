-- Turnos de discusión + mensajes (chat) + rondas configurables de discusión.
-- discussion_rounds: número de "vueltas" en las que cada jugador da una pista
-- antes de pasar a votación. min 1, max 5.

ALTER TABLE rooms
    ADD COLUMN discussion_rounds SMALLINT NOT NULL DEFAULT 2
        CHECK (discussion_rounds BETWEEN 1 AND 5);

-- Estado de la ronda en curso: a quién le toca y en qué vuelta vamos.
ALTER TABLE rounds
    ADD COLUMN current_turn_user_id UUID REFERENCES users(id),
    ADD COLUMN current_discussion_round SMALLINT NOT NULL DEFAULT 0,
    ADD COLUMN turn_order UUID[] NOT NULL DEFAULT '{}';

-- Pistas/clues que cada jugador da por turno. content acotado a 160 chars
-- (una palabra o frase corta) para evitar abuso.
CREATE TABLE round_messages (
    id                UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    round_id          UUID         NOT NULL REFERENCES rounds(id) ON DELETE CASCADE,
    user_id           UUID         NOT NULL REFERENCES users(id),
    discussion_round  SMALLINT     NOT NULL CHECK (discussion_round >= 1),
    content           VARCHAR(160) NOT NULL,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_round_messages_round ON round_messages(round_id, created_at);
