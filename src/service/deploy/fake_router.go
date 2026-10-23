package deploy

import (
	"context"
	"sync"
)

// FakeRouter records route changes for tests.
type FakeRouter struct {
	mu sync.Mutex

	setErr error

	lastProjectID string
	lastHostPort  int

	setCount    int
	deleteCount map[string]int
}

// NewFakeRouter returns an in-memory Router.
func NewFakeRouter() *FakeRouter {
	return &FakeRouter{
		deleteCount: make(map[string]int),
	}
}

// SetRouteErr configures SetRoute to return err.
func (f *FakeRouter) SetRouteErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.setErr = err
}

// SetRoute records the upstream port for projectID.
func (f *FakeRouter) SetRoute(_ context.Context, projectID string, hostPort int) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.setCount++
	f.lastProjectID = projectID
	f.lastHostPort = hostPort
	if f.setErr != nil {
		return f.setErr
	}
	return nil
}

// DeleteRoute records a route removal for projectID.
func (f *FakeRouter) DeleteRoute(_ context.Context, projectID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.deleteCount[projectID]++
	return nil
}

func (f *FakeRouter) LastProjectID() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastProjectID
}

func (f *FakeRouter) LastHostPort() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastHostPort
}

func (f *FakeRouter) SetCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.setCount
}

func (f *FakeRouter) Deleted(projectID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.deleteCount[projectID]
}

var _ Router = (*FakeRouter)(nil)
