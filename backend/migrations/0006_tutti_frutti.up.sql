-- =============================================================================
-- 0006_tutti_frutti — schema del juego "Tutti Frutti" (STOP).
--
-- Vive en sus propias tablas, paralelas a las del Impostor. Comparte sólo
-- `users` para identidad. Diseño minimalista — la idea es que cada juego
-- nuevo agregue su propio set de tablas con prefijo.
-- =============================================================================

-- Estado de una sala Tutti Frutti:
--   lobby      → esperando al admin que inicie ronda
--   playing    → ronda en curso, los jugadores rellenan respuestas
--   voting     → alguien dijo STOP; ahora se votan las respuestas
--   results    → resultados de la ronda; admin pasa a la siguiente o cierra
--   finished   → todas las rondas jugadas, podio final
--   cancelled  → sala cerrada (admin se fue solo, etc.)
CREATE TABLE tutti_rooms (
    id                 UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    code               VARCHAR(10)  NOT NULL UNIQUE,
    owner_id           UUID         NOT NULL REFERENCES users(id),
    original_owner_id  UUID         NOT NULL REFERENCES users(id),
    name               VARCHAR(80)  NOT NULL,
    status             VARCHAR(20)  NOT NULL DEFAULT 'lobby'
                       CHECK (status IN ('lobby','playing','voting','results','finished','cancelled')),
    max_players        INT          NOT NULL DEFAULT 8  CHECK (max_players BETWEEN 3 AND 25),
    total_rounds       INT          NOT NULL DEFAULT 3  CHECK (total_rounds BETWEEN 1 AND 10),
    current_round      INT          NOT NULL DEFAULT 0,
    letter_mode        VARCHAR(10)  NOT NULL DEFAULT 'random'
                       CHECK (letter_mode IN ('random','manual')),
    -- Lista ordenada de categorías de la sala. Editable por el admin en lobby.
    categories         TEXT[]       NOT NULL DEFAULT ARRAY['País','Nombre','Color','Fruta'],
    visibility         VARCHAR(10)  NOT NULL DEFAULT 'public'
                       CHECK (visibility IN ('public','private')),
    invite_link_token  VARCHAR(64)  NOT NULL UNIQUE,
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_tutti_rooms_owner       ON tutti_rooms(owner_id);
CREATE INDEX idx_tutti_rooms_public      ON tutti_rooms(status) WHERE visibility = 'public';

-- Miembros de la sala (idéntico patrón al Impostor, simplificado).
CREATE TABLE tutti_members (
    room_id     UUID         NOT NULL REFERENCES tutti_rooms(id) ON DELETE CASCADE,
    user_id     UUID         NOT NULL REFERENCES users(id),
    status      VARCHAR(15)  NOT NULL DEFAULT 'approved'
                CHECK (status IN ('approved','playing','left','kicked','spectator')),
    -- Acumulado de puntos en la partida actual. Reset en cada NextGame.
    score       INT          NOT NULL DEFAULT 0,
    joined_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    left_at     TIMESTAMPTZ,
    PRIMARY KEY (room_id, user_id)
);

CREATE INDEX idx_tutti_members_user ON tutti_members(user_id);

-- Rondas. Una sala tiene N rondas según total_rounds.
CREATE TABLE tutti_rounds (
    id            UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    room_id       UUID         NOT NULL REFERENCES tutti_rooms(id) ON DELETE CASCADE,
    round_number  INT          NOT NULL,
    letter        CHAR(1)      NOT NULL,
    started_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    stopped_at    TIMESTAMPTZ,
    stopped_by    UUID         REFERENCES users(id),
    finished_at   TIMESTAMPTZ,
    UNIQUE (room_id, round_number)
);

CREATE INDEX idx_tutti_rounds_room ON tutti_rounds(room_id);

-- Respuestas. Una fila por (ronda, jugador, categoría).
CREATE TABLE tutti_answers (
    id            UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    round_id      UUID         NOT NULL REFERENCES tutti_rounds(id) ON DELETE CASCADE,
    user_id       UUID         NOT NULL REFERENCES users(id),
    category      VARCHAR(80)  NOT NULL,
    text          TEXT         NOT NULL DEFAULT '',
    -- Puntos otorgados tras el scoring (0/5/10). Se setea al cerrar la ronda.
    points        INT          NOT NULL DEFAULT 0,
    submitted_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (round_id, user_id, category)
);

CREATE INDEX idx_tutti_answers_round ON tutti_answers(round_id);

-- Votos por respuesta. Cada jugador (no autor) puede aprobar/desaprobar la
-- respuesta de otro. Si la mayoría desaprueba, la respuesta queda descalificada.
CREATE TABLE tutti_votes (
    answer_id  UUID         NOT NULL REFERENCES tutti_answers(id) ON DELETE CASCADE,
    voter_id   UUID         NOT NULL REFERENCES users(id),
    approved   BOOLEAN      NOT NULL,
    voted_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (answer_id, voter_id)
);

CREATE INDEX idx_tutti_votes_answer ON tutti_votes(answer_id);

-- Trigger updated_at en rooms (mismo patrón que migración inicial).
CREATE TRIGGER trg_tutti_rooms_updated_at
    BEFORE UPDATE ON tutti_rooms
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
