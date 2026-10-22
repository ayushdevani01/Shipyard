package orch_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/orch"
)

func TestProjectConversationIsStableAndOwnerScoped(t *testing.T) {
	o := testOrchestrator(t, "")
	ctx := context.Background()
	project, err := o.CreateProject(ctx, "owner", "shipyard", orch.CreateProjectInput{Name: "Conversation", Template: "nextjs-postgres"})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			session, err := o.EnsureProjectSession(ctx, "owner", "shipyard", project.ID)
			if err != nil || session.ID != "project-"+project.ID {
				t.Errorf("session=%+v err=%v", session, err)
			}
		}()
	}
	wg.Wait()
	if _, err = o.EnsureProjectSession(ctx, "intruder", "shipyard", project.ID); !errors.Is(err, repo.ErrNotFound) {
		t.Fatal("cross-owner conversation accepted")
	}
}
