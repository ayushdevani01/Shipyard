package githubapp_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/github"
)

func TestVerifySignatureValid(t *testing.T) {
	t.Parallel()

	secret := []byte("super-secret")
	payload := []byte(`{"zen":"Design for failure."}`)

	mac := hmac.New(sha256.New, secret)
	mac.Write(payload)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	if err := githubapp.VerifySignature(secret, payload, sig); err != nil {
		t.Fatalf("VerifySignature: %v", err)
	}
}

func TestVerifySignatureInvalid(t *testing.T) {
	t.Parallel()

	secret := []byte("super-secret")
	payload := []byte(`{"zen":"Design for failure."}`)

	tests := []struct {
		name   string
		secret []byte
		sig    string
	}{
		{name: "wrong prefix", secret: secret, sig: "sha1=deadbeef"},
		{name: "tampered body", secret: secret, sig: func() string {
			mac := hmac.New(sha256.New, secret)
			mac.Write([]byte("other"))
			return "sha256=" + hex.EncodeToString(mac.Sum(nil))
		}()},
		{name: "missing prefix", secret: secret, sig: "deadbeef"},
		{name: "empty header", secret: secret, sig: ""},
		{name: "empty secret", secret: nil, sig: "sha256=00"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := githubapp.VerifySignature(tt.secret, payload, tt.sig); err == nil {
				t.Fatal("expected verification error")
			}
		})
	}
}

func TestDeliveryID(t *testing.T) {
	t.Parallel()

	if got := githubapp.DeliveryID("  abc-123  "); got != "abc-123" {
		t.Fatalf("DeliveryID() = %q, want %q", got, "abc-123")
	}
	if got := githubapp.DeliveryID(""); got != "" {
		t.Fatalf("DeliveryID() = %q, want empty", got)
	}
}

func TestParseWebhookPing(t *testing.T) {
	t.Parallel()

	payload := []byte(`{"zen":"Design for failure.","hook_id":1}`)
	ev, err := githubapp.ParseWebhook("ping", payload)
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if ev.Kind != githubapp.EventKindPing {
		t.Fatalf("Kind = %q, want ping", ev.Kind)
	}
	if ev.Zen != "Design for failure." {
		t.Fatalf("Zen = %q", ev.Zen)
	}
}

func TestParseWebhookInstallation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		action string
		want   githubapp.InstallationAction
	}{
		{action: "created", want: githubapp.InstallationActionCreated},
		{action: "deleted", want: githubapp.InstallationActionDeleted},
		{action: "suspend", want: githubapp.InstallationActionSuspend},
	}

	for _, tt := range tests {
		t.Run(tt.action, func(t *testing.T) {
			payload := []byte(`{"action":"` + tt.action + `","installation":{"id":4242}}`)
			ev, err := githubapp.ParseWebhook("installation", payload)
			if err != nil {
				t.Fatalf("ParseWebhook: %v", err)
			}
			if ev.Kind != githubapp.EventKindInstallation {
				t.Fatalf("Kind = %q, want installation", ev.Kind)
			}
			if ev.Action != tt.want {
				t.Fatalf("Action = %q, want %q", ev.Action, tt.want)
			}
			if ev.InstallationID != 4242 {
				t.Fatalf("InstallationID = %d, want 4242", ev.InstallationID)
			}
		})
	}
}

func TestParseWebhookPush(t *testing.T) {
	t.Parallel()

	payload := []byte(`{"ref":"refs/heads/main","after":"abc123","repository":{"full_name":"acme/app"}}`)
	ev, err := githubapp.ParseWebhook("push", payload)
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if ev.Kind != githubapp.EventKindPush {
		t.Fatalf("Kind = %q, want push", ev.Kind)
	}
	if ev.Ref != "refs/heads/main" {
		t.Fatalf("Ref = %q", ev.Ref)
	}
	if ev.After != "abc123" {
		t.Fatalf("After = %q", ev.After)
	}
	if ev.RepositoryFullName != "acme/app" {
		t.Fatalf("RepositoryFullName = %q", ev.RepositoryFullName)
	}
}

func TestParseWebhookUnknown(t *testing.T) {
	t.Parallel()

	ev, err := githubapp.ParseWebhook("issues", []byte(`{"action":"opened"}`))
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if ev.Kind != githubapp.EventKindUnknown {
		t.Fatalf("Kind = %q, want unknown", ev.Kind)
	}
}

func TestParseWebhookInvalidPayload(t *testing.T) {
	t.Parallel()

	_, err := githubapp.ParseWebhook("ping", []byte(`not json`))
	if !errors.Is(err, githubapp.ErrInvalidPayload) {
		t.Fatalf("err = %v, want ErrInvalidPayload", err)
	}
}
