// Package crane coordinates exclusive slew leases with defer-safe locking.
package crane

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/cranesafe/internal/hook"
	"github.com/lacsar712/cranesafe/internal/model"
)

type Coordinator struct {
	mu      sync.Mutex
	lease   *model.OperationLease
	ttl     time.Duration
	hook   *hook.Controller
	crane   *Service
	outlet  string
	lastErr string
	cycles  int
	holds   int
}

func NewCoordinator(ttl time.Duration, h *hook.Controller, craneSvc *Service, outlet string) *Coordinator {
	return &Coordinator{ttl: ttl, hook: h, crane: craneSvc, outlet: outlet}
}

func (c *Coordinator) RunSlew(ctx context.Context, cmd model.HookCommand, flowCMS, headM float64) (model.HookResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.holds++

	if err := c.ensureLeaseLocked(cmd.OperationID, cmd.Operator, time.Now().UTC()); err != nil {
		c.lastErr = err.Error()
		return model.HookResult{OperationID: cmd.OperationID, Phase: model.HookAborted, Message: err.Error()}, err
	}

	select {
	case <-ctx.Done():
		c.clearLeaseLocked()
		c.lastErr = ctx.Err().Error()
		return model.HookResult{
			OperationID: cmd.OperationID, Phase: model.HookAborted, Cancelled: true,
			Message: "estop before crane", CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("slew cancelled: %w", ctx.Err())
	default:
	}

	if c.crane != nil {
		_, err := c.crane.EnsureDelivery(ctx, model.CraneRequest{
			RigID: "", OutletID: c.outlet, FlowCMS: flowCMS, HeadM: headM,
		})
		if err != nil {
			c.clearLeaseLocked()
			c.lastErr = err.Error()
			return model.HookResult{
				OperationID: cmd.OperationID, Phase: model.HookAborted, Message: err.Error(),
				CompletedAt: time.Now().UTC(),
			}, fmt.Errorf("slew crane precheck: %w", err)
		}
	}

	res, err := c.hook.Lift(ctx, cmd)
	if err != nil {
		c.clearLeaseLocked()
		c.lastErr = err.Error()
		return res, err
	}
	c.cycles++
	c.clearLeaseLocked()
	return res, nil
}

func (c *Coordinator) TryBusy() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lease != nil && time.Now().Before(c.lease.Expires)
}

func (c *Coordinator) LastError() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastErr
}

func (c *Coordinator) Cycles() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cycles
}

func (c *Coordinator) ensureLeaseLocked(id model.OperationID, holder string, now time.Time) error {
	if c.lease != nil && now.Before(c.lease.Expires) && c.lease.OperationID != id {
		return fmt.Errorf("operation lease held by %s until %s", c.lease.Holder, c.lease.Expires.Format(time.RFC3339))
	}
	if holder == "" {
		holder = "system"
	}
	c.lease = &model.OperationLease{
		OperationID: id, Holder: holder, Acquired: now, Expires: now.Add(c.ttl),
	}
	return nil
}

func (c *Coordinator) clearLeaseLocked() { c.lease = nil }

func (c *Coordinator) ForceExpire() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lease = nil
}
