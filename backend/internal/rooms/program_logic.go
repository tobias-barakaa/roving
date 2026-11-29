// internal/rooms/program_logic.go
// The timer's rules, with no database: every transition is a plain function of
// (program, now), so it can be tested directly.
//
// N rounds means N focus blocks and N-1 breaks: there is no break after the last one.
package rooms

import "time"

func (p *RoomProgram) phaseLength() time.Duration {
	if p.CurrentPhase == PhaseBreak {
		return time.Duration(p.BreakSeconds) * time.Second
	}
	return time.Duration(p.FocusSeconds) * time.Second
}

// beginPhase restarts the countdown of the current phase at `at`.
func (p *RoomProgram) beginPhase(at time.Time) {
	start, end := at, at.Add(p.phaseLength())
	p.PhaseStartedAt, p.PhaseEndsAt, p.PausedRemainingMs = &start, &end, nil
}

func (p *RoomProgram) stopClock() {
	p.PhaseStartedAt, p.PhaseEndsAt, p.PausedRemainingMs = nil, nil, nil
}

// next moves to the following phase, or completes the program.
func (p *RoomProgram) next(at time.Time) {
	switch {
	case p.CurrentPhase == PhaseFocus && p.CurrentRound >= p.TotalRounds:
		p.Status = ProgramCompleted
		p.stopClock()
		return
	case p.CurrentPhase == PhaseFocus && p.BreakSeconds > 0:
		p.CurrentPhase = PhaseBreak
	default: // end of a break, or breaks are turned off
		p.CurrentRound++
		p.CurrentPhase = PhaseFocus
	}
	p.beginPhase(at)
}

// CatchUp applies every phase that has ended by `now` and reports whether
// anything changed. Each phase starts where the previous one ended, so the
// timer does not drift even if nobody was looking.
func (p *RoomProgram) CatchUp(now time.Time) bool {
	changed := false
	for p.Status == ProgramRunning && p.PhaseEndsAt != nil && !p.PhaseEndsAt.After(now) {
		p.next(*p.PhaseEndsAt)
		changed = true
	}
	return changed
}

func (p *RoomProgram) Start(actorID string, now time.Time) error {
	switch p.Status {
	case ProgramDraft:
	case ProgramRunning, ProgramPaused:
		return ErrProgramRunning
	case ProgramCompleted:
		return ErrProgramCompleted
	default:
		return ErrProgramNotDraft
	}
	p.Status, p.CurrentRound, p.CurrentPhase, p.StartedBy = ProgramRunning, 1, PhaseFocus, &actorID
	p.beginPhase(now)
	return nil
}

func (p *RoomProgram) Pause(now time.Time) error {
	if p.Status != ProgramRunning || p.PhaseEndsAt == nil {
		return ErrProgramNotRunning
	}
	left := p.PhaseEndsAt.Sub(now).Milliseconds()
	if left < 0 {
		left = 0
	}
	p.Status, p.PausedRemainingMs, p.PhaseEndsAt = ProgramPaused, &left, nil
	return nil
}

func (p *RoomProgram) Resume(now time.Time) error {
	if p.Status != ProgramPaused || p.PausedRemainingMs == nil {
		return ErrProgramNotPaused
	}
	end := now.Add(time.Duration(*p.PausedRemainingMs) * time.Millisecond)
	p.Status, p.PhaseEndsAt, p.PausedRemainingMs = ProgramRunning, &end, nil
	return nil
}

// Skip ends the current phase now. A paused program stays paused, at the start
// of the next phase.
func (p *RoomProgram) Skip(now time.Time) error {
	if p.Status != ProgramRunning && p.Status != ProgramPaused {
		return ErrProgramNotRunning
	}
	wasPaused := p.Status == ProgramPaused
	p.next(now)
	if wasPaused && p.Status != ProgramCompleted {
		p.Status = ProgramRunning
		return p.Pause(now)
	}
	return nil
}

func (p *RoomProgram) Cancel() error {
	switch p.Status {
	case ProgramDraft, ProgramRunning, ProgramPaused:
		p.Status = ProgramCancelled
		p.stopClock()
		return nil
	default:
		return ErrProgramNotRunning
	}
}

// Reset returns to the beginning, keeping the configured durations.
func (p *RoomProgram) Reset() {
	p.Status, p.CurrentRound, p.CurrentPhase, p.StartedBy = ProgramDraft, 0, PhaseFocus, nil
	p.stopClock()
}
