package orch_test

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"github.com/ayushdevani01/shipyard/src/service/orch"
	"google.golang.org/grpc"
)

type abortCapturingDaemon struct {
	shipyardv1.UnimplementedAgentDaemonServer

	aborts     atomic.Int32
	mu         sync.Mutex
	promptSeen chan struct{}
}

func (d *abortCapturingDaemon) Health(_ context.Context, _ *shipyardv1.HealthRequest) (*shipyardv1.HealthReply, error) {
	return &shipyardv1.HealthReply{Ok: true, Version: "test"}, nil
}

func (d *abortCapturingDaemon) Session(stream grpc.BidiStreamingServer[shipyardv1.ClientMsg, shipyardv1.ServerMsg]) error {
	_ = stream.Send(&shipyardv1.ServerMsg{
		Payload: &shipyardv1.ServerMsg_SessionState{
			SessionState: &shipyardv1.SessionState{State: "idle"},
		},
	})
	for {
		msg, err := stream.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		switch msg.GetPayload().(type) {
		case *shipyardv1.ClientMsg_Prompt:
			// Arm the client's promptWait (requires running / agent payload).
			if err := stream.Send(&shipyardv1.ServerMsg{
				Payload: &shipyardv1.ServerMsg_SessionState{
					SessionState: &shipyardv1.SessionState{State: "running"},
				},
			}); err != nil {
				return err
			}
			d.mu.Lock()
			ch := d.promptSeen
			d.mu.Unlock()
			if ch != nil {
				select {
				case <-ch:
				default:
					close(ch)
				}
			}
			// Hold the run open until Abort arrives (do not send done yet).
		case *shipyardv1.ClientMsg_Abort:
			d.aborts.Add(1)
			if err := stream.Send(&shipyardv1.ServerMsg{
				Payload: &shipyardv1.ServerMsg_SessionState{
					SessionState: &shipyardv1.SessionState{State: "done"},
				},
			}); err != nil {
				return err
			}
			// Stay in Session like the real daemon — Abort must not tear down the bidi RPC.
		}
	}
}

func TestGrpcDaemonAbortPropagates(t *testing.T) {
	t.Parallel()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	capture := &abortCapturingDaemon{promptSeen: make(chan struct{})}
	srv := grpc.NewServer()
	shipyardv1.RegisterAgentDaemonServer(srv, capture)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		_ = lis.Close()
	})

	conn, err := orch.DialDaemon(context.Background(), lis.Addr().String(), "")
	if err != nil {
		t.Fatalf("DialDaemon: %v", err)
	}
	defer conn.Close()

	errCh := make(chan error, 1)
	go func() {
		errCh <- conn.SendPrompt(context.Background(), orch.PromptInput{
			Text:     "hold",
			Provider: "opencode",
		}, nil)
	}()

	select {
	case <-capture.promptSeen:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for prompt")
	}

	if err := conn.Abort(context.Background(), "user cancelled"); err != nil {
		t.Fatalf("Abort: %v", err)
	}

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("SendPrompt after abort: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("SendPrompt did not return after Abort")
	}

	if got := capture.aborts.Load(); got != 1 {
		t.Fatalf("aborts = %d, want 1", got)
	}
}

func TestGrpcDaemonSendPromptCancelSendsAbort(t *testing.T) {
	t.Parallel()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	capture := &abortCapturingDaemon{promptSeen: make(chan struct{})}
	srv := grpc.NewServer()
	shipyardv1.RegisterAgentDaemonServer(srv, capture)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		_ = lis.Close()
	})

	conn, err := orch.DialDaemon(context.Background(), lis.Addr().String(), "")
	if err != nil {
		t.Fatalf("DialDaemon: %v", err)
	}
	defer conn.Close()

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- conn.SendPrompt(ctx, orch.PromptInput{
			Text:     "hold",
			Provider: "opencode",
		}, nil)
	}()

	select {
	case <-capture.promptSeen:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for prompt")
	}

	cancel()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("SendPrompt err = %v, want context.Canceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("SendPrompt did not return after cancel")
	}

	deadline := time.Now().Add(2 * time.Second)
	for capture.aborts.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("expected Abort message after ctx cancel")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
