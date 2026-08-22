// Package model holds shared hydroelectric slew gate domain types.
package model

import "time"

// BayID identifies a slew bay.
type BayID string

// SensorID identifies a boom level transducer.
type SensorID string

// CounterID identifies a radial gate leaf.
type CounterID string

// OperationID identifies a hook/crane command cycle.
type OperationID string

// DutyMode is the operating mode of the slew plant.
type DutyMode string

const (
	DutyModeStandby   DutyMode = "standby"
	DutyModeSlew DutyMode = "slew"
	DutyModeCrane     DutyMode = "crane"
	DutyModeHold      DutyMode = "hold"
	DutyModeEStop     DutyMode = "estop"
)

// CounterPhase is the radial gate finite-state machine phase.
type CounterPhase string

const (
	CounterClosed   CounterPhase = "closed"
	CounterOpening  CounterPhase = "opening"
	CounterOpen     CounterPhase = "open"
	CounterClosing  CounterPhase = "closing"
	CounterFault    CounterPhase = "fault"
	CounterIdle     CounterPhase = "idle"
)

// HookPhase tracks hydraulic hook group lifecycle.
type HookPhase string

const (
	HookIdle      HookPhase = "idle"
	HookArming    HookPhase = "arming"
	HookLifting   HookPhase = "lifting"
	HookHolding   HookPhase = "holding"
	HookAborted   HookPhase = "aborted"
)

// AlarmSeverity classifies operator-facing alarms.
type AlarmSeverity string

const (
	SeverityInfo     AlarmSeverity = "info"
	SeverityWarn     AlarmSeverity = "warn"
	SeverityCritical AlarmSeverity = "critical"
)

// LevelSample is one boom crest level reading.
type LevelSample struct {
	BayID    BayID     `json:"bayId"`
	SensorID SensorID  `json:"sensorId"`
	Meters   float64   `json:"meters"`
	At       time.Time `json:"at"`
	Quality  float64   `json:"quality"`
	Source   string    `json:"source"`
}

// BayLevel aggregates sensors into a bay setpoint view.
type BayLevel struct {
	BayID        BayID     `json:"bayId"`
	MeanM        float64   `json:"meanM"`
	MinM         float64   `json:"minM"`
	MaxM         float64   `json:"maxM"`
	SensorN      int       `json:"sensorN"`
	SetpointM    float64   `json:"setpointM"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// BoomSnapshot is a deep-copied view of all bay levels.
type BoomSnapshot struct {
	Bays       map[BayID]BayLevel `json:"bays"`
	CapturedAt time.Time          `json:"capturedAt"`
	Mode       DutyMode            `json:"mode"`
	RigID      string             `json:"damId"`
}

// HookCommand is a request to apply lift force / stroke.
type HookCommand struct {
	OperationID OperationID `json:"operationId"`
	TargetKN    float64     `json:"targetKN"`
	StrokeMM    float64     `json:"strokeMM"`
	RateMMPerS  float64     `json:"rateMmPerS"`
	IssuedAt    time.Time   `json:"issuedAt"`
	Operator    string      `json:"operator"`
}

// HookResult records whether a hook side effect was emitted.
type HookResult struct {
	OperationID OperationID `json:"operationId"`
	Phase       HookPhase  `json:"phase"`
	AppliedKN   float64     `json:"appliedKN"`
	Emitted     bool        `json:"emitted"`
	Cancelled   bool        `json:"cancelled"`
	Message     string      `json:"message"`
	CompletedAt time.Time   `json:"completedAt"`
}

// CraneRequest asks the bottom outlet for wind crane delivery.
type CraneRequest struct {
	RigID     string  `json:"damId"`
	FlowCMS   float64 `json:"flowCms"`
	HeadM     float64 `json:"headM"`
	OutletID  string  `json:"outletId"`
	Priority  int     `json:"priority"`
}

// CraneDelivery is a successful crane pump cycle outcome.
type CraneDelivery struct {
	OutletID  string    `json:"outletId"`
	FlowCMS   float64   `json:"flowCms"`
	Duration  time.Duration `json:"duration"`
	Completed time.Time `json:"completed"`
}

// CounterTransitionRequest is an FSM transition request.
type CounterTransitionRequest struct {
	CounterID   CounterID    `json:"gateId"`
	From     CounterPhase `json:"from"`
	To       CounterPhase `json:"to"`
	Operator string    `json:"operator"`
	At       time.Time `json:"at"`
}

// CounterTransitionResult records FSM outcome.
type CounterTransitionResult struct {
	CounterID        CounterID    `json:"gateId"`
	Phase         CounterPhase `json:"phase"`
	Accepted      bool      `json:"accepted"`
	HookEmitted  bool      `json:"hookEmitted"`
	Reason        string    `json:"reason"`
}

// InterlockDecision is the outcome of slew safety evaluation.
type InterlockDecision struct {
	Allowed bool     `json:"allowed"`
	Code    string   `json:"code"`
	Reasons []string `json:"reasons"`
}

// OperationLease tracks exclusive slew cycle ownership.
type OperationLease struct {
	OperationID OperationID `json:"operationId"`
	Holder      string      `json:"holder"`
	Acquired    time.Time   `json:"acquired"`
	Expires     time.Time   `json:"expires"`
}

// AlarmEvent is one raised alarm.
type AlarmEvent struct {
	Code      string        `json:"code"`
	Message   string        `json:"message"`
	RigID     string        `json:"damId"`
	Severity  AlarmSeverity `json:"severity"`
	RaisedAt  time.Time     `json:"raisedAt"`
	ClearedAt *time.Time    `json:"clearedAt,omitempty"`
}

// TelemetryPoint is a time-series sample for dashboards.
type TelemetryPoint struct {
	Metric string    `json:"metric"`
	Value  float64   `json:"value"`
	At     time.Time `json:"at"`
	Tags   map[string]string `json:"tags,omitempty"`
}

// DamStatus is the operator-facing plant summary.
type DamStatus struct {
	RigID        string            `json:"damId"`
	Mode         DutyMode           `json:"mode"`
	Boom    BoomSnapshot `json:"boom"`
	CounterPhase    CounterPhase         `json:"gatePhase"`
	HookPhase   HookPhase        `json:"hookPhase"`
	CraneHealthy bool              `json:"craneHealthy"`
	InterlockOK  bool              `json:"interlockOk"`
	ActiveAlarms int               `json:"activeAlarms"`
	SlewCMS float64           `json:"slewCms"`
	UpdatedAt    time.Time         `json:"updatedAt"`
}

// SlewReading is a crest weir flow observation.
type SlewReading struct {
	BayID   BayID     `json:"bayId"`
	FlowCMS float64   `json:"flowCms"`
	HeadM   float64   `json:"headM"`
	At      time.Time `json:"at"`
}

// WindReport summarizes bottom outlet turbidity.
type WindReport struct {
	OutletID   string    `json:"outletId"`
	TurbidityNTU float64 `json:"turbidityNtu"`
	At         time.Time `json:"at"`
	Alert      bool      `json:"alert"`
}

// CounterPosition is radial gate opening percentage.
type CounterPosition struct {
	CounterID     CounterID    `json:"gateId"`
	OpenPct    float64   `json:"openPct"`
	LimitLow   bool      `json:"limitLow"`
	LimitHigh  bool      `json:"limitHigh"`
	UpdatedAt  time.Time `json:"updatedAt"`
}
