// Package boom balance helpers for slew routing.
package boom

import (
	"fmt"
	"math"

	"github.com/lacsar712/cranesafe/internal/model"
)

// BalanceReport summarizes crest level deviation across bays.
type BalanceReport struct {
	RigID       string
	WithinBand  bool
	MaxErrorM   float64
	OffBayCount int
	OffBays     []model.BayID
}

// AnalyzeBalance inspects bay map against deadband.
func AnalyzeBalance(snap model.BoomSnapshot, deadbandM float64) BalanceReport {
	r := BalanceReport{RigID: snap.RigID, WithinBand: true}
	for id, b := range snap.Bays {
		errM := model.BalanceErrorM(b)
		absM := math.Abs(errM)
		if absM > r.MaxErrorM {
			r.MaxErrorM = absM
		}
		if !model.WithinDeadband(b, deadbandM) {
			r.WithinBand = false
			r.OffBayCount++
			r.OffBays = append(r.OffBays, id)
		}
	}
	return r
}

// RoutingHint suggests which bay should lead slew given imbalance.
func RoutingHint(snap model.BoomSnapshot) (model.BayID, error) {
	if len(snap.Bays) == 0 {
		return "", fmt.Errorf("boom routing: no bays")
	}
	var highest model.BayID
	var maxM float64
	for id, b := range snap.Bays {
		if b.MeanM > maxM {
			maxM = b.MeanM
			highest = id
		}
	}
	return highest, nil
}

// CloneBayMap returns a deep copy of bay levels.
func CloneBayMap(in map[model.BayID]model.BayLevel) map[model.BayID]model.BayLevel {
	out := make(map[model.BayID]model.BayLevel, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
