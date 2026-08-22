// Package model event tags for journal and telemetry.
package model

import "fmt"

// EventKind classifies slew plant events.
type EventKind string

const (
	EventLevelIngest   EventKind = "level_ingest"
	EventCounterTransit   EventKind = "gate_transit"
	EventSlew     EventKind = "slew"
	EventCrane         EventKind = "crane"
	EventInterlockDeny EventKind = "interlock_deny"
	EventEStop         EventKind = "estop"
)

// JournalRecord is a structured audit entry.
type JournalRecord struct {
	Kind      EventKind `json:"kind"`
	RigID     string    `json:"damId"`
	Detail    string    `json:"detail"`
	Timestamp string    `json:"timestamp"`
}

// FormatJournal builds a human-readable journal line.
func FormatJournal(kind EventKind, damID, detail string) string {
	return fmt.Sprintf("[%s] dam=%s %s", kind, damID, detail)
}
