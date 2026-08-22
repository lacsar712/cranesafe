package interlock_test

import (
	"testing"

	"github.com/lacsar712/cranesafe/internal/interlock"
	"github.com/lacsar712/cranesafe/internal/model"
)

func TestEStopDenies(t *testing.T) {
	g := interlock.NewCounters(true)
	g.SetEStop(true)
	snap := model.BoomSnapshot{
		Bays: map[model.BayID]model.BayLevel{
			"left": {BayID: "left", MeanM: 142.5, SetpointM: 142.5, SensorN: 1},
		},
	}
	d := g.Evaluate(snap, 0.15, true)
	if d.Allowed {
		t.Fatal("estop should deny")
	}
	if d.Code != "ESTOP" {
		t.Fatalf("code=%s", d.Code)
	}
}

func TestExplainDenied(t *testing.T) {
	msg := interlock.Explain(model.InterlockDecision{Allowed: false, Code: "POWER", Reasons: []string{"offline"}})
	if msg == "" {
		t.Fatal("empty explain")
	}
}
