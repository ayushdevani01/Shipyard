package microvm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/ayushdevani01/shipyard/src/service/awscred"
)

// APIVersion is the Lambda MicroVMs control-plane API version from AWS docs.
const APIVersion = "2025-09-09"

// MaxDurationSeconds is the AWS maximumDurationInSeconds ceiling (8 hours).
const MaxDurationSeconds = 28800

// DefaultMaxIdleDurationSeconds / DefaultSuspendedDurationSeconds match common
// AWS idlePolicy examples (15m idle → suspend, 30m suspended retention).
const (
	DefaultMaxIdleDurationSeconds   = 900
	DefaultSuspendedDurationSeconds = 1800
)

// MaxRunHookPayloadBytes is the AWS RunMicrovm runHookPayload max (§9.22 / API).
const MaxRunHookPayloadBytes = 4096

// ErrAWSNotConfigured is returned when an AWS MicroVM client cannot safely operate
// (missing base URL / refusing unsigned remote calls).
var ErrAWSNotConfigured = fmt.Errorf("microvm: AWS client is not configured")

// RequestSigner signs outbound MicroVM control-plane requests (e.g. SigV4).
// Tests may leave Signer nil when BaseURL is loopback-only.
type RequestSigner interface {
	Sign(req *http.Request, body []byte) error
}

// AWSConfig configures the docs-faithful HTTP client for lambda-microvms.
type AWSConfig struct {
	// BaseURL is the service endpoint root, e.g. https://lambda.us-east-1.amazonaws.com
	// or http://127.0.0.1:9 for httptest tests. Required.
	BaseURL string
	// HTTPClient performs requests. Defaults to http.DefaultClient.
	HTTPClient *http.Client
	// Signer signs requests. Required for non-loopback BaseURL (prevents accidental remote calls).
	Signer RequestSigner
	// RunHookPayload is optional per-run payload (≤4096). Empty skips the field.
	RunHookPayload string
	ImageARN       string
	Region         string
	// Idle / duration defaults applied on Run when unset by caller (Client.Run has no options).
	MaxIdleDurationSeconds   int
	SuspendedDurationSeconds int
	MaximumDurationInSeconds int
	AutoResumeEnabled        bool
}

// AWS is a Client backed by the public Lambda MicroVMs HTTP API (2025-09-09).
// It never invents credentials; unsigned remote calls are rejected.
type AWS struct {
	base   *url.URL
	http   *http.Client
	signer RequestSigner
	cfg    AWSConfig
}

// NewAWS builds an AWS MicroVM client. BaseURL is required.
func NewAWS(cfg AWSConfig) (*AWS, error) {
	raw := strings.TrimSpace(cfg.BaseURL)
	if raw == "" {
		return nil, fmt.Errorf("%w: BaseURL is required", ErrAWSNotConfigured)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("microvm: parse BaseURL: %w", err)
	}
	if u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("%w: BaseURL must include scheme and host", ErrAWSNotConfigured)
	}
	if cfg.Signer == nil && !isLoopbackHost(u.Hostname()) {
		return nil, fmt.Errorf("%w: Signer required for non-loopback BaseURL (refusing unsigned remote calls)", ErrAWSNotConfigured)
	}
	if len(cfg.RunHookPayload) > MaxRunHookPayloadBytes {
		return nil, fmt.Errorf("%w: RunHookPayload exceeds %d bytes", ErrInvalidArgument, MaxRunHookPayloadBytes)
	}
	// §9.22: non-empty RunMicrovm.runHookPayload must be a REF, never raw secrets.
	if cfg.RunHookPayload != "" && !strings.HasPrefix(cfg.RunHookPayload, "REF:") {
		return nil, fmt.Errorf("%w: RunHookPayload must be REF:<path>", ErrInvalidArgument)
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = http.DefaultClient
	}
	if cfg.MaxIdleDurationSeconds == 0 {
		cfg.MaxIdleDurationSeconds = DefaultMaxIdleDurationSeconds
	}
	if cfg.SuspendedDurationSeconds == 0 {
		cfg.SuspendedDurationSeconds = DefaultSuspendedDurationSeconds
	}
	if cfg.MaximumDurationInSeconds == 0 {
		cfg.MaximumDurationInSeconds = MaxDurationSeconds
	}
	if cfg.MaximumDurationInSeconds > MaxDurationSeconds {
		cfg.MaximumDurationInSeconds = MaxDurationSeconds
	}
	if cfg.MaximumDurationInSeconds < 1 {
		cfg.MaximumDurationInSeconds = MaxDurationSeconds
	}
	return &AWS{base: u, http: hc, signer: cfg.Signer, cfg: cfg}, nil
}

var _ Client = (*AWS)(nil)

type runMicrovmRequest struct {
	IngressNetworkConnectors []string    `json:"ingressNetworkConnectors,omitempty"`
	EgressNetworkConnectors  []string    `json:"egressNetworkConnectors,omitempty"`
	ImageIdentifier          string      `json:"imageIdentifier"`
	RunHookPayload           string      `json:"runHookPayload,omitempty"`
	MaximumDurationInSeconds int         `json:"maximumDurationInSeconds,omitempty"`
	IdlePolicy               *idlePolicy `json:"idlePolicy,omitempty"`
}

type idlePolicy struct {
	AutoResumeEnabled        bool `json:"autoResumeEnabled"`
	MaxIdleDurationSeconds   int  `json:"maxIdleDurationSeconds"`
	SuspendedDurationSeconds int  `json:"suspendedDurationSeconds"`
}

type microvmAPIResponse struct {
	MicrovmID string `json:"microvmId"`
	Endpoint  string `json:"endpoint"`
	ImageArn  string `json:"imageArn"`
	State     string `json:"state"`
}

type createAuthTokenRequest struct {
	AllowedPorts        []map[string]any `json:"allowedPorts"`
	ExpirationInMinutes int              `json:"expirationInMinutes"`
}

type createAuthTokenResponse struct {
	AuthToken map[string]string `json:"authToken"`
}

func (a *AWS) Run(ctx context.Context, imageID string) (*MicroVM, error) {
	imageID = strings.TrimSpace(imageID)
	if imageID == "" {
		return nil, fmt.Errorf("%w: imageID is required", ErrInvalidArgument)
	}
	body := runMicrovmRequest{
		ImageIdentifier:          imageID,
		RunHookPayload:           a.cfg.RunHookPayload,
		MaximumDurationInSeconds: a.cfg.MaximumDurationInSeconds,
		IdlePolicy: &idlePolicy{
			AutoResumeEnabled:        a.cfg.AutoResumeEnabled,
			MaxIdleDurationSeconds:   a.cfg.MaxIdleDurationSeconds,
			SuspendedDurationSeconds: a.cfg.SuspendedDurationSeconds,
		},
	}
	if a.cfg.Region != "" {
		prefix := "arn:aws:lambda:" + a.cfg.Region + ":aws:network-connector:aws-network-connector:"
		body.IngressNetworkConnectors = []string{prefix + "HTTP_INGRESS"}
		body.EgressNetworkConnectors = []string{prefix + "INTERNET_EGRESS"}
	}
	var out microvmAPIResponse
	if err := a.doJSON(ctx, http.MethodPost, "/"+APIVersion+"/microvms", body, &out); err != nil {
		return nil, err
	}
	return apiToMicroVM(out, imageID), nil
}

func (a *AWS) RunProject(ctx context.Context, _, _ string) (*MicroVM, error) {
	if a.cfg.ImageARN == "" {
		return nil, fmt.Errorf("%w: SHIPYARD_MICROVM_IMAGE_ARN is required", ErrAWSNotConfigured)
	}
	vm, err := a.Run(ctx, a.cfg.ImageARN)
	if err != nil {
		return nil, err
	}
	if vm.ID == "" {
		return nil, fmt.Errorf("microvm: AWS launch response missing MicroVM ID")
	}
	ready, err := a.waitUntilRunning(ctx, vm)
	if err == nil {
		return ready, nil
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if cleanupErr := a.Terminate(cleanup, vm.ID); cleanupErr != nil && cleanupErr != ErrNotFound {
		return nil, fmt.Errorf("%w (could not terminate %s: %v)", err, vm.ID, cleanupErr)
	}
	return nil, err
}

func (a *AWS) waitUntilRunning(ctx context.Context, vm *MicroVM) (*MicroVM, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for vm.State == StatePending {
		id := vm.ID
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("microvm: waiting for %s: %w", id, ctx.Err())
		case <-ticker.C:
			var err error
			vm, err = a.Get(ctx, id)
			if err != nil {
				return nil, fmt.Errorf("microvm: waiting for %s: %w", id, err)
			}
		}
	}
	if vm.State != StateRunning || vm.Endpoint == "" {
		return nil, fmt.Errorf("microvm: %s did not become reachable (state %q)", vm.ID, vm.State)
	}
	return vm, nil
}

type roleRequestSigner struct {
	credentials aws.CredentialsProvider
	region      string
}

func (s roleRequestSigner) Sign(req *http.Request, body []byte) error {
	creds, err := s.credentials.Retrieve(req.Context())
	if err != nil {
		return fmt.Errorf("retrieve AWS credentials: %w", err)
	}
	signer := awscred.SigV4{
		Credentials: awscred.Credentials{AccessKeyID: creds.AccessKeyID, SecretAccessKey: creds.SecretAccessKey, SessionToken: creds.SessionToken},
		Region:      s.region,
		Service:     "lambda",
	}
	return signer.Sign(req, body)
}

func (a *AWS) CreateAuthToken(ctx context.Context, id string, ports []int, ttl time.Duration) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", fmt.Errorf("%w: id is required", ErrInvalidArgument)
	}
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	if ttl > MaxTokenTTL {
		ttl = MaxTokenTTL
	}
	mins := int(ttl.Round(time.Minute) / time.Minute)
	if mins < 1 {
		mins = 1
	}
	allowed := make([]map[string]any, 0, len(ports))
	if len(ports) == 0 {
		allowed = append(allowed, map[string]any{"allPorts": map[string]any{}})
	} else {
		for _, p := range ports {
			allowed = append(allowed, map[string]any{"port": p})
		}
	}
	var out createAuthTokenResponse
	path := "/" + APIVersion + "/microvms/" + url.PathEscape(id) + "/auth-token"
	if err := a.doJSON(ctx, http.MethodPost, path, createAuthTokenRequest{
		AllowedPorts:        allowed,
		ExpirationInMinutes: mins,
	}, &out); err != nil {
		return "", err
	}
	tok := out.AuthToken[AuthTokenHeader]
	if tok == "" {
		// Some gateways lowercase keys; accept case-insensitive map lookup.
		for k, v := range out.AuthToken {
			if strings.EqualFold(k, AuthTokenHeader) {
				tok = v
				break
			}
		}
	}
	if tok == "" {
		return "", fmt.Errorf("microvm: authToken missing %s", AuthTokenHeader)
	}
	return tok, nil
}

func (a *AWS) Suspend(ctx context.Context, id string) error {
	return a.lifecyclePost(ctx, id, "suspend")
}

func (a *AWS) Resume(ctx context.Context, id string) error {
	return a.lifecyclePost(ctx, id, "resume")
}

func (a *AWS) Terminate(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("%w: id is required", ErrInvalidArgument)
	}
	// TerminateMicrovm: DELETE /2025-09-09/microvms/{microvmIdentifier}
	path := "/" + APIVersion + "/microvms/" + url.PathEscape(id)
	return a.doJSON(ctx, http.MethodDelete, path, nil, nil)
}

func (a *AWS) Get(ctx context.Context, id string) (*MicroVM, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, fmt.Errorf("%w: id is required", ErrInvalidArgument)
	}
	var out microvmAPIResponse
	path := "/" + APIVersion + "/microvms/" + url.PathEscape(id)
	if err := a.doJSON(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return apiToMicroVM(out, out.ImageArn), nil
}

func (a *AWS) lifecyclePost(ctx context.Context, id, action string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("%w: id is required", ErrInvalidArgument)
	}
	path := "/" + APIVersion + "/microvms/" + url.PathEscape(id) + "/" + action
	return a.doJSON(ctx, http.MethodPost, path, nil, nil)
}

func (a *AWS) doJSON(ctx context.Context, method, path string, in any, out any) error {
	var body []byte
	var err error
	if in != nil {
		body, err = json.Marshal(in)
		if err != nil {
			return fmt.Errorf("microvm: marshal: %w", err)
		}
	}
	u := *a.base
	u.Path = strings.TrimRight(a.base.Path, "/") + path
	req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("microvm: new request: %w", err)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if a.signer != nil {
		if err := a.signer.Sign(req, body); err != nil {
			return fmt.Errorf("microvm: sign: %w", err)
		}
	} else if !isLoopbackHost(a.base.Hostname()) {
		return ErrAWSNotConfigured
	}
	res, err := a.http.Do(req)
	if err != nil {
		return fmt.Errorf("microvm: http: %w", err)
	}
	defer res.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("microvm: read body: %w", err)
	}
	if res.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if res.StatusCode == http.StatusBadRequest {
		return fmt.Errorf("%w: %s", ErrInvalidArgument, strings.TrimSpace(string(payload)))
	}
	if res.StatusCode == http.StatusConflict {
		return fmt.Errorf("%w: %s", ErrInvalidTransition, strings.TrimSpace(string(payload)))
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("microvm: aws api %s: %s", res.Status, strings.TrimSpace(string(payload)))
	}
	if out == nil || len(payload) == 0 {
		return nil
	}
	if err := json.Unmarshal(payload, out); err != nil {
		return fmt.Errorf("microvm: decode: %w", err)
	}
	return nil
}

func apiToMicroVM(out microvmAPIResponse, fallbackImage string) *MicroVM {
	img := out.ImageArn
	if img == "" {
		img = fallbackImage
	}
	return &MicroVM{
		ID:       out.MicrovmID,
		ImageID:  img,
		State:    mapAWSState(out.State),
		Endpoint: normalizeMicroVMEndpoint(out.Endpoint),
	}
}

// normalizeMicroVMEndpoint ensures dialable HTTPS URLs. AWS returns bare hosts
// like {id}.lambda-microvm.{region}.on.aws (no scheme); orch DialDaemon needs https:// or :443.
func normalizeMicroVMEndpoint(ep string) string {
	ep = strings.TrimSpace(ep)
	if ep == "" || strings.Contains(ep, "://") {
		return ep
	}
	if strings.Contains(strings.ToLower(ep), "lambda-microvm") {
		return "https://" + ep
	}
	return ep
}

func mapAWSState(s string) State {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "PENDING":
		return StatePending
	case "RUNNING":
		return StateRunning
	case "SUSPENDING", "SUSPENDED":
		return StateSuspended
	case "TERMINATING", "TERMINATED":
		return StateTerminated
	default:
		return State(strings.ToLower(s))
	}
}

func isLoopbackHost(host string) bool {
	host = strings.TrimSpace(host)
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// ClientFromEnv selects Fake (default) or AWS HTTP client with SigV4 when creds exist.
//
//	SHIPYARD_MICROVM_BACKEND=fake|aws (default fake)
//	SHIPYARD_MICROVM_API_BASE_URL — optional; defaults to https://lambda.{region}.amazonaws.com
//	SHIPYARD_MICROVM_IMAGE_ARN — required to start a project in AWS
//	SHIPYARD_MICROVM_RUN_HOOK_PAYLOAD — optional ≤4096 REF; default REF:.shipyard/secrets.env
//	Remote requests use the AWS credential chain, including the EC2 instance profile.
//
// Construction does not dial AWS. Requests only happen when Client methods are called.
func ClientFromEnv() (Client, string, error) {
	backend := strings.ToLower(strings.TrimSpace(os.Getenv("SHIPYARD_MICROVM_BACKEND")))
	switch backend {
	case "", "fake":
		return NewFake(), "fake", nil
	case "fargate":
		cli, err := NewFargateFromEnv(context.Background())
		if err != nil {
			return nil, "", err
		}
		return cli, "fargate", nil
	case "aws":
		region := awscred.RegionFromEnv()
		base := strings.TrimSpace(os.Getenv("SHIPYARD_MICROVM_API_BASE_URL"))
		if base == "" {
			base = "https://lambda." + region + ".amazonaws.com"
		}
		payload := strings.TrimSpace(os.Getenv("SHIPYARD_MICROVM_RUN_HOOK_PAYLOAD"))
		if payload == "" {
			payload = "REF:.shipyard/secrets.env"
		}
		cfg := AWSConfig{
			BaseURL:        base,
			RunHookPayload: payload,
			ImageARN:       strings.TrimSpace(os.Getenv("SHIPYARD_MICROVM_IMAGE_ARN")),
			Region:         region,
		}
		u, err := url.Parse(base)
		if err != nil {
			return nil, "", fmt.Errorf("microvm: parse BaseURL: %w", err)
		}
		if !isLoopbackHost(u.Hostname()) {
			awsCfg, err := awsconfig.LoadDefaultConfig(context.Background(), awsconfig.WithRegion(region))
			if err != nil {
				return nil, "", fmt.Errorf("%w: load AWS config: %w", ErrAWSNotConfigured, err)
			}
			cfg.Signer = roleRequestSigner{credentials: awsCfg.Credentials, region: region}
		}
		cli, err := NewAWS(cfg)
		if err != nil {
			return nil, "", err
		}
		return cli, "aws", nil
	default:
		return nil, "", fmt.Errorf("microvm: unknown SHIPYARD_MICROVM_BACKEND %q (want fake, aws or fargate)", backend)
	}
}
