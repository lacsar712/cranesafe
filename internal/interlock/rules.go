// Package interlock evaluates pre-slew slew safety gates.
package interlock

import (
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/cranesafe/internal/model"
)

type Counters struct {
	mu            sync.RWMutex
	estop         bool
	trashRackClear bool
	servoReady    bool
	powerOK       bool
	craneOK       bool
	strict        bool
	lastEval      time.Time
	lastDecision  model.InterlockDecision
}

func NewCounters(strict bool) *Counters {
	return &Counters{trashRackClear: true, servoReady: true, powerOK: true, craneOK: true, strict: strict}
}

func (g *Counters) SetEStop(v bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.estop = v
}

func (g *Counters) EStop() bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.estop
}

func (g *Counters) SetTrashRackClear(v bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.trashRackClear = v
}

func (g *Counters) SetServoReady(v bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.servoReady = v
}

func (g *Counters) SetPowerOK(v bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.powerOK = v
}

func (g *Counters) SetCraneOK(v bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.craneOK = v
}

func (g *Counters) Evaluate(snap model.BoomSnapshot, deadbandM float64, craneHealthy bool) model.InterlockDecision {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.lastEval = time.Now().UTC()
	d := model.InterlockDecision{Allowed: true, Code: "OK"}

	if g.estop {
		d.Allowed = false
		d.Code = "ESTOP"
		d.Reasons = append(d.Reasons, "emergency stop latched")
	}
	if !g.powerOK {
		d.Allowed = false
		d.Code = "POWER"
		d.Reasons = append(d.Reasons, "main hook power not ready")
	}
	if !g.servoReady {
		d.Allowed = false
		d.Code = "SERVO"
		d.Reasons = append(d.Reasons, "radial gate servo not ready")
	}
	if g.strict && !g.trashRackClear {
		d.Allowed = false
		d.Code = "TRASH_RACK"
		d.Reasons = append(d.Reasons, "trash rack blocked")
	}
	if g.strict && !g.craneOK {
		d.Allowed = false
		d.Code = "FLUSH"
		d.Reasons = append(d.Reasons, "bottom outlet crane not ready")
	}
	if !craneHealthy {
		d.Allowed = false
		d.Code = "FLUSH_HEALTH"
		d.Reasons = append(d.Reasons, "crane circuit unhealthy")
	}
	if snap.Mode == model.DutyModeEStop {
		d.Allowed = false
		d.Code = "DAM_ESTOP"
		d.Reasons = append(d.Reasons, "dam mode estop")
	}
	for id, b := range snap.Bays {
		if b.SensorN == 0 {
			d.Allowed = false
			d.Code = "SENSOR"
			d.Reasons = append(d.Reasons, fmt.Sprintf("bay %s has no sensors", id))
			continue
		}
		if !model.WithinDeadband(b, deadbandM) {
			d.Allowed = false
			d.Code = "LEVEL"
			d.Reasons = append(d.Reasons, fmt.Sprintf("bay %s off setpoint by %.2fm", id, model.BalanceErrorM(b)))
		}
	}
	if len(snap.Bays) == 0 {
		d.Allowed = false
		d.Code = "EMPTY"
		d.Reasons = append(d.Reasons, "no boom bays available")
	}
	g.lastDecision = d
	return d
}

func (g *Counters) LastDecision() model.InterlockDecision {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.lastDecision
}

func (g *Counters) SnapshotCounters() map[string]bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return map[string]bool{
		"estop": g.estop, "trashRackClear": g.trashRackClear, "servoReady": g.servoReady,
		"powerOK": g.powerOK, "craneOK": g.craneOK, "strict": g.strict,
	}
}
