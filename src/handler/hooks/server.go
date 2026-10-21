package hooks

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	runPath       = "/aws/lambda-microvms/runtime/v1/run"
	readyPath     = "/aws/lambda-microvms/runtime/v1/ready"
	validatePath  = "/aws/lambda-microvms/runtime/v1/validate"
	resumePath    = "/aws/lambda-microvms/runtime/v1/resume"
	suspendPath   = "/aws/lambda-microvms/runtime/v1/suspend"
	terminatePath = "/aws/lambda-microvms/runtime/v1/terminate"
	healthPath    = "/health"
	maxRunPayload = 4096
)

type runRequest struct {
	MicroVMID      string `json:"microvmId"`
	RunHookPayload string `json:"runHookPayload"`
}

// LifecycleStop kills agent process groups before flush (§9.18: TERM→KILL → flush → 200).
type LifecycleStop func(ctx context.Context) error

// LifecycleFlush is called on suspend/terminate after stop, before acknowledging (§9.5 / §9.18: flush S3).
type LifecycleFlush func(ctx context.Context) error

type Server struct {
	envDir  string
	workDir string
	stop    LifecycleStop
	flush   LifecycleFlush

	mu          sync.Mutex
	lastEnvFile string
}

type Option func(*Server)

func WithEnvDir(dir string) Option {
	return func(s *Server) {
		s.envDir = dir
	}
}

// WithWorkDir sets the agent workspace root (secrets live at
// workDir/.shipyard/secrets.env; orch writes them before posting REF to /run).
func WithWorkDir(dir string) Option {
	return func(s *Server) {
		s.workDir = dir
	}
}

// WithLifecycleStop registers a pre-flush kill callback for suspend/terminate.
func WithLifecycleStop(fn LifecycleStop) Option {
	return func(s *Server) {
		s.stop = fn
	}
}

// WithLifecycleFlush registers a callback for suspend/terminate (e.g. sync.Daemon.Flush).
func WithLifecycleFlush(fn LifecycleFlush) Option {
	return func(s *Server) {
		s.flush = fn
	}
}

// SetLifecycleStop updates the suspend/terminate kill callback after construction.
func (s *Server) SetLifecycleStop(fn LifecycleStop) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stop = fn
}

// SetLifecycleFlush updates the suspend/terminate flush callback after construction.
func (s *Server) SetLifecycleFlush(fn LifecycleFlush) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flush = fn
}

// WorkDir returns the configured agent workspace root (empty if unset).
func (s *Server) WorkDir() string {
	return s.workDir
}

func NewServer(opts ...Option) *Server {
	s := &Server{}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(runPath, s.handleRun)
	mux.HandleFunc(readyPath, s.handleNoop)
	mux.HandleFunc(validatePath, s.handleNoop)
	mux.HandleFunc(resumePath, s.handleNoop)
	mux.HandleFunc(suspendPath, s.handleLifecycle)
	mux.HandleFunc(terminatePath, s.handleLifecycle)
	mux.HandleFunc(healthPath, s.handleHealth)
	return mux
}

func (s *Server) LastEnvFile() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastEnvFile
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	var req runRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if len(req.RunHookPayload) > maxRunPayload {
		http.Error(w, "runHookPayload exceeds 4096 bytes", http.StatusBadRequest)
		return
	}
	// §9.22: non-empty payloads must be REF:<path> — never raw KEY=value secrets.
	if req.RunHookPayload != "" && !strings.HasPrefix(req.RunHookPayload, "REF:") {
		http.Error(w, "runHookPayload must be REF:<path>", http.StatusBadRequest)
		return
	}

	envPath, err := s.writeEnvFile(req.MicroVMID, req.RunHookPayload)
	if err != nil {
		http.Error(w, "failed to write env file", http.StatusInternalServerError)
		return
	}

	s.mu.Lock()
	s.lastEnvFile = envPath
	s.mu.Unlock()

	w.WriteHeader(http.StatusOK)
}

func (s *Server) writeEnvFile(microvmID, payload string) (string, error) {
	dir := s.envDir
	if dir == "" {
		dir = os.TempDir()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}

	name := fmt.Sprintf("shipyard-%s.env", microvmID)
	if microvmID == "" {
		name = "shipyard-run.env"
	}
	path := filepath.Join(dir, name)

	if err := os.WriteFile(path, []byte(payload), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func (s *Server) handleNoop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleLifecycle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.Lock()
	stop := s.stop
	flush := s.flush
	s.mu.Unlock()
	// §9.18: TERM→KILL agents → flush S3 → 200
	if stop != nil {
		if err := stop(r.Context()); err != nil {
			http.Error(w, "lifecycle stop failed", http.StatusInternalServerError)
			return
		}
	}
	if flush != nil {
		if err := flush(r.Context()); err != nil {
			http.Error(w, "lifecycle flush failed", http.StatusInternalServerError)
			return
		}
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.WriteHeader(http.StatusOK)
}
