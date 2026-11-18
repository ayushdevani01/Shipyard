package orch

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"

	"github.com/ayushdevani01/shipyard/src/service/stream"
)

const daemonGRPCPort = 50051

// daemonKeepalive tunes HTTP/2 pings for long-lived MicroVM daemon connections.
// grpc-go clamps Time below 10s to 10s. Coordinate server EnforcementPolicy.MinTime
// (PermitWithoutStream) with these values — see docs/research/grpc_lambda_microvm_verifier.md.
var daemonKeepalive = keepalive.ClientParameters{
	Time:                30 * time.Second, // detect dead TCP / idle proxy kills (30–60s typical)
	Timeout:             10 * time.Second, // fail fast if ping ack missing (default is 20s)
	PermitWithoutStream: true,             // idle gaps between Session RPCs still need liveness
}

// DaemonConn talks to the agent daemon over gRPC.
type DaemonConn interface {
	Health(ctx context.Context) error
	SendPrompt(ctx context.Context, req PromptInput, publish func(stream.Event)) error
	// Abort cancels the in-flight agent run on the open Session stream.
	// It is a no-op when no Session is open.
	Abort(ctx context.Context, reason string) error
	Close() error
}

// microvmProxyCredentials attaches Lambda MicroVM proxy headers on every RPC.
// AWS maps HTTP headers X-aws-proxy-auth / X-aws-proxy-port / X-aws-proxy-force-h2
// to gRPC metadata keys (lowercase).
type microvmProxyCredentials struct {
	authToken  string
	proxyPort  string
	forceH2    bool
	requireTLS bool
}

func (c microvmProxyCredentials) GetRequestMetadata(_ context.Context, _ ...string) (map[string]string, error) {
	md := make(map[string]string)
	if c.authToken != "" {
		md["x-aws-proxy-auth"] = c.authToken
	}
	if c.proxyPort != "" {
		md["x-aws-proxy-port"] = c.proxyPort
	}
	if c.forceH2 {
		md["x-aws-proxy-force-h2"] = "true"
	}
	return md, nil
}

func (c microvmProxyCredentials) RequireTransportSecurity() bool {
	return c.requireTLS
}

// DialDaemon opens a gRPC connection to addr with the MicroVM auth token.
// addr may be host:port (local Fake) or an https:// MicroVM endpoint URL.
func DialDaemon(ctx context.Context, addr, authToken string) (DaemonConn, error) {
	opts, authority, err := daemonDialOptions(addr, authToken)
	if err != nil {
		return nil, err
	}
	conn, err := grpc.NewClient(authority, opts...)
	if err != nil {
		return nil, fmt.Errorf("orch: dial daemon: %w", err)
	}

	client := shipyardv1.NewAgentDaemonClient(conn)
	reply, err := client.Health(ctx, &shipyardv1.HealthRequest{})
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("orch: daemon health: %w", err)
	}
	if reply == nil || !reply.GetOk() {
		_ = conn.Close()
		return nil, fmt.Errorf("orch: daemon unhealthy")
	}

	return &grpcDaemon{conn: conn, client: client}, nil
}

// promptWait tracks one in-flight SendPrompt until armed session_state done/error.
type promptWait struct {
	ch    chan error
	armed bool // true after session_state "running" for this prompt
	prov  string
}

type grpcDaemon struct {
	conn    *grpc.ClientConn
	client  shipyardv1.AgentDaemonClient
	mu      sync.Mutex
	sendMu  sync.Mutex // serializes ClientMsg sends (Prompt/Abort) on the bidi stream
	stream  grpc.BidiStreamingClient[shipyardv1.ClientMsg, shipyardv1.ServerMsg]
	recvErr error

	pubMu   sync.Mutex
	publish func(stream.Event)

	waitMu sync.Mutex
	wait   *promptWait
}

func (d *grpcDaemon) Health(ctx context.Context) error {
	_, err := d.client.Health(ctx, &shipyardv1.HealthRequest{})
	return err
}

func (d *grpcDaemon) SendPrompt(ctx context.Context, req PromptInput, publish func(stream.Event)) error {
	// Register publish before opening Session so idle session_state / early
	// app_stdout from recvLoop are not dropped on the race before assignment.
	d.pubMu.Lock()
	d.publish = publish
	d.pubMu.Unlock()

	stream, err := d.ensureSession()
	if err != nil {
		return err
	}

	waitCh := make(chan error, 1)
	d.waitMu.Lock()
	d.wait = &promptWait{ch: waitCh, prov: req.Provider}
	d.waitMu.Unlock()
	defer func() {
		d.waitMu.Lock()
		if d.wait != nil && d.wait.ch == waitCh {
			d.wait = nil
		}
		d.waitMu.Unlock()
	}()

	msg := &shipyardv1.ClientMsg{
		Payload: &shipyardv1.ClientMsg_Prompt{
			Prompt: &shipyardv1.Prompt{
				Text:            req.Text,
				Model:           req.Model,
				Provider:        req.Provider,
				WorkDir:         req.WorkDir,
				Variant:         req.Variant,
				Agent:           req.Agent,
				Command:         req.Command,
				ChatId:          req.ChatID,
				ModelConnection: req.modelConnection,
			},
		},
	}
	for _, attachment := range req.Attachments {
		msg.GetPrompt().Attachments = append(msg.GetPrompt().Attachments, &shipyardv1.PromptAttachment{Path: attachment.Path, Mime: attachment.Mime, Name: attachment.Name, Content: attachment.Content})
	}
	for _, element := range req.Elements {
		msg.GetPrompt().Elements = append(msg.GetPrompt().Elements, &shipyardv1.ElementContext{File: element.File, Line: element.Line, Col: element.Col, Tag: element.Tag, Text: element.Text})
	}
	if req.Element != nil {
		msg.GetPrompt().Element = &shipyardv1.ElementContext{
			File: req.Element.File,
			Line: req.Element.Line,
			Col:  req.Element.Col,
			Tag:  req.Element.Tag,
			Text: req.Element.Text,
		}
	}

	d.sendMu.Lock()
	err = stream.Send(msg)
	d.sendMu.Unlock()
	if err != nil {
		return fmt.Errorf("orch: send prompt: %w", err)
	}

	// If the caller's ctx is cancelled while waiting, send Abort so the
	// daemon cancels the provider run (KillGroup / OpenCode session abort).
	waitDone := make(chan struct{})
	defer close(waitDone)
	go func() {
		select {
		case <-ctx.Done():
			_ = d.Abort(context.Background(), "context cancelled")
		case <-waitDone:
		}
	}()

	select {
	case <-ctx.Done():
		// Prefer the armed done/error from Abort when it arrives first; otherwise
		// surface the caller's cancellation.
		select {
		case err := <-waitCh:
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		case <-time.After(2 * time.Second):
			return ctx.Err()
		}
	case err := <-waitCh:
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
}

func (d *grpcDaemon) ensureSession() (grpc.BidiStreamingClient[shipyardv1.ClientMsg, shipyardv1.ServerMsg], error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.stream != nil {
		return d.stream, nil
	}
	// Session outlives a single prompt ctx so Abort can cancel an in-flight
	// run without tearing down the bidi RPC (and so reused conns stay warm).
	s, err := d.client.Session(context.Background())
	if err != nil {
		return nil, fmt.Errorf("orch: open session stream: %w", err)
	}
	d.stream = s
	d.recvErr = nil
	go d.recvLoop(s)
	return s, nil
}

// recvLoop continuously consumes ServerMsg so app_stdout and other events
// reach the publish callback even between prompts.
func (d *grpcDaemon) recvLoop(s grpc.BidiStreamingClient[shipyardv1.ClientMsg, shipyardv1.ServerMsg]) {
	for {
		serverMsg, err := s.Recv()
		if err != nil {
			d.mu.Lock()
			if d.stream != s {
				d.mu.Unlock()
				return
			}
			d.recvErr = err
			d.stream = nil
			d.mu.Unlock()
			d.failWait(err)
			return
		}
		evt, ok := serverMsgToEvent(serverMsg)
		if ok {
			d.pubMu.Lock()
			pub := d.publish
			d.pubMu.Unlock()
			if pub != nil {
				pub(evt)
			}
		}
		// Arm on running or any agent payload so daemons that omit "running"
		// still complete; ignore idle/done until armed to drop stale terminals.
		switch serverMsg.GetPayload().(type) {
		case *shipyardv1.ServerMsg_AgentThinking,
			*shipyardv1.ServerMsg_AgentMessage,
			*shipyardv1.ServerMsg_StructuredEvent,
			*shipyardv1.ServerMsg_BuildLog,
			*shipyardv1.ServerMsg_AppStdout,
			*shipyardv1.ServerMsg_Error,
			*shipyardv1.ServerMsg_OutputTruncated:
			d.armWait()
		}
		if st := serverMsg.GetSessionState(); st != nil {
			switch st.GetState() {
			case "running":
				d.armWait()
			case "done":
				// Do not arm here: a buffered pre-prompt "done" must not
				// complete SendPrompt. Abort and agent/running payloads arm.
				d.completeWait(nil)
			case "error":
				d.waitMu.Lock()
				prov := ""
				if d.wait != nil {
					prov = d.wait.prov
				}
				d.waitMu.Unlock()
				d.completeWait(fmt.Errorf("orch: daemon provider %q failed", prov))
			}
		}
	}
}

func (d *grpcDaemon) armWait() {
	d.waitMu.Lock()
	defer d.waitMu.Unlock()
	if d.wait != nil {
		d.wait.armed = true
	}
}

func (d *grpcDaemon) completeWait(err error) {
	d.waitMu.Lock()
	w := d.wait
	if w == nil || !w.armed {
		d.waitMu.Unlock()
		return
	}
	d.wait = nil
	d.waitMu.Unlock()
	w.ch <- err
}

func (d *grpcDaemon) failWait(err error) {
	d.waitMu.Lock()
	w := d.wait
	d.wait = nil
	d.waitMu.Unlock()
	if w == nil {
		return
	}
	// Prefer a clean completion if the stream ends after an armed run was
	// already terminal-signaled; otherwise surface the recv error.
	select {
	case w.ch <- err:
	default:
	}
}

func (d *grpcDaemon) Abort(_ context.Context, reason string) error {
	d.mu.Lock()
	stream := d.stream
	d.mu.Unlock()
	if stream == nil {
		return nil
	}
	// Arm so a following session_state done completes SendPrompt even when
	// Abort races ahead of "running" (empty-reason Abort emits no agent payload).
	d.armWait()
	d.sendMu.Lock()
	defer d.sendMu.Unlock()
	if err := stream.Send(&shipyardv1.ClientMsg{
		Payload: &shipyardv1.ClientMsg_Abort{
			Abort: &shipyardv1.Abort{Reason: reason},
		},
	}); err != nil {
		return fmt.Errorf("orch: send abort: %w", err)
	}
	return nil
}

func (d *grpcDaemon) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.stream != nil {
		_ = d.stream.CloseSend()
		d.stream = nil
	}
	if d.conn != nil {
		return d.conn.Close()
	}
	return nil
}

func serverMsgToEvent(msg *shipyardv1.ServerMsg) (stream.Event, bool) {
	if msg == nil {
		return stream.Event{}, false
	}
	ts := time.Now().UnixMilli()
	switch p := msg.GetPayload().(type) {
	case *shipyardv1.ServerMsg_StructuredEvent:
		if !json.Valid([]byte(p.StructuredEvent.GetText())) {
			return stream.Event{}, false
		}
		return stream.NewEvent(stream.EventAgentEvent, json.RawMessage(p.StructuredEvent.GetText()), tsOr(p.StructuredEvent.GetTsUnixMs(), ts)), true
	case *shipyardv1.ServerMsg_AgentThinking:
		return stream.NewEvent(stream.EventAgentThinking, map[string]string{"text": p.AgentThinking.GetText()}, tsOr(p.AgentThinking.GetTsUnixMs(), ts)), true
	case *shipyardv1.ServerMsg_AgentMessage:
		return stream.NewEvent(stream.EventAgentMessage, map[string]string{"text": p.AgentMessage.GetText()}, tsOr(p.AgentMessage.GetTsUnixMs(), ts)), true
	case *shipyardv1.ServerMsg_BuildLog:
		return stream.NewEvent(stream.EventBuildLog, map[string]string{"text": p.BuildLog.GetText()}, tsOr(p.BuildLog.GetTsUnixMs(), ts)), true
	case *shipyardv1.ServerMsg_AppStdout:
		return stream.NewEvent(stream.EventAppStdout, map[string]string{"text": p.AppStdout.GetText()}, tsOr(p.AppStdout.GetTsUnixMs(), ts)), true
	case *shipyardv1.ServerMsg_Error:
		return stream.NewEvent(stream.EventError, map[string]string{"text": p.Error.GetText()}, tsOr(p.Error.GetTsUnixMs(), ts)), true
	case *shipyardv1.ServerMsg_OutputTruncated:
		return stream.NewEvent(stream.EventOutputTruncated, map[string]string{"text": p.OutputTruncated.GetText()}, tsOr(p.OutputTruncated.GetTsUnixMs(), ts)), true
	case *shipyardv1.ServerMsg_SessionState:
		return stream.NewEvent(stream.EventSessionState, map[string]string{
			"state":       p.SessionState.GetState(),
			"preview_url": p.SessionState.GetPreviewUrl(),
		}, ts), true
	default:
		return stream.Event{}, false
	}
}

func tsOr(v int64, fallback int64) int64 {
	if v != 0 {
		return v
	}
	return fallback
}

// Ensure microvmProxyCredentials satisfies grpc PerRPCCredentials at compile time.
var _ credentials.PerRPCCredentials = microvmProxyCredentials{}
