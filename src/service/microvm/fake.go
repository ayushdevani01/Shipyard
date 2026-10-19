package microvm

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

type Fake struct {
	mu       sync.RWMutex
	vms      map[string]*vmRecord
	endpoint string
}

type vmRecord struct {
	id             string
	imageID        string
	state          State
	endpoint       string
	allowedPorts   []PortSpecification
	lastAuthToken  string
	tokenExpiresAt time.Time
}

// NewFake returns a local MicroVM client. VMs receive DefaultFakeEndpoint unless
// NewFakeWithEndpoint is used.
func NewFake() *Fake {
	return NewFakeWithEndpoint(DefaultFakeEndpoint)
}

// NewFakeWithEndpoint sets the endpoint returned on Run for dial-target tests.
func NewFakeWithEndpoint(endpoint string) *Fake {
	if endpoint == "" {
		endpoint = DefaultFakeEndpoint
	}
	return &Fake{
		vms:      make(map[string]*vmRecord),
		endpoint: endpoint,
	}
}

func (f *Fake) Run(_ context.Context, imageID string) (*MicroVM, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	id := uuid.NewString()
	rec := &vmRecord{
		id:       id,
		imageID:  imageID,
		state:    StatePending,
		endpoint: f.endpoint,
	}
	f.vms[id] = rec
	rec.state = StateRunning
	return f.toMicroVM(rec), nil
}

func (f *Fake) CreateAuthToken(_ context.Context, id string, ports []int, ttl time.Duration) (string, error) {
	if len(ports) == 0 {
		return "", fmt.Errorf("%w: at least one allowed port required", ErrInvalidArgument)
	}
	for _, p := range ports {
		if p < 1 || p > 65535 {
			return "", fmt.Errorf("%w: port %d out of range", ErrInvalidArgument, p)
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	rec, ok := f.vms[id]
	if !ok {
		return "", ErrNotFound
	}
	if rec.state == StateTerminated {
		return "", ErrInvalidTransition
	}

	effectiveTTL := normalizeTokenTTL(ttl)
	token := fmt.Sprintf("fake-jwe-%s", uuid.NewString())

	rec.allowedPorts = PortsFromInts(ports...)
	rec.lastAuthToken = token
	rec.tokenExpiresAt = time.Now().Add(effectiveTTL)

	return token, nil
}

func (f *Fake) Suspend(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	rec, ok := f.vms[id]
	if !ok {
		return ErrNotFound
	}
	if rec.state != StateRunning {
		return ErrInvalidTransition
	}
	rec.state = StateSuspended
	return nil
}

func (f *Fake) Resume(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	rec, ok := f.vms[id]
	if !ok {
		return ErrNotFound
	}
	if rec.state != StateSuspended {
		return ErrInvalidTransition
	}
	rec.state = StateRunning
	return nil
}

func (f *Fake) Terminate(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	rec, ok := f.vms[id]
	if !ok {
		return ErrNotFound
	}
	if rec.state == StateTerminated {
		return ErrInvalidTransition
	}
	rec.state = StateTerminated
	return nil
}

func (f *Fake) Get(_ context.Context, id string) (*MicroVM, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()

	rec, ok := f.vms[id]
	if !ok {
		return nil, ErrNotFound
	}
	return f.toMicroVM(rec), nil
}

func (f *Fake) toMicroVM(rec *vmRecord) *MicroVM {
	ports := make([]PortSpecification, len(rec.allowedPorts))
	copy(ports, rec.allowedPorts)
	return &MicroVM{
		ID:             rec.id,
		ImageID:        rec.imageID,
		State:          rec.state,
		Endpoint:       rec.endpoint,
		AllowedPorts:   ports,
		LastAuthToken:  rec.lastAuthToken,
		TokenExpiresAt: rec.tokenExpiresAt,
	}
}

func normalizeTokenTTL(ttl time.Duration) time.Duration {
	if ttl <= 0 {
		return time.Minute
	}
	if ttl < time.Minute {
		return time.Minute
	}
	if ttl > MaxTokenTTL {
		return MaxTokenTTL
	}
	return ttl
}

var _ Client = (*Fake)(nil)
