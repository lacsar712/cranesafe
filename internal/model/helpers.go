// Package model helpers for boom level balance checks.
package model

import "math"

// WithinDeadband reports whether zone mean is within setpoint deadband.
func WithinDeadband(b BayLevel, deadbandM float64) bool {
	if b.SensorN == 0 {
		return false
	}
	return math.Abs(b.MeanM-b.SetpointM) <= deadbandM
}

// BalanceErrorM returns signed deviation from setpoint in meters.
func BalanceErrorM(b BayLevel) float64 {
	return b.MeanM - b.SetpointM
}

// CloneBoomSnapshot returns a deep copy of a boom snapshot.
func CloneBoomSnapshot(s BoomSnapshot) BoomSnapshot {
	out := BoomSnapshot{
		CapturedAt: s.CapturedAt,
		Mode:       s.Mode,
		RigID:      s.RigID,
		Bays:       make(map[BayID]BayLevel, len(s.Bays)),
	}
	for id, b := range s.Bays {
		out.Bays[id] = b
	}
	return out
}

// CloneAlarmEvents returns a shallow copy slice of alarms.
func CloneAlarmEvents(in []AlarmEvent) []AlarmEvent {
	if len(in) == 0 {
		return nil
	}
	out := make([]AlarmEvent, len(in))
	copy(out, in)
	return out
}
