package orch

import (
	"context"
	"errors"
	"fmt"
	"github.com/ayushdevani01/shipyard/src/repo"
	"strings"
	"time"
)

type SettingsKeysInput struct {
	OpenAI      *string `json:"openai,omitempty"`
	Anthropic   *string `json:"anthropic,omitempty"`
	ClaudeOAuth *string `json:"claudeOAuth,omitempty"`
}

type SettingsStatus struct {
	HasOpenAIKey    bool `json:"hasOpenAIKey"`
	HasAnthropicKey bool `json:"hasAnthropicKey"`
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
		HasClaudeOAuth:  s.EncryptedClaudeOAuth != "",
	}
}

func (o *Orchestrator) UpdateSettingsKeys(ctx context.Context, ownerSub string, in SettingsKeysInput) (SettingsStatus, error) {
	if o.cfg.Envelope == nil {
		return SettingsStatus{}, fmt.Errorf("orch: secrets not configured")
	}

	existing, err := o.cfg.Store.GetUserSecrets(ctx, ownerSub)
	if err != nil && !errors.Is(err, repo.ErrNotFound) {
		return SettingsStatus{}, err
	}
	secretsDoc := repo.UserSecrets{OwnerSub: ownerSub}
	if existing != nil {
		secretsDoc = *existing
		secretsDoc.OwnerSub = ownerSub
	}

	if in.OpenAI != nil {
		if strings.TrimSpace(*in.OpenAI) == "" {
			secretsDoc.EncryptedOpenAIKey = ""
		} else {
			blob, encErr := o.cfg.Envelope.EncryptString(*in.OpenAI)
			if encErr != nil {
				return SettingsStatus{}, encErr
			}
			secretsDoc.EncryptedOpenAIKey = string(blob)
		}
	}
	if in.Anthropic != nil {
		if strings.TrimSpace(*in.Anthropic) == "" {
			secretsDoc.EncryptedAnthropicKey = ""
		} else {
			blob, encErr := o.cfg.Envelope.EncryptString(*in.Anthropic)
			if encErr != nil {
				return SettingsStatus{}, encErr
			}
			secretsDoc.EncryptedAnthropicKey = string(blob)
		}
	}
	if in.ClaudeOAuth != nil {
		if strings.TrimSpace(*in.ClaudeOAuth) == "" {
			secretsDoc.EncryptedClaudeOAuth = ""
		} else {
			blob, encErr := o.cfg.Envelope.EncryptString(*in.ClaudeOAuth)
			if encErr != nil {
				return SettingsStatus{}, encErr
			}
			secretsDoc.EncryptedClaudeOAuth = string(blob)
		}
	}

	secretsDoc.UpdatedAt = time.Now().UTC()
	if err := o.cfg.Store.UpsertUserSecrets(ctx, ownerSub, &secretsDoc); err != nil {
		return SettingsStatus{}, err
	}
	return settingsStatusFromSecrets(&secretsDoc), nil
}
