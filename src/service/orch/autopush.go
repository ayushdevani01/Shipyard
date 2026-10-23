package orch

import (
	"context"
	"log"
	"sync"
	"time"
)

const defaultAutoPushInterval = 10 * time.Minute

// AutoPushEnabled reports whether the optional ~10m ticker should start.
// Requires explicit SHIPYARD_GITHUB_AUTO_PUSH=1 and a configured GitHub App.
func AutoPushEnabled(envVal string, githubAppConfigured bool) bool {
	return envVal == "1" && githubAppConfigured
}

var autopushLogf = func(format string, args ...any) {
	log.Printf(format, args...)
}

type boundaryExporter interface {
	ExportAtBoundary(ctx context.Context, ownerSub, projectID string) error
}

type exportTarget struct {
	ownerSub  string
	projectID string
}

// AutoPush periodically exports registered projects to GitHub at checkpoint boundaries.
type AutoPush struct {
	exporter boundaryExporter
	interval time.Duration

	mu         sync.Mutex
	targets    map[string]exportTarget
	lastExport map[string]time.Time

	runMu  sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// NewAutoPush returns a batch exporter that ticks every interval (default 10 minutes).
func NewAutoPush(o *Orchestrator, interval time.Duration) *AutoPush {
	if interval <= 0 {
		interval = defaultAutoPushInterval
	}
	return &AutoPush{
		exporter:   o,
		interval:   interval,
		targets:    make(map[string]exportTarget),
		lastExport: make(map[string]time.Time),
	}
}

// Register adds a project to the auto-push registry keyed by OwnerSub+projectID.
func (ap *AutoPush) Register(ownerSub, projectID string) {
	if ap == nil || ownerSub == "" || projectID == "" {
		return
	}
	key := exportTargetKey(ownerSub, projectID)
	ap.mu.Lock()
	defer ap.mu.Unlock()
	ap.targets[key] = exportTarget{ownerSub: ownerSub, projectID: projectID}
}

// Unregister removes a project from the auto-push registry.
func (ap *AutoPush) Unregister(ownerSub, projectID string) {
	if ap == nil || ownerSub == "" || projectID == "" {
		return
	}
	key := exportTargetKey(ownerSub, projectID)
	ap.mu.Lock()
	defer ap.mu.Unlock()
	delete(ap.targets, key)
	delete(ap.lastExport, key)
}

// RegisteredCount returns how many projects are currently queued for auto-push.
func (ap *AutoPush) RegisteredCount() int {
	if ap == nil {
		return 0
	}
	ap.mu.Lock()
	defer ap.mu.Unlock()
	return len(ap.targets)
}

// Start runs the export loop until ctx is cancelled or Stop is called.
func (ap *AutoPush) Start(ctx context.Context) {
	ap.runMu.Lock()
	if ap.cancel != nil {
		ap.runMu.Unlock()
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	ap.cancel = cancel
	ap.done = make(chan struct{})
	ap.runMu.Unlock()

	defer close(ap.done)

	ticker := time.NewTicker(ap.interval)
	defer ticker.Stop()

	for {
		select {
		case <-runCtx.Done():
			return
		case <-ticker.C:
			ap.tick(runCtx)
		}
	}
}

// Stop ends a running export loop started by Start.
func (ap *AutoPush) Stop() {
	ap.runMu.Lock()
	cancel := ap.cancel
	done := ap.done
	ap.runMu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	<-done
}

func (ap *AutoPush) tick(ctx context.Context) {
	ap.mu.Lock()
	targets := make([]exportTarget, 0, len(ap.targets))
	for _, t := range ap.targets {
		targets = append(targets, t)
	}
	ap.mu.Unlock()

	now := time.Now()
	for _, t := range targets {
		key := exportTargetKey(t.ownerSub, t.projectID)
		ap.mu.Lock()
		last, ok := ap.lastExport[key]
		if ok && now.Sub(last) < ap.interval {
			ap.mu.Unlock()
			continue
		}
		ap.mu.Unlock()

		if err := ap.exporter.ExportAtBoundary(ctx, t.ownerSub, t.projectID); err != nil {
			autopushLogf("orch autopush: export %s/%s: %v", t.ownerSub, t.projectID, err)
			continue
		}
		ap.mu.Lock()
		ap.lastExport[key] = time.Now()
		ap.mu.Unlock()
	}
}

func exportTargetKey(ownerSub, projectID string) string {
	return ownerSub + "\x00" + projectID
}
