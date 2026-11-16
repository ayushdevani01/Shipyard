package orch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/secrets"
)

const (
	maxRunHookPayload = 4096
	secretsEnvRel     = ".shipyard/secrets.env"
	runHookPath       = "/aws/lambda-microvms/runtime/v1/run"
)

type runHookRequest struct {
	MicroVMID      string `json:"microvmId"`
	RunHookPayload string `json:"runHookPayload"`
}

func (o *Orchestrator) provisionSecrets(ctx context.Context, ownerSub string, p *repo.Project, microvmID string) error {
	return o.provisionSecretsAt(ctx, ownerSub, p, microvmID, o.cfg.HooksAddr)
}

// provisionSecretsAt is provisionSecrets with an explicit hooks base URL, for
// backends whose VMs each have their own listener.
func (o *Orchestrator) provisionSecretsAt(ctx context.Context, ownerSub string, p *repo.Project, microvmID, hooksAddr string) error {
	lines, err := o.buildSecretEnvLines(ctx, ownerSub, p)
	if err != nil {
		return err
	}
	if len(lines) == 0 {
		return nil
	}

	content := strings.Join(lines, "\n")
	secretsPath := filepath.Join(o.projectWorkspace(p.ID), secretsEnvRel)
	if err := os.MkdirAll(filepath.Dir(secretsPath), 0o750); err != nil {
		return fmt.Errorf("orch: mkdir secrets: %w", err)
	}
	if err := os.WriteFile(secretsPath, []byte(content), 0o640); err != nil {
		return fmt.Errorf("orch: write secrets.env: %w", err)
	}

	if hooksAddr == "" {
		return nil
	}

	// §9.22: runHookPayload ≤4096 and refs only — never dump decrypted KEY=value
	// into the HTTP body. Material is already on disk at secretsEnvRel; the /run
	// hook must not overwrite secrets.env when it sees REF: (see hooks.Server).
	payload := "REF:" + secretsEnvRel
	if len(payload) > maxRunHookPayload {
		return fmt.Errorf("orch: runHookPayload ref exceeds %d bytes", maxRunHookPayload)
	}
	return postRunHook(ctx, hooksAddr, microvmID, payload)
}

func (o *Orchestrator) buildSecretEnvLines(ctx context.Context, ownerSub string, p *repo.Project) ([]string, error) {
	var lines []string
	if p.DatabaseURL != "" {
		lines = append(lines, "DATABASE_URL="+p.DatabaseURL)
	}
	if o.cfg.Envelope == nil {
		return lines, nil
	}

	userSecrets, err := o.cfg.Store.GetUserSecrets(ctx, ownerSub)
	if err != nil && !errors.Is(err, repo.ErrNotFound) {
		return nil, err
	}
	if userSecrets == nil {
		return lines, nil
	}

	if userSecrets.EncryptedOpenAIKey != "" {
		v, decErr := o.cfg.Envelope.DecryptString(secrets.EncryptedBlob(userSecrets.EncryptedOpenAIKey))
		if decErr != nil {
			return nil, fmt.Errorf("orch: decrypt openai key: %w", decErr)
		}
		// OpenCode / OpenAI-compatible clients read OPENAI_API_KEY; Codex exec
		// expects CODEX_API_KEY — mirror the same material for both.
		lines = append(lines, "OPENAI_API_KEY="+v)
		lines = append(lines, "CODEX_API_KEY="+v)
	}
	if userSecrets.EncryptedAnthropicKey != "" {
		v, decErr := o.cfg.Envelope.DecryptString(secrets.EncryptedBlob(userSecrets.EncryptedAnthropicKey))
		if decErr != nil {
			return nil, fmt.Errorf("orch: decrypt anthropic key: %w", decErr)
		}
		lines = append(lines, "ANTHROPIC_API_KEY="+v)
	}
	if userSecrets.EncryptedClaudeOAuth != "" {
		v, decErr := o.cfg.Envelope.DecryptString(secrets.EncryptedBlob(userSecrets.EncryptedClaudeOAuth))
		if decErr != nil {
			return nil, fmt.Errorf("orch: decrypt claude oauth: %w", decErr)
		}
		lines = append(lines, "CLAUDE_CODE_OAUTH_TOKEN="+v)
	}
	return lines, nil
}

func postRunHook(ctx context.Context, hooksAddr, microvmID, payload string) error {
	// Fargate identifies tasks by ARN. Hooks use this ID in a local filename.
	microvmID = microvmID[strings.LastIndexByte(microvmID, '/')+1:]
	body, err := json.Marshal(runHookRequest{
		MicroVMID:      microvmID,
		RunHookPayload: payload,
	})
	if err != nil {
		return fmt.Errorf("orch: marshal run hook: %w", err)
	}

	url := strings.TrimRight(hooksAddr, "/") + runHookPath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("orch: run hook request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("orch: post run hook: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("orch: run hook status %d", resp.StatusCode)
	}
	return nil
}
