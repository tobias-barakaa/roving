-- Run once with:  psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f room_programs.sql
-- Safe to run whether or not you already created room_programs, and safe to re-run.
BEGIN;

CREATE TABLE IF NOT EXISTS room_programs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    room_id UUID NOT NULL REFERENCES study_rooms(id) ON DELETE CASCADE,
    total_rounds INTEGER NOT NULL,
    focus_seconds INTEGER NOT NULL,
    break_seconds INTEGER NOT NULL,
    current_round INTEGER NOT NULL DEFAULT 0,
    current_phase TEXT NOT NULL DEFAULT 'focus',
    status TEXT NOT NULL DEFAULT 'draft',
    phase_started_at TIMESTAMPTZ,
    phase_ends_at TIMESTAMPTZ,
    started_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (total_rounds BETWEEN 1 AND 20),
    CHECK (focus_seconds BETWEEN 60 AND 14400),
    CHECK (break_seconds BETWEEN 0 AND 3600),
    CHECK (current_round BETWEEN 0 AND total_rounds),
    CHECK (current_phase IN ('focus', 'break')),
    CHECK (status IN ('draft', 'running', 'completed', 'cancelled'))
);

-- Pause support: how much of the current phase was left when it was paused.
ALTER TABLE room_programs ADD COLUMN IF NOT EXISTS paused_remaining_ms BIGINT;

ALTER TABLE room_programs DROP CONSTRAINT IF EXISTS room_programs_status_check;
ALTER TABLE room_programs ADD CONSTRAINT room_programs_status_check
    CHECK (status IN ('draft', 'running', 'paused', 'completed', 'cancelled'));

-- One program per room. If this fails, a room has several rows; see them with:
--   SELECT room_id, count(*) FROM room_programs GROUP BY room_id HAVING count(*) > 1;
CREATE UNIQUE INDEX IF NOT EXISTS room_programs_room_id_key ON room_programs (room_id);

COMMIT;



-- migrate -path migrations -database "postgres://admin_user:S3cr3tP@ssw0rd@://amazonaws.com"
-- migrate -path migrations -database "postgres://$DB_USER:$DB_PASSWORD@$DB_HOST:$DB_PORT/$DB_NAME?sslmode=$DB_SSLMODE" up