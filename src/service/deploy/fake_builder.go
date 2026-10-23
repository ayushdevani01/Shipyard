package deploy

import (
	"context"
	"sync"
)

// FakeBuilder records build calls for tests.
type FakeBuilder struct {
	mu sync.Mutex

	buildErr error

	lastProjectID string
	lastWorkDir   string
	lastImageTag  string
	buildCount    int
}

// NewFakeBuilder returns an in-memory ImageBuilder.
func NewFakeBuilder() *FakeBuilder {
	return &FakeBuilder{}
}

// SetBuildErr configures Build to return err.
func (f *FakeBuilder) SetBuildErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.buildErr = err
}

// Build records the request and returns shipyard/{projectID}:latest.
func (f *FakeBuilder) Build(_ context.Context, projectID, workDir string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.buildCount++
	f.lastProjectID = projectID
	f.lastWorkDir = workDir
	if f.buildErr != nil {
		return "", f.buildErr
	}
	f.lastImageTag = imageTagFor(projectID)
	return f.lastImageTag, nil
}

func (f *FakeBuilder) LastProjectID() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastProjectID
}

func (f *FakeBuilder) LastWorkDir() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastWorkDir
}

func (f *FakeBuilder) LastImageTag() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastImageTag
}

func (f *FakeBuilder) BuildCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.buildCount
}

var _ ImageBuilder = (*FakeBuilder)(nil)
