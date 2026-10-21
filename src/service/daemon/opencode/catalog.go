package opencode

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Free mode deliberately admits only OpenCode's anonymous provider, not a
// zero-priced subscription model or another provider that needs credentials.
func freeModelsOnly(env map[string]string) bool {
	return lookupEnv(env, "SHIPYARD_FREE_MODELS_ONLY") == "1"
}

func anonymousFreeModel(provider string, model map[string]any) bool {
	if provider != "opencode" || model["enabled"] != true || model["status"] == "deprecated" {
		return false
	}
	costs := array(model["cost"])
	if len(costs) == 0 {
		return false // Unknown prices are not free prices.
	}
	for _, value := range costs {
		cost := object(value)
		cache := object(cost["cache"])
		for _, price := range []any{cost["input"], cost["output"], cache["read"], cache["write"]} {
			if number, ok := price.(float64); !ok || number != 0 {
				return false
			}
		}
	}
	capabilities := object(model["capabilities"])
	return capabilities["tools"] == true
}

func (s *activeServer) catalog(ctx context.Context, dir string) (Options, error) {
	raw, err := s.options(ctx, dir)
	var options Options
	if err == nil {
		err = json.Unmarshal(raw, &options)
	}
	return options, err
}

// Resolve selection before any prompt is admitted. In free-only mode an empty
// selection must never inherit a possibly paid native session default.
func (s *activeServer) validateSelection(ctx context.Context, dir, model string) (string, error) {
	options, err := s.catalog(ctx, dir)
	if err != nil {
		return "", err
	}
	if model == "" {
		model = options.DefaultModel
	}
	var selected *ModelOption
	for i := range options.Models {
		if options.Models[i].ID == model {
			selected = &options.Models[i]
			break
		}
	}
	if selected == nil {
		return "", fmt.Errorf("select an available model; only anonymous free models are allowed in local free mode")
	}
	var attachments []Attachment
	if raw := s.env[AttachmentsEnv]; raw != "" {
		if json.Unmarshal([]byte(raw), &attachments) != nil {
			return "", fmt.Errorf("invalid attachments")
		}
		for _, attachment := range attachments {
			if strings.HasPrefix(strings.ToLower(attachment.Mime), "image/") && !slices.Contains(selected.Input, "image") {
				return "", fmt.Errorf("this model does not accept images; select an image-capable free model")
			}
		}
	}
	if variant := s.env[VariantEnv]; variant != "" && !slices.Contains(selected.Variants, variant) {
		return "", fmt.Errorf("reasoning variant is not available for this model")
	}
	if agent := s.env[AgentEnv]; agent != "" && !slices.ContainsFunc(options.Agents, func(v NamedOption) bool { return v.Name == agent }) {
		return "", fmt.Errorf("agent is not available for this workspace")
	}
	if command := s.env[CommandEnv]; command != "" && !slices.ContainsFunc(options.Commands, func(v NamedOption) bool { return v.Name == command }) {
		return "", fmt.Errorf("slash command is not available for this workspace")
	}
	return model, nil
}
