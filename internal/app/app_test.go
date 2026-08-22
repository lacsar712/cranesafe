package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lacsar712/cranesafe/internal/app"
	"github.com/lacsar712/cranesafe/internal/config"
	"github.com/lacsar712/cranesafe/internal/crane"
	"github.com/lacsar712/cranesafe/internal/load"
	"github.com/lacsar712/cranesafe/internal/interlock"
	"github.com/lacsar712/cranesafe/internal/model"
	"github.com/lacsar712/cranesafe/internal/boom"
)

func TestAppSeedAndSlew(t *testing.T) {
	cfg := config.Default()
	cfg.JournalPath = ""
	a, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	now := time.Now().UTC()
	if err := a.SeedSensors(now); err != nil {
		t.Fatal(err)
	}
	cmd := model.HookCommand{
		OperationID: "op-1", TargetKN: 500, StrokeMM: 10, RateMMPerS: 2, IssuedAt: now,
	}
	res, err := a.RequestSlew(cmd, 5, 12)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Emitted {
		t.Fatal("expected hook emitted")
	}
}

func TestEmergencyStopCancelsContext(t *testing.T) {
	cfg := config.Default()
	cfg.JournalPath = ""
	a, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	_ = a.SeedSensors(time.Now().UTC())
	before := a.EmitterCount()
	if err := a.EmergencyStop(); err != nil {
		t.Fatal(err)
	}
	st := a.Status()
	if st.Mode != model.DutyModeEStop {
		t.Fatalf("mode=%s", st.Mode)
	}
	_, err = a.CounterTransition(model.CounterTransitionRequest{To: model.CounterOpening})
	if err == nil {
		t.Fatal("expected gate transition to fail after estop cancel")
	}
	if a.EmitterCount() != before {
		t.Fatalf("hook still emitted after estop, before=%d after=%d", before, a.EmitterCount())
	}
}

func TestCraneDeliveryHonorsCancel(t *testing.T) {
	cfg := config.Default()
	cfg.JournalPath = ""
	a, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = a.CraneService().EnsureDelivery(ctx, model.CraneRequest{
		OutletID: "outlet-1", FlowCMS: 5, HeadM: 12,
	})
	if err == nil {
		t.Fatal("expected cancel on crane delivery")
	}
	if a.CranePlant().Deliveries() != 0 {
		t.Fatal("crane delivered after cancel")
	}
}

func TestSlewSequenceHonorsCancel(t *testing.T) {
	cfg := config.Default()
	cfg.JournalPath = ""
	a, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = a.ApplySlewSequence(ctx, "left", []float64{20, 40})
	if err == nil {
		t.Fatal("expected cancel on second slew step")
	}
	ch, err := a.SlewBank().ChannelForBay("left")
	if err != nil {
		t.Fatal(err)
	}
	if ch.OpenPct() != 20 {
		t.Fatalf("openPct=%v want first step only", ch.OpenPct())
	}
}

func TestCraneStarvedErrorsIs(t *testing.T) {
	cfg := config.Default()
	cfg.JournalPath = ""
	a, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	_ = a.CranePlant().SetInventory("outlet-1", 10)
	_, err = a.CraneService().EnsureDelivery(context.Background(), model.CraneRequest{
		OutletID: "outlet-1", FlowCMS: 50, HeadM: 12,
	})
	if err == nil {
		t.Fatal("expected starved")
	}
	if !errors.Is(err, crane.ErrCraneStarved) {
		t.Fatalf("errors.Is ErrCraneStarved failed: %v", err)
	}
	if crane.Classify(err) != "starved" {
		t.Fatalf("classify=%s", crane.Classify(err))
	}
}

func TestPressureLowErrorsIs(t *testing.T) {
	cfg := config.Default()
	cfg.JournalPath = ""
	a, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	if err := a.SetServoPressure("servo-a", 100); err != nil {
		t.Fatal(err)
	}
	err = a.EnsureServoReady(1800)
	if err == nil {
		t.Fatal("expected pressure low")
	}
	if !errors.Is(err, load.ErrPressureLow) {
		t.Fatalf("errors.Is ErrPressureLow failed: %v", err)
	}
	if load.Classify(err) != "pressure_low" {
		t.Fatalf("classify=%s", load.Classify(err))
	}
}

func TestStaleSampleErrorsIs(t *testing.T) {
	cfg := config.Default()
	cfg.JournalPath = ""
	cfg.SensorStaleAfter = time.Second
	a, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	err = a.IngestLevel(model.LevelSample{
		BayID: "left", SensorID: "left-s1", Meters: 142.5,
		At: time.Now().UTC().Add(-time.Hour), Quality: 0.9, Source: "stale",
	})
	if err == nil {
		t.Fatal("expected stale")
	}
	if !errors.Is(err, boom.ErrStaleSample) {
		t.Fatalf("errors.Is ErrStaleSample failed: %v", err)
	}
	if interlock.ClassifyIngest(err) != "stale_sample" {
		t.Fatalf("classify=%s", interlock.ClassifyIngest(err))
	}
}

func TestLeaseReleasedAfterCraneDeny(t *testing.T) {
	cfg := config.Default()
	cfg.JournalPath = ""
	a, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	_ = a.SeedSensors(time.Now().UTC())
	// Keep Healthy true (inv >= min 800) but starve EnsureDelivery (need = flow*10).
	_ = a.CranePlant().SetInventory("outlet-1", 900)
	cmd := model.HookCommand{OperationID: "deny-1", TargetKN: 400, StrokeMM: 8, RateMMPerS: 2, IssuedAt: time.Now().UTC()}
	_, err = a.RequestSlew(cmd, 100, 12)
	if err == nil {
		t.Fatal("expected crane deny")
	}
	done := make(chan struct{})
	go func() {
		_ = a.CranePlant().SetInventory("outlet-1", 2000)
		cmd2 := model.HookCommand{OperationID: "ok-2", TargetKN: 400, StrokeMM: 8, RateMMPerS: 2, IssuedAt: time.Now().UTC()}
		_, _ = a.RequestSlew(cmd2, 5, 12)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("second slew blocked; lease lock not released")
	}
}

func TestProcessClockHoldConfirm(t *testing.T) {
	cfg := config.Default()
	cfg.JournalPath = ""
	cfg.UseProcessClock = true
	cfg.HoldOpenWindow = 30 * time.Second
	a, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	a.OpenHoldConfirm()
	if a.HoldConfirmClosed() {
		t.Fatal("window should stay open before process advance")
	}
	time.Sleep(50 * time.Millisecond)
	if a.HoldConfirmClosed() {
		t.Fatal("wall time alone must not close confirm window")
	}
	a.ProcessClock().Advance(31 * time.Second)
	if !a.HoldConfirmClosed() {
		t.Fatal("process clock advance should close confirm window")
	}
}
