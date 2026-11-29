// internal/rooms/program_repository.go
package rooms

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const programColumns = `id::text, room_id::text, total_rounds, focus_seconds, break_seconds,
    current_round, current_phase, status, phase_started_at, phase_ends_at,
    paused_remaining_ms, started_by::text, created_at, updated_at`

func scanProgram(row pgx.Row, extra ...any) (*RoomProgram, error) {
	var p RoomProgram
	dest := []any{&p.ID, &p.RoomID, &p.TotalRounds, &p.FocusSeconds, &p.BreakSeconds,
		&p.CurrentRound, &p.CurrentPhase, &p.Status, &p.PhaseStartedAt, &p.PhaseEndsAt,
		&p.PausedRemainingMs, &p.StartedBy, &p.CreatedAt, &p.UpdatedAt}
	err := row.Scan(append(dest, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrProgramNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *Repository) InsertProgram(ctx context.Context, ex pgxExecutor, roomID string, cfg ProgramConfig) (*RoomProgram, error) {
	return scanProgram(ex.QueryRow(ctx,
		`INSERT INTO room_programs (room_id, total_rounds, focus_seconds, break_seconds)
		 VALUES ($1::uuid, $2, $3, $4)
		 RETURNING `+programColumns,
		roomID, cfg.TotalRounds, cfg.FocusSeconds, cfg.BreakSeconds))
}

func (r *Repository) GetProgramByRoomID(ctx context.Context, ex pgxExecutor, roomID string) (*RoomProgram, error) {
	return scanProgram(ex.QueryRow(ctx,
		`SELECT `+programColumns+` FROM room_programs WHERE room_id = $1::uuid`, roomID))
}

// LockProgram loads the row FOR UPDATE and returns the database's clock, so all
// timer maths uses one clock.
func (r *Repository) LockProgram(ctx context.Context, ex pgxExecutor, roomID string) (*RoomProgram, time.Time, error) {
	var now time.Time
	p, err := scanProgram(ex.QueryRow(ctx,
		`SELECT `+programColumns+`, clock_timestamp()
		   FROM room_programs WHERE room_id = $1::uuid FOR UPDATE`, roomID), &now)
	return p, now, err
}

// UpsertProgramConfig creates the room's program or replaces its durations,
// leaving it in draft. The caller checks that it is not running.
func (r *Repository) UpsertProgramConfig(ctx context.Context, ex pgxExecutor, roomID string, cfg ProgramConfig) (*RoomProgram, error) {
	return scanProgram(ex.QueryRow(ctx,
		`INSERT INTO room_programs (room_id, total_rounds, focus_seconds, break_seconds)
		 VALUES ($1::uuid, $2, $3, $4)
		 ON CONFLICT (room_id) DO UPDATE SET
		    total_rounds = EXCLUDED.total_rounds,
		    focus_seconds = EXCLUDED.focus_seconds,
		    break_seconds = EXCLUDED.break_seconds,
		    status = 'draft', current_round = 0, current_phase = 'focus',
		    phase_started_at = NULL, phase_ends_at = NULL, paused_remaining_ms = NULL,
		    started_by = NULL, updated_at = now()
		 WHERE room_programs.status NOT IN ('running', 'paused')
		 RETURNING `+programColumns,
		roomID, cfg.TotalRounds, cfg.FocusSeconds, cfg.BreakSeconds))
}

func (r *Repository) SaveProgramState(ctx context.Context, ex pgxExecutor, p *RoomProgram) error {
	return ex.QueryRow(ctx,
		`UPDATE room_programs SET
		    status = $2, current_round = $3, current_phase = $4,
		    phase_started_at = $5, phase_ends_at = $6, paused_remaining_ms = $7,
		    started_by = $8::uuid, updated_at = now()
		  WHERE id = $1::uuid
		  RETURNING updated_at`,
		p.ID, p.Status, p.CurrentRound, p.CurrentPhase,
		p.PhaseStartedAt, p.PhaseEndsAt, p.PausedRemainingMs, p.StartedBy,
	).Scan(&p.UpdatedAt)
}

// // internal/rooms/program_repository.go
// package rooms

// import (
// 	"context"
// 	"errors"

// 	"github.com/jackc/pgx/v5"
// )

// const programColumns = `id::text, room_id::text, total_rounds, focus_seconds, break_seconds,
//     current_round, current_phase, status, phase_started_at, phase_ends_at,
//     started_by::text, created_at, updated_at`

// func scanProgram(row pgx.Row) (*RoomProgram, error) {
// 	var p RoomProgram
// 	err := row.Scan(&p.ID, &p.RoomID, &p.TotalRounds, &p.FocusSeconds, &p.BreakSeconds,
// 		&p.CurrentRound, &p.CurrentPhase, &p.Status, &p.PhaseStartedAt, &p.PhaseEndsAt,
// 		&p.StartedBy, &p.CreatedAt, &p.UpdatedAt)
// 	if errors.Is(err, pgx.ErrNoRows) {
// 		return nil, ErrProgramNotFound
// 	}
// 	return &p, err
// }

// func (r *Repository) InsertProgram(ctx context.Context, ex pgxExecutor, roomID string, cfg ProgramConfig) (*RoomProgram, error) {
// 	row := ex.QueryRow(ctx,
// 		`INSERT INTO room_programs (room_id, total_rounds, focus_seconds, break_seconds)
// 		 VALUES ($1::uuid, $2, $3, $4)
// 		 RETURNING `+programColumns,
// 		roomID, cfg.TotalRounds, cfg.FocusSeconds, cfg.BreakSeconds)
// 	return scanProgram(row)
// }

// func (r *Repository) GetProgramByRoomID(ctx context.Context, ex pgxExecutor, roomID string) (*RoomProgram, error) {
// 	row := ex.QueryRow(ctx,
// 		`SELECT `+programColumns+` FROM room_programs WHERE room_id = $1::uuid`, roomID)
// 	return scanProgram(row)
// }

// // StartProgram transitions draft → running and initialises the first focus phase.
// func (r *Repository) StartProgram(ctx context.Context, ex pgxExecutor, roomID, actorID string) (*RoomProgram, error) {
// 	row := ex.QueryRow(ctx,
// 		`UPDATE room_programs SET
// 		    status           = 'running',
// 		    current_round    = 1,
// 		    current_phase    = 'focus',
// 		    phase_started_at = now(),
// 		    phase_ends_at    = now() + (focus_seconds * interval '1 second'),
// 		    started_by       = $2::uuid
// 		 WHERE room_id = $1::uuid AND status = 'draft'
// 		 RETURNING `+programColumns,
// 		roomID, actorID)
// 	return scanProgram(row) // ErrProgramNotFound if no draft row → mapped by caller
// }

// // AdvancePhase moves focus→break or break→focus→next round. Used by the
// // client when the timer hits zero, or by the server-side sweeper.
// func (r *Repository) AdvancePhase(ctx context.Context, ex pgxExecutor, roomID string) (*RoomProgram, error) {
// 	row := ex.QueryRow(ctx,
// 		`UPDATE room_programs SET
// 		    -- focus → break (stay in same round)
// 		    -- break → focus (increment round) OR completed if last round
// 		    current_phase = CASE
// 		        WHEN current_phase = 'focus' THEN 'break'
// 		        ELSE 'focus'
// 		    END,
// 		    current_round = CASE
// 		        WHEN current_phase = 'break' AND current_round >= total_rounds THEN current_round
// 		        WHEN current_phase = 'break' THEN current_round + 1
// 		        ELSE current_round
// 		    END,
// 		    status = CASE
// 		        WHEN current_phase = 'break' AND current_round >= total_rounds THEN 'completed'
// 		        ELSE status
// 		    END,
// 		    phase_started_at = now(),
// 		    phase_ends_at = CASE
// 		        WHEN current_phase = 'focus'
// 		          AND NOT (current_round >= total_rounds) -- not the final break
// 		        THEN now() + (break_seconds * interval '1 second')
// 		        WHEN current_phase = 'focus'           -- final break
// 		        THEN NULL
// 		        ELSE now() + (focus_seconds * interval '1 second')
// 		    END
// 		 WHERE room_id = $1::uuid AND status = 'running'
// 		 RETURNING `+programColumns,
// 		roomID)
// 	return scanProgram(row)
// }

// func (r *Repository) CancelProgram(ctx context.Context, ex pgxExecutor, roomID string) (*RoomProgram, error) {
// 	row := ex.QueryRow(ctx,
// 		`UPDATE room_programs SET
// 		    status = 'cancelled',
// 		    phase_started_at = NULL,
// 		    phase_ends_at = NULL
// 		 WHERE room_id = $1::uuid AND status IN ('draft', 'running')
// 		 RETURNING `+programColumns,
// 		roomID)
// 	return scanProgram(row)
// }

// // ResetProgram returns a completed/cancelled program to draft so it can be
// // re-run. Handy for "run this room again tomorrow".
// func (r *Repository) ResetProgram(ctx context.Context, ex pgxExecutor, roomID string) (*RoomProgram, error) {
// 	row := ex.QueryRow(ctx,
// 		`UPDATE room_programs SET
// 		    status = 'draft',
// 		    current_round = 0,
// 		    current_phase = 'focus',
// 		    phase_started_at = NULL,
// 		    phase_ends_at = NULL,
// 		    started_by = NULL
// 		 WHERE room_id = $1::uuid AND status IN ('completed', 'cancelled')
// 		 RETURNING `+programColumns,
// 		roomID)
// 	return scanProgram(row)
// }