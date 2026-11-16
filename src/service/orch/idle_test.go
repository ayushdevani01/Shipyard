package orch

import (
	"context"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/microvm"
)

func TestReapIdleStopsOnlyIdleProjectsWithoutActiveRuns(t *testing.T) {
	ctx := context.Background()
	fake := microvm.NewFake()
	o := New(Config{MicroVM: fake, WorkspaceRoot: t.TempDir()})

	newVM := func(project string, lastUsed time.Duration) string {
		vm, err := fake.Run(ctx, "tpl")
		if err != nil {
			t.Fatal(err)
		}
		o.leases.Store(project, vm.ID)
		o.lastUse.Store(project, time.Now().Add(-lastUsed))
		return vm.ID
	}
	idleVM := newVM("idle", time.Hour)
	freshVM := newVM("fresh", time.Minute)
	busyVM := newVM("busy", time.Hour)
	o.runs.Store("busy", "session-1")

	if n := o.reapIdle(ctx, 30*time.Minute); n != 1 {
		t.Fatalf("reaped %d, want 1", n)
	}
	state := func(id string) microvm.State {
		vm, err := fake.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return vm.State
	}
	if state(idleVM) != microvm.StateTerminated {
		t.Fatal("idle project was not stopped")
	}
	if state(freshVM) != microvm.StateRunning {
		t.Fatal("recently used project was stopped")
	}
	if state(busyVM) != microvm.StateRunning {
		t.Fatal("project with an active agent run was stopped")
	}
	if _, ok := o.leases.Load("idle"); ok {
		t.Fatal("lease for the stopped project was kept")
	}
}

func TestReapIdleStartsTheClockForProjectsItHasNotSeen(t *testing.T) {
	ctx := context.Background()
	fake := microvm.NewFake()
	o := New(Config{MicroVM: fake, WorkspaceRoot: t.TempDir()})
	vm, _ := fake.Run(ctx, "tpl")
	o.leases.Store("p", vm.ID) // e.g. adopted after an API restart: no lastUse yet

	if n := o.reapIdle(ctx, time.Nanosecond); n != 0 {
		t.Fatalf("reaped %d on first sighting, want 0", n)
	}
	if _, ok := o.lastUse.Load("p"); !ok {
		t.Fatal("clock was not started")
	}
}
