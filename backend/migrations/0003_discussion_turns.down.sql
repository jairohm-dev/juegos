DROP TABLE IF EXISTS round_messages CASCADE;

ALTER TABLE rounds
    DROP COLUMN IF EXISTS turn_order,
    DROP COLUMN IF EXISTS current_discussion_round,
    DROP COLUMN IF EXISTS current_turn_user_id;

ALTER TABLE rooms
    DROP COLUMN IF EXISTS discussion_rounds;
