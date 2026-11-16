package orch

import (
	"context"
	"log"
	"time"
)

// touch records that a project's compute is in use now.
func (o *Orchestrator) touch(projectID string) {
	o.lastUse.Store(projectID, time.Now())
}

// StartIdleReaper terminates the compute of projects nobody has used for idle,
// checking every interval, until ctx ends. Backends that cannot suspend (Fargate)
// rely on this to stop paying for abandoned projects; the workspace persists, so
// the next start simply launches fresh compute.
func (o *Orchestrator) StartIdleReaper(ctx context.Context, idle, interval time.Duration) {
	if idle <= 0 || interval <= 0 {
		return
	}
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if n := o.reapIdle(ctx, idle); n > 0 {
					log.Printf("orch: stopped %d idle project(s)", n)
				}
			}
		}
	}()
}

// reapIdle terminates idle projects and returns how many it stopped. A project
// with an agent run in flight is never reaped.
func (o *Orchestrator) reapIdle(ctx context.Context, idle time.Duration) int {
	stopped := 0
	o.leases.Range(func(key, value any) bool {
		id, _ := key.(string)
		vmID, _ := value.(string)
		if id == "" || vmID == "" {
			return true
		}
		if _, busy := o.runs.Load(id); busy {
			return true
		}
		last, ok := o.lastUse.Load(id)
		if !ok {
			o.touch(id) // first sighting: start the clock instead of reaping immediately
			return true
		}
		if t, _ := last.(time.Time); time.Since(t) < idle {
			return true
		}
		if err := o.cfg.MicroVM.Terminate(ctx, vmID); err != nil {
			log.Printf("orch: stop idle project %s: %v", id, err)
			return true
		}
		o.closeDaemon(id)
		stopped++
		return true
	})
	return stopped
}
