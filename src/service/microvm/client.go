package microvm

import (
	"context"
	"errors"
	"time"
)

// AuthTokenHeader is the key in AWS CreateMicrovmAuthToken's authToken map.
// The map value is sent as the x-aws-proxy-auth header when connecting.
const AuthTokenHeader = "X-aws-proxy-auth"

// MaxTokenTTL matches AWS expirationInMinutes maximum (60 minutes).
const MaxTokenTTL = 60 * time.Minute

// DefaultFakeEndpoint is the local dial target set by Fake.Run when no AWS
// endpoint exists. Production clients populate MicroVM.Endpoint from RunMicrovm.
const DefaultFakeEndpoint = "127.0.0.1:50051"

type State string

const (
	StatePending    State = "pending"
	StateRunning    State = "running"
	StateSuspended  State = "suspended"
	StateTerminated State = "terminated"
)

var (
	ErrNotFound          = errors.New("microvm: not found")
	ErrInvalidTransition = errors.New("microvm: invalid state transition")
	ErrInvalidArgument   = errors.New("microvm: invalid argument")
)

// PortRange mirrors AWS allowedPorts range entries.
type PortRange struct {
	StartPort int
	EndPort   int
}

// PortSpecification mirrors AWS allowedPorts union (port, range, or allPorts).
// Exactly one field should be set.
type PortSpecification struct {
	Port     int
	Range    *PortRange
	AllPorts bool
}

// PortSpec returns a single-port specification.
func PortSpec(port int) PortSpecification {
	return PortSpecification{Port: port}
}

// AllPortsSpec returns an allPorts specification.
func AllPortsSpec() PortSpecification {
	return PortSpecification{AllPorts: true}
}

// PortsFromInts converts discrete ports to AWS-style port specifications.
func PortsFromInts(ports ...int) []PortSpecification {
	specs := make([]PortSpecification, len(ports))
	for i, p := range ports {
		specs[i] = PortSpec(p)
	}
	return specs
}

// IntsFromPortSpecs flattens single-port specifications to integers.
// Range and allPorts entries are skipped.
func IntsFromPortSpecs(specs []PortSpecification) []int {
	var ports []int
	for _, s := range specs {
		if s.Port != 0 {
			ports = append(ports, s.Port)
		}
	}
	return ports
}

// MicroVM is the portable view of a MicroVM regardless of backend.
type MicroVM struct {
	ID           string
	ImageID      string
	State        State
	Endpoint     string
	AllowedPorts []PortSpecification
	// LastAuthToken is the most recently minted x-aws-proxy-auth value (fake/local introspection).
	LastAuthToken string
	// TokenExpiresAt is when LastAuthToken expires (zero if never minted).
	TokenExpiresAt time.Time
	// Direct marks Endpoint as a host:port the control plane dials as-is over the
	// private network (Fargate tasks), overriding any configured daemon address.
	Direct bool
	// HooksAddr is the base URL of this VM's lifecycle-hooks listener, when it
	// differs from the control plane's configured default.
	HooksAddr string
}

// ProjectRunner is implemented by backends that need to know which project a
// compute unit is for, e.g. to attach that project's storage. The orchestrator
// prefers it over Client.Run when available.
type ProjectRunner interface {
	RunProject(ctx context.Context, projectID, template string) (*MicroVM, error)
}

// Static builds use a separate compute unit and storage mount with no task role.
type BuildCompute struct {
	ID            string
	Endpoint      string
	AccessPointID string
}

type BuildRunner interface {
	RunBuild(context.Context, string) (*BuildCompute, error)
	StopBuild(context.Context, string, string) error
}

// Reaper is implemented by backends that can stop compute units past a maximum
// age, as a cost guard independent of per-project idle tracking.
type Reaper interface {
	ReapOlderThan(ctx context.Context, maxAge time.Duration) (int, error)
}

// Client is implemented by Fake (local), AWS (HTTP + SigV4, API 2025-09-09) and
// Fargate (ECS tasks with an EFS workspace).
type Client interface {
	Run(ctx context.Context, imageID string) (*MicroVM, error)
	CreateAuthToken(ctx context.Context, id string, ports []int, ttl time.Duration) (string, error)
	Suspend(ctx context.Context, id string) error
	Resume(ctx context.Context, id string) error
	Terminate(ctx context.Context, id string) error
	Get(ctx context.Context, id string) (*MicroVM, error)
}
