package orch

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"github.com/ayushdevani01/shipyard/src/service/modelrelay"
	"github.com/ayushdevani01/shipyard/src/service/secrets"
)

func (o *Orchestrator) ServeModelRelay(w http.ResponseWriter, r *http.Request, provider, path string) {
	if o.modelRelay == nil {
		http.NotFound(w, r)
		return
	}
	o.modelRelay.Serve(w, r, provider, path)
}

func (o *Orchestrator) modelProviderKey(ctx context.Context, owner, provider string) (string, error) {
	doc, err := o.cfg.Store.GetUserSecrets(ctx, owner)
	if err != nil {
		return "", err
	}
	var encrypted string
	switch provider {
	case "openai":
		encrypted = doc.EncryptedOpenAIKey
	case "anthropic":
		encrypted = doc.EncryptedAnthropicKey
	case "google":
		encrypted = doc.EncryptedGeminiKey
	}
	if encrypted == "" || o.cfg.Envelope == nil {
		return "", fmt.Errorf("model provider is disconnected")
	}
	return o.cfg.Envelope.DecryptString(secrets.EncryptedBlob(encrypted))
}

func (o *Orchestrator) catalogConnection(ctx context.Context, owner string) (*shipyardv1.ModelConnection, error) {
	if o.modelRelay == nil {
		return nil, nil
	}
	status, err := o.GetSettingsStatus(ctx, owner)
	if err != nil {
		return nil, err
	}
	connection := &shipyardv1.ModelConnection{BaseUrl: o.cfg.ModelRelayURL}
	if status.HasOpenAIKey {
		connection.Providers = append(connection.Providers, "openai")
	}
	if status.HasAnthropicKey {
		connection.Providers = append(connection.Providers, "anthropic")
	}
	if status.HasGeminiKey {
		connection.Providers = append(connection.Providers, "google")
	}
	return connection, nil
}

func (o *Orchestrator) turnConnection(ctx context.Context, owner, model string) (*shipyardv1.ModelConnection, func(), error) {
	noop := func() {}
	if o.modelRelay == nil {
		return nil, noop, nil
	}
	connection := &shipyardv1.ModelConnection{BaseUrl: o.cfg.ModelRelayURL}
	provider, id, _ := strings.Cut(model, "/")
	if model == "" || provider == "opencode" {
		return connection, noop, nil
	}
	if !modelrelay.Supported(provider) || !modelrelay.ValidModel(id) {
		return nil, noop, fmt.Errorf("%w: select an available OpenCode model", ErrInvalidInput)
	}
	if _, err := o.modelProviderKey(ctx, owner, provider); err != nil {
		return nil, noop, fmt.Errorf("%w: connect your %s API key in Settings", ErrInvalidInput, provider)
	}
	token, revoke, err := o.modelRelay.Issue(owner, provider, id)
	if err != nil {
		return nil, noop, err
	}
	connection.Providers = []string{provider}
	connection.Token = token
	return connection, revoke, nil
}
