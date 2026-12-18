package media

import "time"

// Escalator tracks one uninterrupted decoder stall. The zero value is
// ready for use, including when embedded in a newly created video pipe.
type Escalator struct {
	start time.Time
	stage Escalate
}

type Escalate uint8

const (
	EscalateNone Escalate = iota
	EscalateLowerTarget
	EscalateRebuild
)

func NewEscalator() Escalator               { return Escalator{} }
func (e Escalator) StalledSince() time.Time { return e.start }

func (e *Escalator) Observe(stuck bool, at time.Time) (action Escalate, next time.Time) {
	if !stuck {
		*e = Escalator{}
		return
	}
	if e.start.IsZero() {
		e.start = at
	}
	if e.stage == EscalateRebuild {
		return
	}
	reopen := e.start.Add(12 * time.Second)
	if !at.Before(reopen) {
		e.stage = EscalateRebuild
		return e.stage, time.Time{}
	}
	if e.stage == EscalateLowerTarget {
		return EscalateNone, reopen
	}
	reduce := e.start.Add(4 * time.Second)
	if at.Before(reduce) {
		return EscalateNone, reduce
	}
	e.stage = EscalateLowerTarget
	return e.stage, reopen
}
