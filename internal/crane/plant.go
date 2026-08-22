// Package crane drives bottom outlet wind crane circuits.
package crane

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/cranesafe/internal/model"
)

var (
	ErrCraneStarved = errors.New("crane inventory starved")
	ErrCraneHead    = errors.New("crane head out of band")
	ErrCraneOutlet  = errors.New("crane outlet offline")
	ErrCraneBlocked = errors.New("crane line blocked")
)

type OutletState struct {
	ID          string
	InventoryM3 float64
	HeadM       float64
	Online      bool
	Blocked     bool
	LastDeliver time.Time
}

type Plant struct {
	mu         sync.Mutex
	outlets    map[string]*OutletState
	minInvM3   float64
	minHeadM   float64
	maxHeadM   float64
	deliveries int
}

func NewPlant(minInvM3, minHeadM, maxHeadM float64) *Plant {
	return &Plant{
		outlets:  make(map[string]*OutletState),
		minInvM3: minInvM3, minHeadM: minHeadM, maxHeadM: maxHeadM,
	}
}

func (p *Plant) RegisterOutlet(o OutletState) {
	p.mu.Lock()
	defer p.mu.Unlock()
	cp := o
	p.outlets[o.ID] = &cp
}

func (p *Plant) Deliver(ctx context.Context, req model.CraneRequest) (model.CraneDelivery, error) {
	select {
	case <-ctx.Done():
		return model.CraneDelivery{}, fmt.Errorf("crane deliver cancelled: %w", ctx.Err())
	default:
	}
	if req.OutletID == "" {
		return model.CraneDelivery{}, fmt.Errorf("crane request: outlet required")
	}
	if req.FlowCMS <= 0 {
		return model.CraneDelivery{}, fmt.Errorf("crane request: flow required")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	o, ok := p.outlets[req.OutletID]
	if !ok {
		return model.CraneDelivery{}, fmt.Errorf("outlet %s: %w", req.OutletID, ErrCraneOutlet)
	}
	if !o.Online {
		return model.CraneDelivery{}, fmt.Errorf("outlet %s offline: %w", req.OutletID, ErrCraneOutlet)
	}
	if o.Blocked {
		return model.CraneDelivery{}, fmt.Errorf("outlet %s blocked: %w", req.OutletID, ErrCraneBlocked)
	}
	head := req.HeadM
	if head == 0 {
		head = o.HeadM
	}
	if head < p.minHeadM || head > p.maxHeadM {
		return model.CraneDelivery{}, fmt.Errorf("outlet %s head %.2f: %w", req.OutletID, head, ErrCraneHead)
	}
	need := req.FlowCMS * 10
	if o.InventoryM3 < p.minInvM3 || o.InventoryM3 < need {
		return model.CraneDelivery{}, fmt.Errorf("outlet %s inventory %.1f need %.1f: %w", req.OutletID, o.InventoryM3, need, ErrCraneStarved)
	}
	o.InventoryM3 -= need
	o.LastDeliver = time.Now().UTC()
	p.deliveries++
	return model.CraneDelivery{
		OutletID: req.OutletID, FlowCMS: req.FlowCMS, Duration: 10 * time.Second, Completed: o.LastDeliver,
	}, nil
}

func (p *Plant) Inventory(outletID string) (float64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	o, ok := p.outlets[outletID]
	if !ok {
		return 0, fmt.Errorf("outlet %s: %w", outletID, ErrCraneOutlet)
	}
	return o.InventoryM3, nil
}

func (p *Plant) SetInventory(outletID string, m3 float64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	o, ok := p.outlets[outletID]
	if !ok {
		return fmt.Errorf("outlet %s: %w", outletID, ErrCraneOutlet)
	}
	o.InventoryM3 = m3
	return nil
}

func (p *Plant) MinInventoryM3() float64 { return p.minInvM3 }

func (p *Plant) Deliveries() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.deliveries
}

func Classify(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, ErrCraneStarved) {
		return "starved"
	}
	if errors.Is(err, ErrCraneHead) {
		return "head"
	}
	return "unknown"
}
