// Package hook provides hydraulic lift side-effect emission for radial gates.
package hook

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lacsar712/cranesafe/internal/model"
)

var (
	ErrHookOverrun   = errors.New("hook: target overrun")
	ErrHookCancelled = errors.New("hook: operation cancelled")
	ErrHookArming    = errors.New("hook: arming failed")
)

// Emitter emits hook side effects when the gate FSM permits.
type Emitter interface {
	Emit(ctx context.Context, cmd model.HookCommand) error
}

// CountingEmitter records emissions for diagnostics.
type CountingEmitter struct {
	mu    sync.Mutex
	count int64
	last  model.HookCommand
}

// NewCountingEmitter creates a hook emitter.
func NewCountingEmitter(seed int64) *CountingEmitter {
	return &CountingEmitter{count: seed}
}

// Emit applies a hook pulse when context is live.
func (e *CountingEmitter) Emit(ctx context.Context, cmd model.HookCommand) error {
	select {
	case <-ctx.Done():
		return fmt.Errorf("hook emit: %w", ctx.Err())
	default:
	}
	if cmd.TargetKN <= 0 {
		return fmt.Errorf("hook emit: %w", ErrHookArming)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.count++
	e.last = cmd
	return nil
}

// Count returns emission count.
func (e *CountingEmitter) Count() int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.count
}

// LastCommand returns the most recent command copy.
func (e *CountingEmitter) LastCommand() model.HookCommand {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.last
}

// Controller drives hook lifecycle for slew operations.
type Controller struct {
	mu      sync.Mutex
	emitter Emitter
	maxKN   float64
	maxRate float64
	phase   model.HookPhase
	cycles  int64
	aborted atomic.Bool
}

// NewController builds a hook controller.
func NewController(em Emitter, maxKN, maxRate float64) *Controller {
	return &Controller{emitter: em, maxKN: maxKN, maxRate: maxRate, phase: model.HookIdle}
}

// Phase returns current hook phase.
func (c *Controller) Phase() model.HookPhase {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.phase
}

// Lift runs a hook cycle respecting context cancellation.
func (c *Controller) Lift(ctx context.Context, cmd model.HookCommand) (model.HookResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if cmd.TargetKN > c.maxKN {
		c.phase = model.HookAborted
		return model.HookResult{
			OperationID: cmd.OperationID, Phase: model.HookAborted,
			Message: "over max kn", CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("hook lift: %w", ErrHookOverrun)
	}

	select {
	case <-ctx.Done():
		c.phase = model.HookAborted
		return model.HookResult{
			OperationID: cmd.OperationID, Phase: model.HookAborted, Cancelled: true,
			Message: ctx.Err().Error(), CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("hook lift: %w", ErrHookCancelled)
	default:
	}

	c.phase = model.HookArming
	if c.emitter == nil {
		return model.HookResult{
			OperationID: cmd.OperationID, Phase: model.HookAborted,
			Message: "no emitter", CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("hook lift: %w", ErrHookArming)
	}

	c.phase = model.HookLifting
	if err := c.emitter.Emit(ctx, cmd); err != nil {
		c.phase = model.HookAborted
		return model.HookResult{
			OperationID: cmd.OperationID, Phase: model.HookAborted,
			Message: err.Error(), CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("hook lift emit: %w", err)
	}

	c.phase = model.HookHolding
	c.cycles++
	return model.HookResult{
		OperationID: cmd.OperationID, Phase: model.HookHolding,
		AppliedKN: cmd.TargetKN, Emitted: true, CompletedAt: time.Now().UTC(),
		Message: "ok",
	}, nil
}

// Abort forces aborted phase.
func (c *Controller) Abort() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.phase = model.HookAborted
	c.aborted.Store(true)
}

// Idle resets to idle.
func (c *Controller) Idle() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.phase = model.HookIdle
	c.aborted.Store(false)
}

// Cycles returns successful lift count.
func (c *Controller) Cycles() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cycles
}
