-- ============================================================================
-- Juego del Impostor — esquema inicial
-- Convenciones:
--   * snake_case en columnas y tablas
--   * timestamps en TIMESTAMPTZ (UTC)
--   * money en NUMERIC(14,2) — soles peruanos como base de almacenamiento
--   * IDs en UUID v4 (generados por la app o por pgcrypto)
-- ============================================================================

CREATE EXTENSION IF NOT EXISTS "pgcrypto";
CREATE EXTENSION IF NOT EXISTS "citext";

-- ----------------------------------------------------------------------------
-- ENUM types
-- ----------------------------------------------------------------------------
CREATE TYPE user_status        AS ENUM ('active', 'suspended', 'deleted');
CREATE TYPE room_visibility    AS ENUM ('public', 'private');
CREATE TYPE room_private_mode  AS ENUM ('approval', 'pin');
CREATE TYPE room_status        AS ENUM ('lobby', 'starting', 'in_progress', 'voting', 'finished', 'cancelled');
CREATE TYPE room_member_status AS ENUM ('pending', 'approved', 'rejected', 'kicked', 'left', 'playing');
CREATE TYPE role_in_round      AS ENUM ('crew', 'impostor');
CREATE TYPE bet_outcome        AS ENUM ('pending', 'won', 'lost', 'refunded');
CREATE TYPE wallet_tx_type     AS ENUM ('deposit', 'withdrawal', 'bet_hold', 'bet_release', 'bet_win', 'bet_loss', 'house_fee', 'refund', 'bonus');
CREATE TYPE device_platform    AS ENUM ('web', 'ios', 'android', 'desktop', 'other');

-- ----------------------------------------------------------------------------
-- users
-- ----------------------------------------------------------------------------
CREATE TABLE users (
    id                  UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    name                VARCHAR(80)  NOT NULL,
    email               CITEXT       NOT NULL UNIQUE,
    email_verified_at   TIMESTAMPTZ,
    password_hash       VARCHAR(255) NOT NULL,
    birth_date          DATE         NOT NULL,
    country_code        CHAR(2)      NOT NULL,         -- ISO-3166-1 alpha-2
    currency_code       CHAR(3)      NOT NULL,         -- ISO-4217 (PEN, USD, EUR, ...)
    avatar_url          TEXT,
    balance             NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (balance >= 0),
    status              user_status   NOT NULL DEFAULT 'active',
    last_profile_update TIMESTAMPTZ,
    created_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),

    CONSTRAINT users_birth_date_past CHECK (birth_date < CURRENT_DATE),
    CONSTRAINT users_name_min_len    CHECK (char_length(name) >= 2)
);

CREATE INDEX idx_users_status     ON users(status);
CREATE INDEX idx_users_country    ON users(country_code);

-- ----------------------------------------------------------------------------
-- devices — historial de inicios de sesión por dispositivo
-- ----------------------------------------------------------------------------
CREATE TABLE devices (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    platform        device_platform NOT NULL,
    device_name     VARCHAR(120),
    user_agent      TEXT,
    ip_address      INET,
    location_label  VARCHAR(120),        -- ej. "Lima, PE" (resuelto por GeoIP)
    fingerprint     VARCHAR(128),        -- hash estable enviado por el cliente
    last_seen_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    first_seen_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at      TIMESTAMPTZ,
    UNIQUE (user_id, fingerprint)
);

CREATE INDEX idx_devices_user   ON devices(user_id);
CREATE INDEX idx_devices_active ON devices(user_id) WHERE revoked_at IS NULL;

-- ----------------------------------------------------------------------------
-- refresh_tokens — rotación con detección de reuso
-- ----------------------------------------------------------------------------
CREATE TABLE refresh_tokens (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    device_id       UUID        REFERENCES devices(id) ON DELETE SET NULL,
    token_hash      VARCHAR(128) NOT NULL UNIQUE,
    parent_id       UUID        REFERENCES refresh_tokens(id) ON DELETE SET NULL,
    revoked_at      TIMESTAMPTZ,
    expires_at      TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_refresh_user      ON refresh_tokens(user_id);
CREATE INDEX idx_refresh_expires   ON refresh_tokens(expires_at);

-- ----------------------------------------------------------------------------
-- categories  /  subcategories  /  words
-- ----------------------------------------------------------------------------
CREATE TABLE categories (
    id            UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    slug          VARCHAR(80)  NOT NULL UNIQUE,
    name          VARCHAR(120) NOT NULL,
    description   TEXT,
    image_url     TEXT         NOT NULL,           -- usada como fondo en el frontend
    is_active     BOOLEAN      NOT NULL DEFAULT TRUE,
    sort_order    INT          NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_categories_active ON categories(is_active);

CREATE TABLE subcategories (
    id            UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    category_id   UUID         NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    slug          VARCHAR(80)  NOT NULL,
    name          VARCHAR(120) NOT NULL,
    description   TEXT,
    image_url     TEXT,
    is_active     BOOLEAN      NOT NULL DEFAULT TRUE,
    sort_order    INT          NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (category_id, slug)
);
CREATE INDEX idx_subcategories_category ON subcategories(category_id);

CREATE TABLE words (
    id              UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    subcategory_id  UUID         NOT NULL REFERENCES subcategories(id) ON DELETE CASCADE,
    text            VARCHAR(80)  NOT NULL,
    -- Atributos derivados pre-calculados (sirven para las pistas del impostor)
    first_letter    CHAR(1)      NOT NULL,
    letter_count    SMALLINT     NOT NULL CHECK (letter_count > 0),
    is_active       BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (subcategory_id, text)
);
CREATE INDEX idx_words_subcat ON words(subcategory_id) WHERE is_active = TRUE;

-- ----------------------------------------------------------------------------
-- rooms  — salas con su configuración
-- ----------------------------------------------------------------------------
CREATE TABLE rooms (
    id                      UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    code                    VARCHAR(10)  NOT NULL UNIQUE,            -- código corto para unirse
    owner_id                UUID         NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    name                    VARCHAR(80)  NOT NULL,
    status                  room_status  NOT NULL DEFAULT 'lobby',

    -- Reglas de jugadores
    max_players             SMALLINT     NOT NULL CHECK (max_players BETWEEN 3 AND 25),
    impostors_count         SMALLINT     NOT NULL CHECK (impostors_count BETWEEN 1 AND 2),

    -- Configuración de pistas del impostor
    hint_show_category      BOOLEAN      NOT NULL DEFAULT TRUE,
    hint_show_first_letter  BOOLEAN      NOT NULL DEFAULT FALSE,
    hint_show_letter_count  BOOLEAN      NOT NULL DEFAULT FALSE,

    -- Visibilidad / acceso
    visibility              room_visibility    NOT NULL DEFAULT 'public',
    private_mode            room_private_mode,                 -- NULL si pública
    pin_hash                VARCHAR(255),                      -- bcrypt del pin si aplica
    invite_link_token       VARCHAR(64)  NOT NULL UNIQUE,      -- enlace público de invitación

    -- Apuestas
    is_betting              BOOLEAN      NOT NULL DEFAULT FALSE,
    bet_amount              NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (bet_amount >= 0),
    bet_currency            CHAR(3)      NOT NULL DEFAULT 'PEN',

    -- Tiempos
    created_at              TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    started_at              TIMESTAMPTZ,
    finished_at             TIMESTAMPTZ,

    -- Reglas que el negocio debe respetar: dejamos un check defensivo
    CONSTRAINT rooms_bet_amount_valid CHECK (
        (is_betting = FALSE AND bet_amount = 0)
        OR (is_betting = TRUE AND bet_amount BETWEEN 10 AND 1000)
    ),
    CONSTRAINT rooms_private_mode_match CHECK (
        (visibility = 'public'  AND private_mode IS NULL AND pin_hash IS NULL)
        OR (visibility = 'private' AND private_mode IS NOT NULL)
    ),
    CONSTRAINT rooms_pin_required_when_pin_mode CHECK (
        private_mode IS DISTINCT FROM 'pin' OR pin_hash IS NOT NULL
    )
);
CREATE INDEX idx_rooms_status      ON rooms(status);
CREATE INDEX idx_rooms_owner       ON rooms(owner_id);
CREATE INDEX idx_rooms_visibility  ON rooms(visibility, status);

-- Categorías permitidas dentro de una sala
CREATE TABLE room_categories (
    room_id      UUID NOT NULL REFERENCES rooms(id)      ON DELETE CASCADE,
    category_id  UUID NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    PRIMARY KEY (room_id, category_id)
);

-- ----------------------------------------------------------------------------
-- room_members — quién está en cada sala y en qué estado
-- ----------------------------------------------------------------------------
CREATE TABLE room_members (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    room_id       UUID NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
    user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status        room_member_status NOT NULL DEFAULT 'pending',
    joined_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    approved_at   TIMESTAMPTZ,
    left_at       TIMESTAMPTZ,
    UNIQUE (room_id, user_id)
);
CREATE INDEX idx_room_members_room   ON room_members(room_id);
CREATE INDEX idx_room_members_status ON room_members(room_id, status);

-- ----------------------------------------------------------------------------
-- rounds — cada ronda jugada dentro de una sala
-- ----------------------------------------------------------------------------
CREATE TABLE rounds (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    room_id         UUID NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
    round_number    INT  NOT NULL,
    category_id     UUID NOT NULL REFERENCES categories(id),
    subcategory_id  UUID NOT NULL REFERENCES subcategories(id),
    word_id         UUID NOT NULL REFERENCES words(id),
    started_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    voting_started_at TIMESTAMPTZ,
    finished_at     TIMESTAMPTZ,
    impostors_won   BOOLEAN,
    UNIQUE (room_id, round_number)
);
CREATE INDEX idx_rounds_room ON rounds(room_id);

CREATE TABLE round_assignments (
    round_id    UUID NOT NULL REFERENCES rounds(id)      ON DELETE CASCADE,
    user_id     UUID NOT NULL REFERENCES users(id)       ON DELETE CASCADE,
    role        role_in_round NOT NULL,
    PRIMARY KEY (round_id, user_id)
);
CREATE INDEX idx_round_assignments_user ON round_assignments(user_id);

CREATE TABLE round_votes (
    round_id    UUID NOT NULL REFERENCES rounds(id)  ON DELETE CASCADE,
    voter_id    UUID NOT NULL REFERENCES users(id)   ON DELETE CASCADE,
    target_id   UUID NOT NULL REFERENCES users(id)   ON DELETE CASCADE,
    voted_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (round_id, voter_id)
);
CREATE INDEX idx_round_votes_target ON round_votes(target_id);

-- ----------------------------------------------------------------------------
-- bets — apuestas por jugador en una ronda
--   bet_on_impostor = true  → apuesta a que SÍ habrá impostor identificado
--   bet_on_impostor = false → apuesta a que el impostor gana
-- ----------------------------------------------------------------------------
CREATE TABLE bets (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    round_id        UUID NOT NULL REFERENCES rounds(id) ON DELETE CASCADE,
    user_id         UUID NOT NULL REFERENCES users(id)  ON DELETE CASCADE,
    amount          NUMERIC(14,2) NOT NULL CHECK (amount > 0),
    currency        CHAR(3)       NOT NULL,
    bet_on_impostor BOOLEAN       NOT NULL,
    outcome         bet_outcome   NOT NULL DEFAULT 'pending',
    payout          NUMERIC(14,2) NOT NULL DEFAULT 0,
    placed_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    settled_at      TIMESTAMPTZ,
    UNIQUE (round_id, user_id)
);
CREATE INDEX idx_bets_round ON bets(round_id);

-- ----------------------------------------------------------------------------
-- wallet_transactions — ledger inmutable de movimientos de saldo
-- ----------------------------------------------------------------------------
CREATE TABLE wallet_transactions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    tx_type         wallet_tx_type NOT NULL,
    amount          NUMERIC(14,2)  NOT NULL,        -- positivo o negativo
    currency        CHAR(3)        NOT NULL,
    balance_after   NUMERIC(14,2)  NOT NULL,
    reference_kind  VARCHAR(40),                    -- 'bet', 'round', 'deposit', ...
    reference_id    UUID,
    metadata        JSONB          NOT NULL DEFAULT '{}'::jsonb,
    created_at      TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_wallet_tx_user ON wallet_transactions(user_id, created_at DESC);
CREATE INDEX idx_wallet_tx_ref  ON wallet_transactions(reference_kind, reference_id);

-- ----------------------------------------------------------------------------
-- audit_log — auditoría general
-- ----------------------------------------------------------------------------
CREATE TABLE audit_log (
    id           BIGSERIAL PRIMARY KEY,
    actor_id     UUID,
    action       VARCHAR(80) NOT NULL,
    target_kind  VARCHAR(40),
    target_id    UUID,
    ip_address   INET,
    user_agent   TEXT,
    metadata     JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_audit_actor ON audit_log(actor_id, created_at DESC);

-- ----------------------------------------------------------------------------
-- triggers genéricos para updated_at
-- ----------------------------------------------------------------------------
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_users_updated_at         BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_categories_updated_at    BEFORE UPDATE ON categories
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_subcategories_updated_at BEFORE UPDATE ON subcategories
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_rooms_updated_at         BEFORE UPDATE ON rooms
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
