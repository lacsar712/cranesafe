// Package fsm implements radial gate FSM with hook side effects.
package fsm

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/cranesafe/internal/hook"
	"github.com/lacsar712/cranesafe/internal/model"
)

var allowed = map[model.CounterPhase]map[model.CounterPhase]bool{
	model.CounterIdle:    {model.CounterOpening: true, model.CounterFault: true},
	model.CounterClosed:  {model.CounterOpening: true, model.CounterFault: true},
	model.CounterOpening: {model.CounterOpen: true, model.CounterFault: true, model.CounterClosed: true},
	model.CounterOpen:    {model.CounterClosing: true, model.CounterFault: true},
	model.CounterClosing: {model.CounterClosed: true, model.CounterFault: true},
	model.CounterFault:   {model.CounterClosed: true, model.CounterIdle: true},
}

var hookOnTransition = map[model.CounterPhase]map[model.CounterPhase]bool{
	model.CounterClosed:  {model.CounterOpening: true},
	model.CounterOpening: {model.CounterOpen: true},
	model.CounterOpen:    {model.CounterClosing: true},
	model.CounterClosing: {model.CounterClosed: true},
}

type Machine struct {
	mu      sync.Mutex
	gateID  model.CounterID
	phase   model.CounterPhase
	emitter hook.Emitter
	history []string
}

func NewMachine(gateID model.CounterID, emitter hook.Emitter) *Machine {
	return &Machine{gateID: gateID, phase: model.CounterClosed, emitter: emitter}
}

func (m *Machine) Phase() model.CounterPhase {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.phase
}

func CanTransition(from, to model.CounterPhase) bool {
	next, ok := allowed[from]
	if !ok {
		return false
	}
	return next[to]
}

func (m *Machine) Transition(ctx context.Context, req model.CounterTransitionRequest) (model.CounterTransitionResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if req.CounterID != "" && req.CounterID != m.gateID {
		return model.CounterTransitionResult{CounterID: m.gateID, Phase: m.phase, Accepted: false, Reason: "gate id mismatch"},
			fmt.Errorf("gate id mismatch")
	}
	from := m.phase
	to := req.To
	if req.From != "" && req.From != from {
		return model.CounterTransitionResult{CounterID: m.gateID, Phase: m.phase, Accepted: false,
			Reason: fmt.Sprintf("expected from=%s have=%s", req.From, from)}, fmt.Errorf("from-phase mismatch")
	}
	if from == to {
		return model.CounterTransitionResult{CounterID: m.gateID, Phase: m.phase, Accepted: true, Reason: "noop"}, nil
	}
	if !CanTransition(from, to) {
		m.history = append(m.history, fmt.Sprintf("reject %s->%s", from, to))
		return model.CounterTransitionResult{CounterID: m.gateID, Phase: m.phase, Accepted: false, HookEmitted: false,
			Reason: fmt.Sprintf("illegal transition %s -> %s", from, to)},
			fmt.Errorf("illegal gate transition %s -> %s", from, to)
	}

	shouldHook := hookOnTransition[from][to]
	emitted := false
	if shouldHook && m.emitter != nil {
		cmd := model.HookCommand{
			OperationID: model.OperationID(fmt.Sprintf("gate-%s-%s", m.gateID, to)),
			TargetKN: 800, StrokeMM: 15, RateMMPerS: 2, IssuedAt: time.Now().UTC(), Operator: req.Operator,
		}
		if cmd.Operator == "" {
			cmd.Operator = "gate-fsm"
		}
		if err := m.emitter.Emit(ctx, cmd); err != nil {
			return model.CounterTransitionResult{CounterID: m.gateID, Phase: m.phase, Accepted: false, Reason: err.Error()}, err
		}
		emitted = true
	}

	m.phase = to
	m.history = append(m.history, fmt.Sprintf("%s->%s hook=%v", from, to, emitted))
	return model.CounterTransitionResult{CounterID: m.gateID, Phase: m.phase, Accepted: true, HookEmitted: emitted, Reason: "ok"}, nil
}

func (m *Machine) History() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.history))
	copy(out, m.history)
	return out
}

func (m *Machine) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.phase = model.CounterClosed
}

func (m *Machine) SetCounterID(id model.CounterID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.gateID = id
	m.phase = model.CounterClosed
}
