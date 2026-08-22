// Package app wires cranesafe slew subsystems into an operable controller.
package app

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/lacsar712/cranesafe/internal/alarm"
	"github.com/lacsar712/cranesafe/internal/api"
	"github.com/lacsar712/cranesafe/internal/clock"
	"github.com/lacsar712/cranesafe/internal/config"
	"github.com/lacsar712/cranesafe/internal/crane"
	"github.com/lacsar712/cranesafe/internal/fsm"
	"github.com/lacsar712/cranesafe/internal/counter"
	"github.com/lacsar712/cranesafe/internal/hook"
	"github.com/lacsar712/cranesafe/internal/load"
	"github.com/lacsar712/cranesafe/internal/interlock"
	"github.com/lacsar712/cranesafe/internal/model"
	"github.com/lacsar712/cranesafe/internal/boom"
	"github.com/lacsar712/cranesafe/internal/wind"
	"github.com/lacsar712/cranesafe/internal/slew"
	"github.com/lacsar712/cranesafe/internal/store"
	"github.com/lacsar712/cranesafe/internal/telemetry"
)

type App struct {
	cfg        config.Config
	book       *boom.Book
	store      *store.BoomStore
	cranePlant *crane.Plant
	craneSvc   *crane.Service
	emitter    *hook.CountingEmitter
	hook      *hook.Controller
	gateFSM    *fsm.Machine
	radial     *gate.MomentCell
	weir       *slew.SlewBankBank
	gates      *interlock.Counters
	coord      *crane.Coordinator
	alarms     *alarm.Bus
	telem      *telemetry.Buffer
	wind   *wind.Monitor
	pressure   *load.PressureBank
	clk        clock.Clock
	aux        *AuxPlant
	hold       *interlock.HoldConfirm
	cancel     context.CancelFunc
	rootCtx    context.Context
	mu         sync.Mutex
	flowCMS    float64
	server     *api.Server
}

func New(cfg config.Config) (*App, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	book := boom.NewBook(cfg.RigID, cfg.BayList(), cfg.DefaultSetpointM, cfg.SensorStaleAfter)
	st := store.NewBoomStore(cfg.RigID)
	plant := crane.NewPlant(cfg.CraneMinInventoryM3, cfg.CraneMinHeadM, cfg.CraneMaxHeadM)
	plant.RegisterOutlet(crane.OutletState{ID: "outlet-1", InventoryM3: 2000, HeadM: 15, Online: true})
	craneSvc := crane.NewService(cfg.RigID, plant)
	em := hook.NewCountingEmitter(0)
	h := hook.NewController(em, cfg.HookMaxKN, cfg.HookMaxRateMMPerS)
	gateFSM := fsm.NewMachine(model.CounterID(cfg.CounterID), em)
	radial := gate.NewMomentCell(model.CounterID(cfg.CounterID), cfg.SensorStaleAfter)
	weir := slew.NewSlewBankBank()
	for _, bay := range cfg.BayList() {
		ch := slew.NewChannel(bay, cfg.DefaultSetpointM, cfg.MaxSlewCMS/float64(len(cfg.BayIDs)))
		weir.Register(ch)
	}
	gates := interlock.NewCounters(cfg.InterlockStrict)
	coord := crane.NewCoordinator(cfg.OperationLeaseTTL, h, craneSvc, "outlet-1")
	root, cancel := context.WithCancel(context.Background())
	clk := clock.Factory(cfg.UseProcessClock, time.Now().UTC())
	aux, err := InitAux(cfg.RigID, cfg.JournalPath)
	if err != nil {
		return nil, err
	}
	return &App{
		cfg: cfg, book: book, store: st, cranePlant: plant, craneSvc: craneSvc,
		emitter: em, hook: h, gateFSM: gateFSM, radial: radial, weir: weir,
		gates: gates, coord: coord, alarms: alarm.NewBus(cfg.AlarmCapacity),
		telem: telemetry.NewBuffer(cfg.TelemetryBuffer),
		wind: wind.NewMonitor("outlet-1", cfg.WindAlertNTU),
		pressure: load.NewPressureBank(), clk: clk, aux: aux,
		hold: &interlock.HoldConfirm{}, rootCtx: root, cancel: cancel,
	}, nil
}

func (a *App) Close() error {
	a.cancel()
	return CloseAux(a.aux)
}

func (a *App) Config() config.Config { return a.cfg }

func (a *App) AttachHTTP(static http.Handler) http.Handler {
	a.server = api.NewServer(a, static)
	return a.server.Handler()
}

func (a *App) SeedSensors(now time.Time) error {
	for _, bay := range a.cfg.BayList() {
		for i := 0; i < a.cfg.SensorPerBay; i++ {
			sample := model.LevelSample{
				BayID: bay, SensorID: model.SensorID(fmt.Sprintf("%s-s%d", bay, i+1)),
				Meters: a.cfg.DefaultSetpointM + float64(i)*0.01, Quality: 0.98, At: now, Source: "seed",
			}
			if err := a.IngestLevel(sample); err != nil {
				return err
			}
		}
	}
	return a.pressure.SetPort("servo-a", 2100, now)
}

func (a *App) IngestLevel(sample model.LevelSample) error {
	if err := a.book.UpdateSensor(sample); err != nil {
		return fmt.Errorf("app ingest level: %w", err)
	}
	bays := a.book.AllBays()
	a.store.ReplaceAll(bays, a.book.Mode())
	snap := a.store.Snapshot(a.clk.Now())
	a.telem.RecordBoom(snap)
	ok, bad := a.book.Balanced(a.cfg.LevelDeadbandM)
	if !ok {
		a.alarms.RaiseLevelImbalance(a.cfg.RigID, bad)
	} else {
		_ = a.alarms.Clear("LEVEL_IMBALANCE")
	}
	if a.aux != nil && a.aux.Journal != nil {
		_ = a.aux.Journal.Append(string(model.EventLevelIngest), sample)
	}
	return nil
}

func (a *App) Status() model.DamStatus {
	now := a.clk.Now()
	snap := a.BoomSnapshot()
	a.mu.Lock()
	flow := a.flowCMS
	a.mu.Unlock()
	return model.DamStatus{
		RigID: a.cfg.RigID, Mode: a.book.Mode(), Boom: snap,
		CounterPhase: a.gateFSM.Phase(), HookPhase: a.hook.Phase(),
		CraneHealthy: a.craneSvc.Healthy("outlet-1"),
		InterlockOK:  a.gates.LastDecision().Allowed || a.gates.LastDecision().Code == "",
		ActiveAlarms: a.alarms.ActiveCount(), SlewCMS: flow, UpdatedAt: now,
	}
}

func (a *App) BoomSnapshot() model.BoomSnapshot {
	return a.store.Snapshot(a.clk.Now())
}

func (a *App) Alarms() []model.AlarmEvent { return a.alarms.ListActive() }

func (a *App) Telemetry(n int) []model.TelemetryPoint { return a.telem.Recent(n) }

func (a *App) EmergencyStop() error {
	a.gates.SetEStop(true)
	a.book.SetMode(model.DutyModeEStop)
	a.hook.Abort()
	a.alarms.RaiseEStop(a.cfg.RigID)
	a.cancel()
	if a.aux != nil && a.aux.Journal != nil {
		_ = a.aux.Journal.Append(string(model.EventEStop), "engaged")
	}
	return nil
}

func (a *App) ClearEmergencyStop() error {
	a.gates.SetEStop(false)
	a.book.SetMode(model.DutyModeStandby)
	a.hook.Idle()
	_ = a.alarms.Clear("ESTOP")
	a.mu.Lock()
	a.rootCtx, a.cancel = context.WithCancel(context.Background())
	a.mu.Unlock()
	return nil
}

func (a *App) activeCtx() context.Context {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.rootCtx
}

func (a *App) RequestSlew(cmd model.HookCommand, flowCMS, headM float64) (model.HookResult, error) {
	if cmd.IssuedAt.IsZero() {
		cmd.IssuedAt = a.clk.Now()
	}
	if err := a.EnsureServoReady(1800); err != nil {
		return model.HookResult{
			OperationID: cmd.OperationID, Phase: model.HookAborted,
			Message: load.Classify(err), CompletedAt: a.clk.Now(),
		}, err
	}
	snap := a.BoomSnapshot()
	craneOK := a.craneSvc.Healthy("outlet-1")
	decision := a.gates.Evaluate(snap, a.cfg.LevelDeadbandM, craneOK)
	if !decision.Allowed {
		a.alarms.Raise("INTERLOCK", fmt.Sprintf("%s: %v", decision.Code, decision.Reasons), a.cfg.RigID, model.SeverityCritical)
		if a.aux != nil && a.aux.Journal != nil {
			_ = a.aux.Journal.Append(string(model.EventInterlockDeny), decision)
		}
		return model.HookResult{
			OperationID: cmd.OperationID, Phase: model.HookAborted, Message: decision.Code,
			CompletedAt: a.clk.Now(),
		}, fmt.Errorf("interlock denied: %s", decision.Code)
	}
	if err := load.ValidateSlew(flowCMS, a.cfg.MaxSlewCMS); err != nil {
		return model.HookResult{
			OperationID: cmd.OperationID, Phase: model.HookAborted, Message: load.Classify(err),
			CompletedAt: a.clk.Now(),
		}, fmt.Errorf("slew validate: %w", err)
	}
	a.book.SetMode(model.DutyModeSlew)
	ctx := a.activeCtx()
	res, err := a.coord.RunSlew(ctx, cmd, flowCMS, headM)
	a.telem.RecordSlew(res)
	if err != nil {
		if crane.Classify(err) == "starved" {
			a.alarms.RaiseCraneStarved(a.cfg.RigID, "outlet-1")
		}
		return res, err
	}
	a.mu.Lock()
	a.flowCMS = flowCMS
	a.mu.Unlock()
	_ = a.alarms.Clear("INTERLOCK")
	_ = a.alarms.Clear("FLUSH_STARVED")
	if a.aux != nil && a.aux.Journal != nil {
		_ = a.aux.Journal.Append(string(model.EventSlew), res)
	}
	return res, nil
}

func (a *App) CounterTransition(req model.CounterTransitionRequest) (model.CounterTransitionResult, error) {
	if req.At.IsZero() {
		req.At = a.clk.Now()
	}
	a.book.SetMode(model.DutyModeHold)
	res, err := a.gateFSM.Transition(a.activeCtx(), req)
	if err == nil && res.Accepted {
		pct := gateOpenPctForPhase(res.Phase)
		_ = a.radial.UpdateOpenPct(pct, req.At)
	}
	if a.aux != nil && a.aux.Journal != nil {
		_ = a.aux.Journal.Append(string(model.EventCounterTransit), res)
	}
	return res, err
}

func gateOpenPctForPhase(p model.CounterPhase) float64 {
	switch p {
	case model.CounterClosed:
		return 0
	case model.CounterOpening:
		return 40
	case model.CounterOpen:
		return 100
	case model.CounterClosing:
		return 60
	default:
		return 0
	}
}

func (a *App) EmitterCount() int64 { return a.emitter.Count() }
func (a *App) CranePlant() *crane.Plant { return a.cranePlant }
func (a *App) CraneService() *crane.Service { return a.craneSvc }
func (a *App) Coordinator() *crane.Coordinator { return a.coord }
func (a *App) Book() *boom.Book { return a.book }
func (a *App) Counters() *interlock.Counters { return a.gates }
func (a *App) CounterMachine() *fsm.Machine { return a.gateFSM }
func (a *App) SlewBank() *slew.SlewBankBank { return a.weir }
func (a *App) SyncStoreFromBook() { a.store.ReplaceAll(a.book.AllBays(), a.book.Mode()) }
func (a *App) IngestWind(ntu float64) {
	r := a.wind.Ingest(ntu, a.clk.Now())
	if r.Alert {
		a.alarms.RaiseWind(a.cfg.RigID, ntu)
	}
}
func (a *App) ProcessClock() clock.Clock { return a.clk }

// EnsureServoReady wraps aux pressure check for recoverable low-pressure classification.
func (a *App) EnsureServoReady(minKPa float64) error {
	if a.aux == nil {
		return nil
	}
	if err := a.aux.EnsureServoPressure(minKPa); err != nil {
		return fmt.Errorf("app servo ready: %w", err)
	}
	return nil
}

// OpenHoldConfirm starts the under-slew confirm window on the process clock.
func (a *App) OpenHoldConfirm() {
	a.hold.Open(a.clk.Now(), a.cfg.HoldOpenWindow)
}

// HoldConfirmClosed reports whether the confirm window closed using the process clock.
func (a *App) HoldConfirmClosed() bool {
	return a.hold.IsClosed(a.clk.Now())
}

// ApplySlewSequence steps bay open percentages through the weir channel.
func (a *App) ApplySlewSequence(ctx context.Context, bay model.BayID, steps []float64) error {
	ch, err := a.weir.ChannelForBay(bay)
	if err != nil {
		return err
	}
	return ch.ApplyOpenSequence(ctx, steps)
}

// SetServoPressure updates an aux pressure port for readiness checks.
func (a *App) SetServoPressure(name string, kPa float64) error {
	if a.aux == nil || a.aux.Pressure == nil {
		return fmt.Errorf("aux pressure unavailable")
	}
	return a.aux.Pressure.SetPort(name, kPa, a.clk.Now())
}
