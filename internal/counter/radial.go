// Package gate tracks radial gate leaf position and limits.
package gate

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/cranesafe/internal/model"
)

var (
	ErrLimitLow      = errors.New("gate: lower limit reached")
	ErrLimitHigh     = errors.New("gate: upper limit reached")
	ErrPositionStale = errors.New("gate: position stale")
)

type MomentCell struct {
	mu         sync.RWMutex
	id         model.CounterID
	position   model.CounterPosition
	staleAfter time.Duration
}

func NewMomentCell(id model.CounterID, staleAfter time.Duration) *MomentCell {
	return &MomentCell{
		id: id,
		position: model.CounterPosition{CounterID: id, OpenPct: 0, LimitLow: true, UpdatedAt: time.Now().UTC()},
		staleAfter: staleAfter,
	}
}

func (r *MomentCell) ID() model.CounterID {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.id
}

func (r *MomentCell) UpdateOpenPct(pct float64, at time.Time) error {
	if pct < 0 || pct > 100 {
		return fmt.Errorf("gate update: open pct out of range")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.position.OpenPct = pct
	r.position.LimitLow = pct <= 0.5
	r.position.LimitHigh = pct >= 99.5
	r.position.UpdatedAt = at
	return nil
}

func (r *MomentCell) Position() model.CounterPosition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.position
}

func (r *MomentCell) CheckLimits(opening bool) error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if opening && r.position.LimitHigh {
		return fmt.Errorf("gate limits: %w", ErrLimitHigh)
	}
	if !opening && r.position.LimitLow {
		return fmt.Errorf("gate limits: %w", ErrLimitLow)
	}
	return nil
}

func (r *MomentCell) IsStale(now time.Time) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return now.Sub(r.position.UpdatedAt) > r.staleAfter
}

func (r *MomentCell) SnapshotPosition() model.CounterPosition {
	return r.Position()
}
