package clock_test

import (
	"testing"
	"time"

	"github.com/lacsar712/cranesafe/internal/clock"
)

func TestProcessClockAdvance(t *testing.T) {
	pc := clock.NewProcessClock(time.Unix(0, 0))
	start := pc.Now()
	pc.Advance(5 * time.Second)
	if pc.Since(start) != 5*time.Second {
		t.Fatalf("since=%v", pc.Since(start))
	}
	if pc.Ticks() != 1 {
		t.Fatalf("ticks=%d", pc.Ticks())
	}
}

func TestWallClockNoAdvance(t *testing.T) {
	wc := clock.WallClock{}
	before := wc.Now()
	wc.Advance(time.Hour)
	if !wc.Now().After(before.Add(-time.Second)) {
		t.Fatal("wall clock should track real time")
	}
}
