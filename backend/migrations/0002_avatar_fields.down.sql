ALTER TABLE users
    DROP COLUMN IF EXISTS lang_code,
    DROP COLUMN IF EXISTS avatar_color,
    DROP COLUMN IF EXISTS avatar_bg,
    DROP COLUMN IF EXISTS avatar_char;
