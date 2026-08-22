package fsm_test

import (
	"context"
	"testing"

	"github.com/lacsar712/cranesafe/internal/fsm"
	"github.com/lacsar712/cranesafe/internal/hook"
	"github.com/lacsar712/cranesafe/internal/model"
)

func TestIllegalTransitionNoHook(t *testing.T) {
	em := hook.NewCountingEmitter(0)
	m := fsm.NewMachine("G1", em)
	_, err := m.Transition(context.Background(), model.CounterTransitionRequest{To: model.CounterOpen})
	if err == nil {
		t.Fatal("expected illegal transition error")
	}
	if em.Count() != 0 {
		t.Fatalf("hook emitted on illegal transition, count=%d", em.Count())
	}
}

func TestLegalOpeningEmitsHook(t *testing.T) {
	em := hook.NewCountingEmitter(0)
	m := fsm.NewMachine("G1", em)
	res, err := m.Transition(context.Background(), model.CounterTransitionRequest{To: model.CounterOpening})
	if err != nil {
		t.Fatal(err)
	}
	if !res.HookEmitted {
		t.Fatal("expected hook on closed->opening")
	}
	if em.Count() != 1 {
		t.Fatalf("count=%d", em.Count())
	}
}

func TestTransitionHonorsCancel(t *testing.T) {
	em := hook.NewCountingEmitter(0)
	m := fsm.NewMachine("G1", em)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := m.Transition(ctx, model.CounterTransitionRequest{To: model.CounterOpening})
	if err == nil {
		t.Fatal("expected cancel error")
	}
	if em.Count() != 0 {
		t.Fatalf("hook emitted after cancel, count=%d", em.Count())
	}
}
