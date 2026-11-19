package orch

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ayushdevani01/shipyard/src/repo"
)

type SettingsKeysInput struct {
	OpenAI      *string `json:"openai,omitempty"`
	Anthropic   *string `json:"anthropic,omitempty"`
	Gemini      *string `json:"gemini,omitempty"`
	ClaudeOAuth *string `json:"claudeOAuth,omitempty"`
}

type SettingsStatus struct {
	HasOpenAIKey    bool `json:"hasOpenAIKey"`
	HasAnthropicKey bool `json:"hasAnthropicKey"`
	HasGeminiKey    bool `json:"hasGeminiKey"`
	HasClaudeOAuth  bool `json:"hasClaudeOAuth"`
}

func (o *Orchestrator) GetSettingsStatus(ctx context.Context, ownerSub string) (SettingsStatus, error) {
	existing, err := o.cfg.Store.GetUserSecrets(ctx, ownerSub)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return SettingsStatus{}, nil
		}
		return SettingsStatus{}, err
	}
	return settingsStatusFromSecrets(existing), nil
}

func settingsStatusFromSecrets(s *repo.UserSecrets) SettingsStatus {
	if s == nil {
		return SettingsStatus{}
	}
	return SettingsStatus{
		HasOpenAIKey:    s.EncryptedOpenAIKey != "",
		HasAnthropicKey: s.EncryptedAnthropicKey != "",
		HasGeminiKey:    s.EncryptedGeminiKey != "",
		HasClaudeOAuth:  s.EncryptedClaudeOAuth != "",
	}
}

func (o *Orchestrator) UpdateSettingsKeys(ctx context.Context, ownerSub string, in SettingsKeysInput) (SettingsStatus, error) {
	if o.cfg.Envelope == nil {
		return SettingsStatus{}, fmt.Errorf("orch: secrets not configured")
	}
	type input struct {
		provider string
		value    *string
	}
	inputs := []input{{"openai", in.OpenAI}, {"anthropic", in.Anthropic}, {"google", in.Gemini}, {"claude-oauth", in.ClaudeOAuth}}
	updates := map[string]string{}
	for _, field := range inputs {
		if field.value == nil {
			continue
		}
		key := strings.TrimSpace(*field.value)
		if len(key) > 4096 || strings.IndexFunc(key, func(r rune) bool { return r < 32 || r > 126 }) >= 0 {
			return SettingsStatus{}, fmt.Errorf("%w: invalid %s credential format", ErrInvalidInput, field.provider)
		}
		if key == "" {
			updates[field.provider] = ""
			continue
		}
		if o.modelRelay != nil && field.provider != "claude-oauth" {
			if err := o.modelRelay.Validate(ctx, field.provider, key); err != nil {
				return SettingsStatus{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
			}
		}
		blob, err := o.cfg.Envelope.EncryptString(key)
		if err != nil {
			return SettingsStatus{}, err
		}
		updates[field.provider] = string(blob)
	}

	o.settingsMu.Lock()
	defer o.settingsMu.Unlock()
	existing, err := o.cfg.Store.GetUserSecrets(ctx, ownerSub)
	if err != nil && !errors.Is(err, repo.ErrNotFound) {
		return SettingsStatus{}, err
	}
	doc := repo.UserSecrets{OwnerSub: ownerSub}
	if existing != nil {
		doc = *existing
	}
	for provider, value := range updates {
		switch provider {
		case "openai":
			doc.EncryptedOpenAIKey = value
		case "anthropic":
			doc.EncryptedAnthropicKey = value
		case "google":
			doc.EncryptedGeminiKey = value
		case "claude-oauth":
			doc.EncryptedClaudeOAuth = value
		}
	}

	doc.UpdatedAt = time.Now().UTC()
	if err := o.cfg.Store.UpsertUserSecrets(ctx, ownerSub, &doc); err != nil {
		return SettingsStatus{}, err
	}
	return settingsStatusFromSecrets(&doc), nil
}
