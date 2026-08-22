package store_test

import (
	"testing"
	"time"

	"github.com/lacsar712/cranesafe/internal/model"
	"github.com/lacsar712/cranesafe/internal/store"
)

func TestSnapshotIsCopy(t *testing.T) {
	st := store.NewBoomStore("dam-1")
	st.ReplaceAll(map[model.BayID]model.BayLevel{
		"left": {BayID: "left", MeanM: 140, SetpointM: 140, SensorN: 1},
	}, model.DutyModeStandby)
	s1 := st.Snapshot(time.Now().UTC())
	s1.Bays["left"] = model.BayLevel{BayID: "left", MeanM: 999}
	s2 := st.Snapshot(time.Now().UTC())
	if s2.Bays["left"].MeanM == 999 {
		t.Fatal("snapshot alias leaked mutation")
	}
}
