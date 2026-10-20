package auth

import "context"

type contextKey struct{}

// User is the authenticated caller extracted from a verified JWT or dev bypass.
// Scoping uses Sub (owner) and Aud (app) only — there is no tenant_id claim.
type User struct {
	Sub       string // JWT "sub": stable owner identity
	Aud       string // JWT "aud": AuthService app id
	Email     string // optional "email" claim
	Login     string `json:"login,omitempty"`
	AvatarURL string `json:"avatarUrl,omitempty"`
	DevMode   bool   `json:"devMode,omitempty"`
}

// DevUser is returned for local development bypass.
var DevUser = User{
	Sub:     "dev-user",
	Aud:     "dev",
	Email:   "dev@local",
	DevMode: true,
}

// TenantID returns the resource-ownership id for this user.
// It is an alias of Sub — Shipyard does not read a tenant_id JWT claim.
func (u User) TenantID() string {
	return u.Sub
}

// Scope returns the (owner, app) pair used to isolate persisted resources.
// OwnerSub is Sub; AppAud is Aud. No separate tenant_id is involved.
func (u User) Scope() Scope {
	return Scope{
		OwnerSub: u.Sub,
		AppAud:   u.Aud,
	}
}

// Scope identifies resources owned by a user (OwnerSub) within one AuthService
// app (AppAud). Callers should key data by both fields, not by a tenant_id.
type Scope struct {
	OwnerSub string
	AppAud   string
}

// UserFromContext returns the authenticated user attached by Middleware.
func UserFromContext(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(contextKey{}).(User)
	return u, ok
}

func withUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, contextKey{}, u)
}
