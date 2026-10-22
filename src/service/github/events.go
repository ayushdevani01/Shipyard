package githubapp

import (
	"encoding/json"
	"strings"
)

// EventKind identifies the GitHub webhook event type.
type EventKind string

const (
	EventKindPing         EventKind = "ping"
	EventKindInstallation EventKind = "installation"
	EventKindPush         EventKind = "push"
	EventKindUnknown      EventKind = "unknown"
)

// InstallationAction is the action field on installation webhook events.
type InstallationAction string

const (
	InstallationActionCreated InstallationAction = "created"
	InstallationActionDeleted InstallationAction = "deleted"
	InstallationActionSuspend InstallationAction = "suspend"
)

// WebhookEvent is a parsed GitHub webhook delivery.
type WebhookEvent struct {
	Kind EventKind

	// Ping
	Zen string

	// Installation
	Action         InstallationAction
	InstallationID int64

	// Push
	Ref                string
	After              string
	RepositoryFullName string
}

// DeliveryID returns the X-GitHub-Delivery header value unchanged aside from trimming.
func DeliveryID(deliveryHeader string) string {
	return strings.TrimSpace(deliveryHeader)
}

// ParseWebhook parses the X-GitHub-Event header and JSON payload into a WebhookEvent.
// Unknown event types return Kind=EventKindUnknown with a nil error so callers can ACK.
func ParseWebhook(eventHeader string, payload []byte) (WebhookEvent, error) {
	switch EventKind(strings.TrimSpace(eventHeader)) {
	case EventKindPing:
		return parsePing(payload)
	case EventKindInstallation:
		return parseInstallation(payload)
	case EventKindPush:
		return parsePush(payload)
	default:
		return WebhookEvent{Kind: EventKindUnknown}, nil
	}
}

func parsePing(payload []byte) (WebhookEvent, error) {
	var body struct {
		Zen string `json:"zen"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return WebhookEvent{}, ErrInvalidPayload
	}
	return WebhookEvent{
		Kind: EventKindPing,
		Zen:  body.Zen,
	}, nil
}

func parseInstallation(payload []byte) (WebhookEvent, error) {
	var body struct {
		Action       string `json:"action"`
		Installation struct {
			ID int64 `json:"id"`
		} `json:"installation"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return WebhookEvent{}, ErrInvalidPayload
	}
	return WebhookEvent{
		Kind:           EventKindInstallation,
		Action:         InstallationAction(body.Action),
		InstallationID: body.Installation.ID,
	}, nil
}

func parsePush(payload []byte) (WebhookEvent, error) {
	var body struct {
		Ref        string `json:"ref"`
		After      string `json:"after"`
		Repository struct {
			FullName string `json:"full_name"`
		} `json:"repository"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return WebhookEvent{}, ErrInvalidPayload
	}
	return WebhookEvent{
		Kind:               EventKindPush,
		Ref:                body.Ref,
		After:              body.After,
		RepositoryFullName: body.Repository.FullName,
	}, nil
}
