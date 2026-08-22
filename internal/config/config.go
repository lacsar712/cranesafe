// Package config loads cranesafe slew runtime settings.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/lacsar712/cranesafe/internal/model"
)

// Config holds slew radial gate control parameters.
type Config struct {
	RigID               string        `json:"damId"`
	ListenAddr          string        `json:"listenAddr"`
	StaticDir           string        `json:"staticDir"`
	DefaultSetpointM    float64       `json:"defaultSetpointM"`
	LevelDeadbandM      float64       `json:"levelDeadbandM"`
	SensorStaleAfter    time.Duration `json:"sensorStaleAfter"`
	OperationLeaseTTL   time.Duration `json:"operationLeaseTtl"`
	HookMaxKN          float64       `json:"hookMaxKN"`
	HookMaxRateMMPerS  float64       `json:"hookMaxRateMmPerS"`
	CraneMinHeadM       float64       `json:"craneMinHeadM"`
	CraneMaxHeadM       float64       `json:"craneMaxHeadM"`
	CraneMinInventoryM3 float64       `json:"craneMinInventoryM3"`
	BayIDs              []string      `json:"bayIds"`
	SensorPerBay        int           `json:"sensorPerBay"`
	TelemetryBuffer     int           `json:"telemetryBuffer"`
	AlarmCapacity       int           `json:"alarmCapacity"`
	InterlockStrict     bool          `json:"interlockStrict"`
	JournalPath         string        `json:"journalPath"`
	CounterID              string        `json:"gateId"`
	MaxSlewCMS     float64       `json:"maxSlewCms"`
	WindAlertNTU    float64       `json:"windAlertNtu"`
	UseProcessClock     bool          `json:"useProcessClock"`
	HoldOpenWindow      time.Duration `json:"holdOpenWindow"`
}

// Default returns production-safe slew defaults.
func Default() Config {
	return Config{
		RigID:               "dam-Xiangjiang-1",
		ListenAddr:          ":8090",
		StaticDir:           "web",
		DefaultSetpointM:    142.5,
		LevelDeadbandM:      0.15,
		SensorStaleAfter:    5 * time.Second,
		OperationLeaseTTL:   45 * time.Second,
		HookMaxKN:          1200,
		HookMaxRateMMPerS:  25,
		CraneMinHeadM:       5,
		CraneMaxHeadM:       45,
		CraneMinInventoryM3: 800,
		BayIDs:              []string{"left", "center", "right", "aux"},
		SensorPerBay:        3,
		TelemetryBuffer:     4096,
		AlarmCapacity:       256,
		InterlockStrict:     true,
		JournalPath:         "cranesafe.journal",
		CounterID:              "RG-01",
		MaxSlewCMS:     850,
		WindAlertNTU:    120,
		UseProcessClock:     false,
		HoldOpenWindow:      90 * time.Second,
	}
}

// Validate checks configuration bounds before plant start.
func (c Config) Validate() error {
	if c.RigID == "" {
		return fmt.Errorf("damId required")
	}
	if c.ListenAddr == "" {
		return fmt.Errorf("listenAddr required")
	}
	if c.DefaultSetpointM <= 0 || c.DefaultSetpointM > 300 {
		return fmt.Errorf("defaultSetpointM out of range")
	}
	if c.LevelDeadbandM < 0 {
		return fmt.Errorf("levelDeadbandM must be >= 0")
	}
	if c.SensorStaleAfter <= 0 {
		return fmt.Errorf("sensorStaleAfter must be positive")
	}
	if c.OperationLeaseTTL <= 0 {
		return fmt.Errorf("operationLeaseTtl must be positive")
	}
	if c.HookMaxKN <= 0 {
		return fmt.Errorf("hookMaxKN must be positive")
	}
	if c.HookMaxRateMMPerS <= 0 {
		return fmt.Errorf("hookMaxRateMmPerS must be positive")
	}
	if c.CraneMinHeadM >= c.CraneMaxHeadM {
		return fmt.Errorf("crane head band inverted")
	}
	if c.CraneMinInventoryM3 < 0 {
		return fmt.Errorf("craneMinInventoryM3 must be >= 0")
	}
	if len(c.BayIDs) == 0 {
		return fmt.Errorf("at least one bay required")
	}
	if c.SensorPerBay < 1 {
		return fmt.Errorf("sensorPerBay must be >= 1")
	}
	if c.TelemetryBuffer < 64 {
		return fmt.Errorf("telemetryBuffer too small")
	}
	if c.AlarmCapacity < 16 {
		return fmt.Errorf("alarmCapacity too small")
	}
	if c.CounterID == "" {
		return fmt.Errorf("gateId required")
	}
	if c.MaxSlewCMS <= 0 {
		return fmt.Errorf("maxSlewCms must be positive")
	}
	if c.HoldOpenWindow <= 0 {
		return fmt.Errorf("holdOpenWindow must be positive")
	}
	return nil
}

// BayList returns typed bay identifiers.
func (c Config) BayList() []model.BayID {
	out := make([]model.BayID, len(c.BayIDs))
	for i, b := range c.BayIDs {
		out[i] = model.BayID(b)
	}
	return out
}

// LoadJSON reads config from path; empty path uses defaults.
func LoadJSON(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, cfg.Validate()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	return cfg, cfg.Validate()
}

// ProfileName returns a short label for telemetry tagging.
func (c Config) ProfileName() string {
	return c.RigID
}
