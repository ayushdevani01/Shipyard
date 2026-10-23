package deploy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// CaddyRouter registers routes via the Caddy Admin API.
//
// Upsert uses DELETE /id/{id} (idempotent) then POST to the HTTP server's
// routes array with an @id field. Plain PUT /id/{id} cannot create unknown
// IDs (Caddy returns "unknown object ID"), and PUT on an existing routes
// array index inserts rather than replaces — so DELETE+POST is the
// idempotent Admin API pattern. Full-config POST /load is never used.
type CaddyRouter struct {
	adminURL     string
	baseDomain   string
	upstreamHost string
	serverName   string
	client       *http.Client
}

// NewCaddyRouter returns a Router that talks to Caddy's admin endpoint.
// Upstream dials default to 127.0.0.1; use WithUpstreamHost for Docker Compose
// (e.g. "host.docker.internal") when Caddy cannot reach the host via loopback.
// HTTP server name defaults to "srv0" (Caddyfile single-site adapt).
func NewCaddyRouter(adminURL, baseDomain string) *CaddyRouter {
	if baseDomain == "" {
		baseDomain = "shipyard.local"
	}
	return &CaddyRouter{
		adminURL:     strings.TrimRight(adminURL, "/"),
		baseDomain:   baseDomain,
		upstreamHost: "127.0.0.1",
		serverName:   "srv0",
		client:       http.DefaultClient,
	}
}

// WithUpstreamHost sets the host used in reverse_proxy dial addresses.
// Empty host is ignored (keeps the current value). Returns the receiver for chaining.
func (r *CaddyRouter) WithUpstreamHost(host string) *CaddyRouter {
	if host != "" {
		r.upstreamHost = host
	}
	return r
}

// WithServerName sets the Caddy HTTP server key used when appending routes
// (default "srv0"). Empty name is ignored.
func (r *CaddyRouter) WithServerName(name string) *CaddyRouter {
	if name != "" {
		r.serverName = name
	}
	return r
}

type caddyRoute struct {
	ID       string         `json:"@id"`
	Match    []caddyMatcher `json:"match"`
	Handle   []caddyHandler `json:"handle"`
	Terminal bool           `json:"terminal"`
}

type caddyMatcher struct {
	Host []string `json:"host"`
}

type caddyHandler struct {
	Handler   string          `json:"handler"`
	Upstreams []caddyUpstream `json:"upstreams"`
}

type caddyUpstream struct {
	Dial string `json:"dial"`
}

// SetRoute upserts an @id reverse_proxy route for projectID → upstreamHost:hostPort.
// It DELETEs any existing /id/route-{projectID} (404 ignored), then POSTs the
// route onto /config/apps/http/servers/{server}/routes with @id set.
func (r *CaddyRouter) SetRoute(ctx context.Context, projectID string, hostPort int) error {
	routeID := routeIDFor(projectID)
	if err := r.deleteID(ctx, routeID); err != nil {
		return err
	}

	body, err := json.Marshal(caddyRoute{
		ID: routeID,
		Match: []caddyMatcher{{
			Host: []string{fmt.Sprintf("%s.%s", projectID, r.baseDomain)},
		}},
		Handle: []caddyHandler{{
			Handler: "reverse_proxy",
			Upstreams: []caddyUpstream{{
				Dial: fmt.Sprintf("%s:%d", r.upstreamHost, hostPort),
			}},
		}},
		Terminal: true,
	})
	if err != nil {
		return fmt.Errorf("deploy: marshal caddy route: %w", err)
	}

	path := fmt.Sprintf("/config/apps/http/servers/%s/routes", r.serverName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.adminURL+path, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("deploy: caddy request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := r.client.Do(req)
	if err != nil {
		return fmt.Errorf("deploy: caddy set route: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("deploy: caddy set route: status %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	return nil
}

// DeleteRoute DELETEs the @id route for projectID.
// A 404 response is treated as success (idempotent undeploy).
func (r *CaddyRouter) DeleteRoute(ctx context.Context, projectID string) error {
	return r.deleteID(ctx, routeIDFor(projectID))
}

func (r *CaddyRouter) deleteID(ctx context.Context, routeID string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, r.adminURL+"/id/"+routeID, nil)
	if err != nil {
		return fmt.Errorf("deploy: caddy request: %w", err)
	}

	resp, err := r.client.Do(req)
	if err != nil {
		return fmt.Errorf("deploy: caddy delete route: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("deploy: caddy delete route: status %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	return nil
}

func routeIDFor(projectID string) string {
	return "route-" + projectID
}

var _ Router = (*CaddyRouter)(nil)
