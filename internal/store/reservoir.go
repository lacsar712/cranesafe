// Package store holds deep-copied boom snapshots.
package store

import (
	"sync"
	"time"

	"github.com/lacsar712/cranesafe/internal/model"
	"github.com/lacsar712/cranesafe/internal/boom"
)

type BoomStore struct {
	mu    sync.RWMutex
	damID string
	bays  map[model.BayID]model.BayLevel
	mode  model.DutyMode
}

func NewBoomStore(damID string) *BoomStore {
	return &BoomStore{damID: damID, bays: make(map[model.BayID]model.BayLevel)}
}

func (s *BoomStore) ReplaceAll(bays map[model.BayID]model.BayLevel, mode model.DutyMode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bays = boom.CloneBayMap(bays)
	s.mode = mode
}

func (s *BoomStore) Snapshot(at time.Time) model.BoomSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return model.BoomSnapshot{
		Bays: boom.CloneBayMap(s.bays), CapturedAt: at, Mode: s.mode, RigID: s.damID,
	}
}

func (s *BoomStore) BayCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.bays)
}

func (s *BoomStore) Mode() model.DutyMode {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mode
}
