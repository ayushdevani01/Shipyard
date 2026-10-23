package deploy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"

	"github.com/ayushdevani01/shipyard/src/service/awscred"
)

// ECRAuthorizer obtains docker registry credentials before an ECR push.
type ECRAuthorizer interface {
	Authorize(ctx context.Context, registryHost string) error
}

// ecrHTTPAuth calls ECR GetAuthorizationToken (SigV4, no AWS SDK) then
// `docker login --password-stdin`. Used only when SHIPYARD_ECR_PUSH is enabled.
type ecrHTTPAuth struct {
	endpoint string
	region   string
	client   *http.Client
	signer   *awscred.SigV4
	// loginFn is optional; tests inject a stub. Defaults to dockerLoginStdin.
	loginFn func(ctx context.Context, host, user, pass string) error
}

// NewECRHTTPAuth builds an authorizer for api.ecr.{region}.amazonaws.com.
// endpoint empty → https://api.ecr.{region}.amazonaws.com
func NewECRHTTPAuth(region, endpoint string, creds awscred.Credentials, hc *http.Client) (*ecrHTTPAuth, error) {
	region = strings.TrimSpace(region)
	if region == "" {
		region = awscred.RegionFromEnv()
	}
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		endpoint = "https://api.ecr." + region + ".amazonaws.com"
	}
	if _, err := url.Parse(endpoint); err != nil {
		return nil, fmt.Errorf("deploy: ecr endpoint: %w", err)
	}
	if hc == nil {
		hc = http.DefaultClient
	}
	return &ecrHTTPAuth{
		endpoint: strings.TrimRight(endpoint, "/"),
		region:   region,
		client:   hc,
		signer: &awscred.SigV4{
			Credentials: creds,
			Region:      region,
			Service:     "ecr",
		},
		loginFn: dockerLoginStdin,
	}, nil
}

// NewECRAuthorizerFromEnv returns a GetAuthorizationToken authorizer when AWS
// credentials are present. endpoint may be overridden with SHIPYARD_ECR_ENDPOINT.
func NewECRAuthorizerFromEnv() (ECRAuthorizer, bool) {
	creds, ok := awscred.FromEnv()
	if !ok {
		return nil, false
	}
	auth, err := NewECRHTTPAuth(awscred.RegionFromEnv(), os.Getenv("SHIPYARD_ECR_ENDPOINT"), creds, nil)
	if err != nil {
		return nil, false
	}
	return auth, true
}

func (a *ecrHTTPAuth) Authorize(ctx context.Context, registryHost string) error {
	if a == nil {
		return fmt.Errorf("deploy: ecr authorizer is nil")
	}
	registryHost = strings.TrimSpace(registryHost)
	if registryHost == "" {
		return fmt.Errorf("deploy: ecr registry host is empty")
	}
	user, pass, err := a.getAuthorizationToken(ctx)
	if err != nil {
		return err
	}
	login := a.loginFn
	if login == nil {
		login = dockerLoginStdin
	}
	return login(ctx, registryHost, user, pass)
}

func (a *ecrHTTPAuth) getAuthorizationToken(ctx context.Context) (user, pass string, err error) {
	payload := []byte("{}")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.endpoint+"/", bytes.NewReader(payload))
	if err != nil {
		return "", "", fmt.Errorf("deploy: ecr request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "AmazonEC2ContainerRegistry_V20150921.GetAuthorizationToken")
	if err := a.signer.Sign(req, payload); err != nil {
		return "", "", fmt.Errorf("deploy: ecr sign: %w", err)
	}
	res, err := a.client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("deploy: ecr GetAuthorizationToken: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return "", "", err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return "", "", fmt.Errorf("deploy: ecr GetAuthorizationToken: %s: %s", res.Status, strings.TrimSpace(string(raw)))
	}
	var out struct {
		AuthorizationData []struct {
			AuthorizationToken string `json:"authorizationToken"`
		} `json:"authorizationData"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", "", fmt.Errorf("deploy: ecr token decode: %w", err)
	}
	if len(out.AuthorizationData) == 0 || out.AuthorizationData[0].AuthorizationToken == "" {
		return "", "", fmt.Errorf("deploy: ecr GetAuthorizationToken: empty authorizationData")
	}
	decoded, err := base64.StdEncoding.DecodeString(out.AuthorizationData[0].AuthorizationToken)
	if err != nil {
		return "", "", fmt.Errorf("deploy: ecr token base64: %w", err)
	}
	parts := strings.SplitN(string(decoded), ":", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("deploy: ecr token: expected user:pass")
	}
	return parts[0], parts[1], nil
}

func dockerLoginStdin(ctx context.Context, host, user, pass string) error {
	cmd := exec.CommandContext(ctx, "docker", "login", "--username", user, "--password-stdin", host)
	cmd.Stdin = strings.NewReader(pass)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("deploy: docker login: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// registryHostFromTag extracts the registry host from an image reference
// like "123.dkr.ecr.us-east-1.amazonaws.com/shipyard/app:latest".
func registryHostFromTag(tag string) string {
	tag = strings.TrimSpace(tag)
	if i := strings.IndexByte(tag, '/'); i > 0 {
		return tag[:i]
	}
	return tag
}
