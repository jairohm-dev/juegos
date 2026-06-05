-- Avatares ilustrados (char + bg + color) en vez de URL externa.
-- Mantenemos avatar_url para retrocompatibilidad.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS avatar_char  VARCHAR(20)  NOT NULL DEFAULT 'blob',
    ADD COLUMN IF NOT EXISTS avatar_bg    CHAR(7)      NOT NULL DEFAULT '#7c5cff',
    ADD COLUMN IF NOT EXISTS avatar_color CHAR(7)      NOT NULL DEFAULT '#ffffff',
    ADD COLUMN IF NOT EXISTS lang_code    CHAR(2)      NOT NULL DEFAULT 'es';
