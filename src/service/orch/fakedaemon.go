package orch

import (
	"context"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"google.golang.org/grpc"
)

type testDaemon struct {
	shipyardv1.UnimplementedAgentDaemonServer
}

func (d *testDaemon) Health(_ context.Context, _ *shipyardv1.HealthRequest) (*shipyardv1.HealthReply, error) {
	return &shipyardv1.HealthReply{Ok: true, Version: "test"}, nil
}

func (d *testDaemon) Session(stream grpc.BidiStreamingServer[shipyardv1.ClientMsg, shipyardv1.ServerMsg]) error {
	// Match production daemonrpc.Server: emit idle on connect so CP can remint
	// publish callbacks before the first Prompt (§9.22 gRPC Session).
	if err := stream.Send(&shipyardv1.ServerMsg{
		Payload: &shipyardv1.ServerMsg_SessionState{
			SessionState: &shipyardv1.SessionState{State: "idle", PreviewUrl: "http://preview.test"},
		},
	}); err != nil {
		return err
	}

	for {
		msg, err := stream.Recv()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		if msg.GetAbort() != nil {
			if err := stream.Send(&shipyardv1.ServerMsg{
				Payload: &shipyardv1.ServerMsg_SessionState{
					SessionState: &shipyardv1.SessionState{State: "done", PreviewUrl: "http://preview.test"},
				},
			}); err != nil {
				return err
			}
			continue
		}
		prompt := msg.GetPrompt()
		if prompt == nil {
			continue
		}

		if err := stream.Send(&shipyardv1.ServerMsg{
			Payload: &shipyardv1.ServerMsg_SessionState{
				SessionState: &shipyardv1.SessionState{State: "running", PreviewUrl: "http://preview.test"},
			},
		}); err != nil {
			return err
		}

		events := []struct {
			kind string
			text string
		}{
			{"agent_thinking", fmt.Sprintf("thinking: %s", prompt.GetText())},
			{"build_log", fmt.Sprintf("[%s] running", prompt.GetProvider())},
			{"app_stdout", "ready on :3000"},
			{"output_truncated", "daemon buffer capped"},
		}
		for _, e := range events {
			var out *shipyardv1.ServerMsg
			switch e.kind {
			case "agent_thinking":
				out = &shipyardv1.ServerMsg{
					Payload: &shipyardv1.ServerMsg_AgentThinking{
						AgentThinking: &shipyardv1.AgentEvent{Text: e.text, TsUnixMs: time.Now().UnixMilli()},
					},
				}
			case "build_log":
				out = &shipyardv1.ServerMsg{
					Payload: &shipyardv1.ServerMsg_BuildLog{
						BuildLog: &shipyardv1.AgentEvent{Text: e.text, TsUnixMs: time.Now().UnixMilli()},
					},
				}
			case "app_stdout":
				out = &shipyardv1.ServerMsg{
					Payload: &shipyardv1.ServerMsg_AppStdout{
						AppStdout: &shipyardv1.AgentEvent{Text: e.text, TsUnixMs: time.Now().UnixMilli()},
					},
				}
			case "output_truncated":
				out = &shipyardv1.ServerMsg{
					Payload: &shipyardv1.ServerMsg_OutputTruncated{
						OutputTruncated: &shipyardv1.AgentEvent{Text: e.text, TsUnixMs: time.Now().UnixMilli()},
					},
				}
			}
			if err := stream.Send(out); err != nil {
				return err
			}
		}
		if err := stream.Send(&shipyardv1.ServerMsg{
			Payload: &shipyardv1.ServerMsg_SessionState{
				SessionState: &shipyardv1.SessionState{State: "done", PreviewUrl: "http://preview.test"},
			},
		}); err != nil {
			return err
		}
	}
}

// StartTestDaemon runs a fake AgentDaemon gRPC server for tests.
func StartTestDaemon(t *testing.T) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := grpc.NewServer()
	shipyardv1.RegisterAgentDaemonServer(srv, &testDaemon{})
	go func() {
		_ = srv.Serve(lis)
	}()
	t.Cleanup(func() {
		srv.Stop()
		_ = lis.Close()
	})
	return lis.Addr().String()
}
