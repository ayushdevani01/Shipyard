// Command shipyard-fargate-probe launches one real Fargate agent task through the
// same code the API uses, dials its daemon, and stops it. Run it on the control-plane
// instance with the agent environment loaded (see /etc/shipyard/agent*.env). It
// creates an EFS access point and a task definition named after the probe project.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/microvm"
	"github.com/ayushdevani01/shipyard/src/service/orch"
)

func main() {
	project := flag.String("project", fmt.Sprintf("probe-%d", time.Now().Unix()), "project id to use")
	keep := flag.Bool("keep", false, "leave the task running")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()

	fg, err := microvm.NewFargateFromEnv(ctx)
	if err != nil {
		fail("config", err)
	}
	start := time.Now()
	vm, err := fg.RunProject(ctx, *project, "probe")
	if err != nil {
		fail("RunProject", err)
	}
	fmt.Printf("task running after %s: id=%s endpoint=%s hooks=%s\n", time.Since(start).Round(time.Second), vm.ID, vm.Endpoint, vm.HooksAddr)
	fmt.Printf("project=%s\n", *project)
	if !*keep {
		defer func() {
			if err := fg.Terminate(context.Background(), vm.ID); err != nil {
				fmt.Fprintln(os.Stderr, "terminate:", err)
				return
			}
			fmt.Println("task stopped")
		}()
	}

	t0 := time.Now()
	conn, err := orch.DialDaemon(ctx, vm.Endpoint, "")
	if err != nil {
		fail("daemon health", err)
	}
	defer conn.Close()
	fmt.Printf("daemon healthy over the private network in %s\n", time.Since(t0).Round(time.Millisecond))

	got, err := fg.Get(ctx, vm.ID)
	if err != nil || got.State != microvm.StateRunning {
		fail("Get", fmt.Errorf("state=%v err=%v", got, err))
	}
	fmt.Println("Get reports running")
}

func fail(what string, err error) {
	fmt.Fprintf(os.Stderr, "FAIL %s: %v\n", what, err)
	os.Exit(1)
}
