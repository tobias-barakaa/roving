// internal/rooms/program_service.go
// Reading the program is open to anyone who may enter the room; controlling it
// is for the room host, the room's creator, or a group admin/owner.
//
// There is no background worker: whoever reads the program first after a phase
// ends moves it forward (see CatchUp), and every open room polls it.
package rooms

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ProgramView is a program plus what the caller needs to draw it.
type ProgramView struct {
	Program    *RoomProgram // nil when the room has none yet
	CanControl bool
	Now        time.Time // server clock
}

// SkipTarget names the phase the caller saw, so a double click (or two hosts)
// cannot skip two phases.
type SkipTarget struct {
	Round int    `json:"round" binding:"required,min=1"`
	Phase string `json:"phase" binding:"required,oneof=focus break"`
}

func (s *Service) canControlProgram(ctx context.Context, ex pgxExecutor, groupRole GroupRole, groupID, roomID, userID string) (bool, error) {
	if groupRole >= GroupRoleAdmin {
		return true, nil
	}
	room, err := s.repo.GetByIDGroup(ctx, ex, roomID, groupID)
	if err != nil {
		return false, err
	}
	if room.CreatedBy == userID {
		return true, nil
	}
	m, err := s.repo.GetRoomMembership(ctx, ex, roomID, userID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return m.Status == "active" && m.Role == RoomRoleHost, nil
}

// withProgram runs fn in a transaction after the access checks.
func (s *Service) withProgram(ctx context.Context, actorID, groupID, roomID string, needControl bool,
	fn func(tx pgx.Tx, view *ProgramView) error) (*ProgramView, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	groupRole, err := s.requireRoomAccess(ctx, tx, groupID, roomID, actorID)
	if err != nil {
		return nil, err
	}
	view := &ProgramView{}
	if view.CanControl, err = s.canControlProgram(ctx, tx, groupRole, groupID, roomID, actorID); err != nil {
		return nil, err
	}
	if needControl && !view.CanControl {
		return nil, ErrNotHost
	}
	if err := fn(tx, view); err != nil {
		return nil, err
	}
	if view.Now.IsZero() {
		view.Now = time.Now()
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return view, nil
}

// transition locks the program, brings it up to date, applies change and saves.
func (s *Service) transition(ctx context.Context, actorID, groupID, roomID string,
	change func(p *RoomProgram, now time.Time) error) (*ProgramView, error) {
	return s.withProgram(ctx, actorID, groupID, roomID, true, func(tx pgx.Tx, view *ProgramView) error {
		p, now, err := s.repo.LockProgram(ctx, tx, roomID)
		if err != nil {
			return err
		}
		p.CatchUp(now)
		if err := change(p, now); err != nil {
			return err
		}
		view.Program, view.Now = p, now
		return s.repo.SaveProgramState(ctx, tx, p)
	})
}

func (s *Service) GetProgram(ctx context.Context, actorID, groupID, roomID string) (*ProgramView, error) {
	return s.withProgram(ctx, actorID, groupID, roomID, false, func(tx pgx.Tx, view *ProgramView) error {
		p, now, err := s.repo.LockProgram(ctx, tx, roomID)
		if errors.Is(err, ErrProgramNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		view.Program, view.Now = p, now
		if p.CatchUp(now) {
			return s.repo.SaveProgramState(ctx, tx, p)
		}
		return nil
	})
}

// ConfigureProgram sets durations. Refused while a program is running or paused.
func (s *Service) ConfigureProgram(ctx context.Context, actorID, groupID, roomID string, cfg ProgramConfig) (*ProgramView, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return s.withProgram(ctx, actorID, groupID, roomID, true, func(tx pgx.Tx, view *ProgramView) error {
		// A program that has quietly finished must not count as still running.
		old, now, err := s.repo.LockProgram(ctx, tx, roomID)
		if err == nil && old.CatchUp(now) {
			err = s.repo.SaveProgramState(ctx, tx, old)
		}
		if err != nil && !errors.Is(err, ErrProgramNotFound) {
			return err
		}
		p, err := s.repo.UpsertProgramConfig(ctx, tx, roomID, cfg)
		if errors.Is(err, ErrProgramNotFound) {
			return ErrProgramRunning
		}
		view.Program = p
		return err
	})
}

func (s *Service) StartProgram(ctx context.Context, actorID, groupID, roomID string) (*ProgramView, error) {
	return s.transition(ctx, actorID, groupID, roomID, func(p *RoomProgram, now time.Time) error {
		return p.Start(actorID, now)
	})
}

func (s *Service) PauseProgram(ctx context.Context, actorID, groupID, roomID string) (*ProgramView, error) {
	return s.transition(ctx, actorID, groupID, roomID, func(p *RoomProgram, now time.Time) error {
		return p.Pause(now)
	})
}

func (s *Service) ResumeProgram(ctx context.Context, actorID, groupID, roomID string) (*ProgramView, error) {
	return s.transition(ctx, actorID, groupID, roomID, func(p *RoomProgram, now time.Time) error {
		return p.Resume(now)
	})
}

func (s *Service) SkipPhase(ctx context.Context, actorID, groupID, roomID string, seen SkipTarget) (*ProgramView, error) {
	return s.transition(ctx, actorID, groupID, roomID, func(p *RoomProgram, now time.Time) error {
		if p.CurrentRound != seen.Round || p.CurrentPhase != seen.Phase {
			return nil // already moved on: nothing to do
		}
		return p.Skip(now)
	})
}

func (s *Service) CancelProgram(ctx context.Context, actorID, groupID, roomID string) (*ProgramView, error) {
	return s.transition(ctx, actorID, groupID, roomID, func(p *RoomProgram, _ time.Time) error {
		return p.Cancel()
	})
}

func (s *Service) ResetProgram(ctx context.Context, actorID, groupID, roomID string) (*ProgramView, error) {
	return s.transition(ctx, actorID, groupID, roomID, func(p *RoomProgram, _ time.Time) error {
		p.Reset()
		return nil
	})
}


// // internal/rooms/program_service.go
// package rooms

// import (
// 	"context"
// 	"errors"
// 	"fmt"

// 	"github.com/jackc/pgx/v5"
// 	"github.com/jackc/pgx/v5/pgxpool"
// )

// func (s *Service) GetProgram(ctx context.Context, actorID, groupID, roomID string) (*RoomProgram, error) {
// 	if _, err := s.requireRoomAccess(ctx, s.db, groupID, roomID, actorID); err != nil {
// 		return nil, err
// 	}
// 	p, err := s.repo.GetProgramByRoomID(ctx, s.db, roomID)
// 	if errors.Is(err, ErrProgramNotFound) {
// 		return nil, ErrProgramNotFound
// 	}
// 	return p, err
// }




// // StartProgram: any room host (or group admin+) can start. Requires access too.
// func (s *Service) StartProgram(ctx context.Context, actorID, groupID, roomID string) (*RoomProgram, error) {
// 	tx, err := s.db.Begin(ctx)
// 	if err != nil {
// 		return nil, err
// 	}
// 	defer tx.Rollback(ctx)

// 	if _, err := s.requireRoomWriteAccess(ctx, tx, groupID, roomID, actorID); err != nil {
// 		return nil, err
// 	}
// 	p, err := s.repo.StartProgram(ctx, tx, roomID, actorID)
// 	if errors.Is(err, ErrProgramNotFound) {
// 		// Either no program row or it's not draft. Distinguish for a clean 409.
// 		existing, gerr := s.repo.GetProgramByRoomID(ctx, tx, roomID)
// 		if errors.Is(gerr, ErrProgramNotFound) {
// 			return nil, ErrProgramNotFound
// 		}
// 		if gerr != nil {
// 			return nil, gerr
// 		}
// 		if existing.Status == ProgramRunning {
// 			return nil, ErrProgramRunning
// 		}
// 		if existing.Status == ProgramCompleted {
// 			return nil, ErrProgramCompleted
// 		}
// 		return nil, ErrProgramNotDraft
// 	}
// 	if err != nil {
// 		return nil, err
// 	}
// 	if err := tx.Commit(ctx); err != nil {
// 		return nil, err
// 	}
// 	return p, nil
// }

// func (s *Service) AdvanceProgram(ctx context.Context, actorID, groupID, roomID string) (*RoomProgram, error) {
// 	tx, err := s.db.Begin(ctx)
// 	if err != nil {
// 		return nil, err
// 	}
// 	defer tx.Rollback(ctx)

// 	if _, err := s.requireRoomWriteAccess(ctx, tx, groupID, roomID, actorID); err != nil {
// 		return nil, err
// 	}
// 	p, err := s.repo.AdvancePhase(ctx, tx, roomID)
// 	if errors.Is(err, ErrProgramNotFound) {
// 		existing, gerr := s.repo.GetProgramByRoomID(ctx, tx, roomID)
// 		if errors.Is(gerr, ErrProgramNotFound) {
// 			return nil, ErrProgramNotFound
// 		}
// 		if gerr != nil {
// 			return nil, gerr
// 		}
// 		switch existing.Status {
// 		case ProgramCompleted:
// 			return nil, ErrProgramCompleted
// 		case ProgramDraft:
// 			return nil, ErrProgramNotRunning
// 		default:
// 			return nil, ErrProgramNotRunning
// 		}
// 	}
// 	if err != nil {
// 		return nil, err
// 	}
// 	if err := tx.Commit(ctx); err != nil {
// 		return nil, err
// 	}
// 	return p, nil
// }

// func (s *Service) CancelProgram(ctx context.Context, actorID, groupID, roomID string) (*RoomProgram, error) {
// 	tx, err := s.db.Begin(ctx)
// 	if err != nil {
// 		return nil, err
// 	}
// 	defer tx.Rollback(ctx)

// 	if _, err := s.requireRoomWriteAccess(ctx, tx, groupID, roomID, actorID); err != nil {
// 		return nil, err
// 	}
// 	p, err := s.repo.CancelProgram(ctx, tx, roomID)
// 	if errors.Is(err, ErrProgramNotFound) {
// 		return nil, ErrProgramNotRunning
// 	}
// 	if err != nil {
// 		return nil, err
// 	}
// 	if err := tx.Commit(ctx); err != nil {
// 		return nil, err
// 	}
// 	return p, nil
// }

// func (s *Service) ResetProgram(ctx context.Context, actorID, groupID, roomID string) (*RoomProgram, error) {
// 	tx, err := s.db.Begin(ctx)
// 	if err != nil {
// 		return nil, err
// 	}
// 	defer tx.Rollback(ctx)

// 	if _, err := s.requireRoomWriteAccess(ctx, tx, groupID, roomID, actorID); err != nil {
// 		return nil, err
// 	}
// 	p, err := s.repo.ResetProgram(ctx, tx, roomID)
// 	if errors.Is(err, ErrProgramNotFound) {
// 		return nil, ErrProgramNotRunning
// 	}
// 	if err != nil {
// 		return nil, err
// 	}
// 	if err := tx.Commit(ctx); err != nil {
// 		return nil, err
// 	}
// 	return p, nil
// }

// // SweepExpiredPhases is the server-authoritative safety net. Call it from
// // your RunGenerator-style worker (or a 15s ticker). It advances any running
// // program whose phase_ends_at has passed. Idempotent-ish: a phase already
// // advanced by the client simply won't match the WHERE.
// //
// // Add a repository method:
// //   AdvanceExpired(ctx, ex) ([]RoomProgram, error) → SELECT ids WHERE running
// //   AND phase_ends_at <= now(), then loop AdvancePhase per room.
// func (s *Service) SweepExpiredPrograms(ctx context.Context) error {
// 	rows, err := s.db.Query(ctx,
// 		`SELECT room_id::text FROM room_programs
// 		  WHERE status = 'running' AND phase_ends_at IS NOT NULL AND phase_ends_at <= now()
// 		  LIMIT 100`)
// 	if err != nil {
// 		return err
// 	}
// 	var ids []string
// 	for rows.Next() {
// 		var id string
// 		if err := rows.Scan(&id); err != nil {
// 			rows.Close()
// 			return err
// 		}
// 		ids = append(ids, id)
// 	}
// 	rows.Close()

// 	for _, id := range ids {
// 		tx, err := s.db.Begin(ctx)
// 		if err != nil {
// 			return err
// 		}
// 		if _, err := s.repo.AdvancePhase(ctx, tx, id); err != nil {
// 			tx.Rollback(ctx)
// 			// advance only fires when status='running'; race with client is safe
// 			continue
// 		}
// 		if err := tx.Commit(ctx); err != nil {
// 			return err
// 		}
// 	}
// 	return nil
// }

// // suppress unused import if you paste only part
// var _ = pgx.ErrNoRows
// var _ = pgxpool.Pool{}
// var _ = fmt.Sprintf