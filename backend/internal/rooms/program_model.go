// internal/rooms/program_model.go
package rooms

import (
	"errors"
	"fmt"
	"time"
)

var (
	ErrProgramNotFound      = errors.New("room program not found")
	ErrProgramAlreadyExists = errors.New("room already has a program")
	ErrProgramNotRunning    = errors.New("program is not running")
	ErrProgramNotPaused     = errors.New("program is not paused")
	ErrProgramNotDraft      = errors.New("program is not in draft state")
	ErrProgramRunning       = errors.New("program is already running")
	ErrProgramCompleted     = errors.New("program is already completed")
	ErrProgramHostOnly      = errors.New("only the room host can control the program")
	ErrProgramPhaseNotEnded = errors.New("current phase has not ended")
	ErrInvalidProgram       = errors.New("invalid room program configuration")
)

const (
	PhaseFocus = "focus"
	PhaseBreak = "break"

	ProgramDraft     = "draft"
	ProgramRunning   = "running"
	ProgramPaused    = "paused"
	ProgramCompleted = "completed"
	ProgramCancelled = "cancelled"
)

// ProgramConfig is the configuration supplied when creating a program.
type ProgramConfig struct {
	TotalRounds  int `json:"totalRounds" binding:"required,min=1,max=20"`
	FocusSeconds int `json:"focusSeconds" binding:"required,min=60,max=14400"`
	BreakSeconds int `json:"breakSeconds" binding:"min=0,max=3600"`
}

// Validate checks program configuration independently of HTTP binding.
func (c ProgramConfig) Validate() error {
	if c.TotalRounds < 1 || c.TotalRounds > 20 {
		return fmt.Errorf("%w: totalRounds must be between 1 and 20", ErrInvalidProgram)
	}
	if c.FocusSeconds < 60 || c.FocusSeconds > 14400 {
		return fmt.Errorf("%w: focusSeconds must be between 60 and 14400", ErrInvalidProgram)
	}
	if c.BreakSeconds < 0 || c.BreakSeconds > 3600 {
		return fmt.Errorf("%w: breakSeconds must be between 0 and 3600", ErrInvalidProgram)
	}
	return nil
}

// RoomProgram mirrors a row in room_programs.
type RoomProgram struct {
	ID                string
	RoomID            string
	TotalRounds       int
	FocusSeconds      int
	BreakSeconds      int
	CurrentRound      int
	CurrentPhase      string
	Status            string
	PhaseStartedAt    *time.Time
	PhaseEndsAt       *time.Time
	PausedRemainingMs *int64
	StartedBy         *string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// // internal/rooms/program_model.go
// package rooms

// import (
// 	"errors"
// 	"fmt"
// 	"time"
// )

// var (
// 	ErrProgramNotFound      = errors.New("room program not found")
// 	ErrProgramAlreadyExists = errors.New("room already has a program")
// 	ErrProgramNotRunning    = errors.New("program is not running")
// 	ErrProgramNotDraft      = errors.New("program is not in draft state")
// 	ErrProgramRunning       = errors.New("program is already running")
// 	ErrProgramCompleted     = errors.New("program is already completed")
// 	ErrProgramHostOnly      = errors.New("only the room host can control the program")
// 	ErrProgramPhaseNotEnded = errors.New("current phase has not ended")
// 	ErrInvalidProgram       = errors.New("invalid room program configuration")
// )

// const (
// 	PhaseFocus = "focus"
// 	PhaseBreak = "break"

// 	ProgramDraft     = "draft"
// 	ProgramRunning   = "running"
// 	ProgramCompleted = "completed"
// 	ProgramCancelled = "cancelled"
// )

// // ProgramConfig is the configuration supplied when creating a program.
// type ProgramConfig struct {
// 	TotalRounds  int `json:"totalRounds" binding:"required,min=1,max=20"`
// 	FocusSeconds int `json:"focusSeconds" binding:"required,min=60,max=14400"`
// 	BreakSeconds int `json:"breakSeconds" binding:"min=0,max=3600"`
// }

// // Validate checks program configuration independently of HTTP binding.
// func (c ProgramConfig) Validate() error {
// 	if c.TotalRounds < 1 || c.TotalRounds > 20 {
// 		return fmt.Errorf("%w: totalRounds must be between 1 and 20", ErrInvalidProgram)
// 	}

// 	if c.FocusSeconds < 60 || c.FocusSeconds > 14400 {
// 		return fmt.Errorf("%w: focusSeconds must be between 60 and 14400", ErrInvalidProgram)
// 	}

// 	if c.BreakSeconds < 0 || c.BreakSeconds > 3600 {
// 		return fmt.Errorf("%w: breakSeconds must be between 0 and 3600", ErrInvalidProgram)
// 	}

// 	return nil
// }

// // RoomProgram mirrors a row in room_programs.
// type RoomProgram struct {
// 	ID             string
// 	RoomID         string
// 	TotalRounds    int
// 	FocusSeconds   int
// 	BreakSeconds   int
// 	CurrentRound   int
// 	CurrentPhase   string
// 	Status         string
// 	PhaseStartedAt *time.Time
// 	PhaseEndsAt    *time.Time
// 	StartedBy      *string
// 	CreatedAt      time.Time
// 	UpdatedAt      time.Time
// }
