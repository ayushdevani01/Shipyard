package opencode

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ayushdevani01/shipyard/src/service/modelrelay"
)

const modelRelayEnv = "SHIPYARD_MODEL_RELAY"
const connectedProvidersEnv = "SHIPYARD_CONNECTED_MODEL_PROVIDERS"

var modelKeyVariables = map[string][]string{
	"openai":    {"OPENAI_API_KEY"},
	"anthropic": {"ANTHROPIC_API_KEY"},
	"google":    {"GOOGLE_GENERATIVE_AI_API_KEY", "GEMINI_API_KEY", "GOOGLE_API_KEY"},
}

// ConfigureModelConnection supplies a scoped relay token (or a nonfunctional
// catalog placeholder) to the private OpenCode process instead of a user key.
func ConfigureModelConnection(env map[string]string, base string, providers []string, token string) error {
	if base == "" {
		return nil
	}
	env[modelRelayEnv] = "1"
	env["SHIPYARD_FREE_MODELS_ONLY"] = "1"
	env[connectedProvidersEnv] = strings.Join(providers, ",")
	env["CLAUDE_CODE_OAUTH_TOKEN"] = ""
	env["CODEX_API_KEY"] = ""
	for _, keys := range modelKeyVariables {
		for _, key := range keys {
			env[key] = ""
		}
	}
	if len(providers) == 0 {
		return nil
	}
	if token == "" {
		token = "shipyard-catalog-only"
	}
	config := map[string]any{}
	if raw := lookupEnv(env, "OPENCODE_CONFIG_CONTENT"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &config); err != nil || config == nil {
			return fmt.Errorf("invalid OpenCode runtime configuration")
		}
	}
	configured := object(config["providers"])
	if configured == nil {
		configured = map[string]any{}
	}
	for _, id := range providers {
		variables, ok := modelKeyVariables[id]
		if !ok {
			return fmt.Errorf("unsupported model connection")
		}
		for _, variable := range variables {
			env[variable] = token
		}
		configured[id] = map[string]any{"settings": map[string]string{
			"baseURL": strings.TrimRight(base, "/") + "/" + id,
			"apiKey":  "{env:" + variables[0] + "}",
		}}
	}
	config["providers"] = configured
	raw, err := json.Marshal(config)
	if err != nil {
		return err
	}
	env["OPENCODE_CONFIG_CONTENT"] = string(raw)
	return nil
}

func relayEnabled(env map[string]string) bool { return env[modelRelayEnv] == "1" }

func connectedModel(env map[string]string, provider string, model map[string]any) bool {
	if !relayEnabled(env) || !modelrelay.ValidModel(str(model["id"])) || model["status"] == "deprecated" ||
		object(model["capabilities"])["tools"] != true {
		return false
	}
	for id := range strings.SplitSeq(env[connectedProvidersEnv], ",") {
		if provider == id && modelrelay.Supported(id) {
			return true
		}
	}
	return false
}
