package deploy

import (
	"context"
	"sync"
)

// FakeRunner simulates container lifecycle for tests.
type FakeRunner struct {
	mu sync.Mutex

	nextPort int

	lastProjectID string
	lastImageTag  string
	runCount      int

	ports   map[string]int
	running map[string]bool
}

// NewFakeRunner returns an in-memory Runner with deterministic host ports.
func NewFakeRunner() *FakeRunner {
	return &FakeRunner{
		nextPort: 30000,
		ports:    make(map[string]int),
		running:  make(map[string]bool),
	}
}

// Run assigns a host port and marks the project as running.
func (f *FakeRunner) Run(_ context.Context, projectID, imageTag string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.runCount++
	f.lastProjectID = projectID
	f.lastImageTag = imageTag

	port, ok := f.ports[projectID]
	if !ok {
		port = f.nextPort
		f.nextPort++
		f.ports[projectID] = port
	}
	f.running[projectID] = true
	return port, nil
}

// Stop marks the project container as stopped.
// Idempotent like DockerRunner (docker rm -f): stopping a non-running project is success.
func (f *FakeRunner) Stop(_ context.Context, projectID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.running, projectID)
	return nil
}

func (f *FakeRunner) LastProjectID() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastProjectID
}

func (f *FakeRunner) LastImageTag() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastImageTag
}

func (f *FakeRunner) RunCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.runCount
}

func (f *FakeRunner) AssignedPort(projectID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ports[projectID]
}

func (f *FakeRunner) Stopped(projectID string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, running := f.running[projectID]
	return !running && f.ports[projectID] != 0
}

var _ Runner = (*FakeRunner)(nil)
