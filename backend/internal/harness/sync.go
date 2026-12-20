package harness

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"media-hub/internal/modelcatalog"
)

const managedPrefix = "mh-"

func SyncCatalog(home string, models []modelcatalog.StoredModel) error {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	if err := writeCredentials(home, models); err != nil {
		return err
	}
	patchPath := filepath.Join(home, "profiles", "web", "cordis.patch.yml")
	if _, err := os.Stat(patchPath); err == nil {
		return writeProfilePatch(patchPath, models)
	} else if !os.IsNotExist(err) {
		return err
	}
	return writeSettings(home, models)
}

func providerEntries(models []modelcatalog.StoredModel) (map[string]any, string, string) {
	providers := map[string]any{}
	var firstProvider, firstModel string
	for _, item := range models {
		id := managedPrefix + item.Alias
		providers[id] = map[string]any{
			"displayName": item.Label,
			"api":         "openai-completions",
			"baseURL":     strings.TrimRight(item.BaseURL, "/"),
			"apiKeyEnv":   credentialRef(item.Alias),
			"compat": map[string]any{
				"supportsDeveloperRole": false,
				"maxTokensField":        "max_tokens",
			},
			"models": []map[string]any{
				{"id": item.ProviderModel, "name": item.Label},
			},
		}
		if firstProvider == "" {
			firstProvider = id
			firstModel = item.ProviderModel
		}
	}
	return providers, firstProvider, firstModel
}

func writeSettings(home string, models []modelcatalog.StoredModel) error {
	path := filepath.Join(home, "settings.yaml")
	doc := map[string]any{}
	if raw, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(raw))) > 0 {
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return fmt.Errorf("读取 dsh settings.yaml 失败: %w", err)
		}
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}

	pi, _ := doc["llm-pi-ai"].(map[string]any)
	if pi == nil {
		pi = map[string]any{}
	}
	providers, _ := pi["providers"].(map[string]any)
	if providers == nil {
		providers = map[string]any{}
	}
	for key := range providers {
		if strings.HasPrefix(key, managedPrefix) {
			delete(providers, key)
		}
	}
	managed, firstProvider, firstModel := providerEntries(models)
	for key, value := range managed {
		providers[key] = value
	}
	pi["providers"] = providers
	doc["llm-pi-ai"] = pi
	if firstProvider != "" {
		doc["agent-default-model"] = map[string]any{
			"provider": firstProvider,
			"model":    firstModel,
		}
	}

	raw, err := yaml.Marshal(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

func writeProfilePatch(path string, models []modelcatalog.StoredModel) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var entries []map[string]any
	trimmed := strings.TrimSpace(string(raw))
	if trimmed != "" && trimmed != "[]" {
		if err := yaml.Unmarshal(raw, &entries); err != nil {
			return fmt.Errorf("读取 dsh profile patch 失败: %w", err)
		}
	}

	managed, firstProvider, firstModel := providerEntries(models)
	foundLLM := false
	foundDefault := false
	for i, entry := range entries {
		id, _ := entry["id"].(string)
		switch id {
		case "llm-pi-ai":
			foundLLM = true
			cfg, _ := entry["config"].(map[string]any)
			if cfg == nil {
				cfg = map[string]any{}
			}
			providers, _ := cfg["providers"].(map[string]any)
			if providers == nil {
				providers = map[string]any{}
			}
			for key := range providers {
				if strings.HasPrefix(key, managedPrefix) {
					delete(providers, key)
				}
			}
			for key, value := range managed {
				providers[key] = value
			}
			cfg["providers"] = providers
			entry["name"] = "@deepseek-ai/dsh-llm-pi-ai"
			entry["config"] = cfg
			entries[i] = entry
		case "agent-default-model":
			foundDefault = true
			if firstProvider != "" {
				entry["name"] = "@deepseek-ai/dsh-agent-default-model"
				entry["config"] = map[string]any{
					"provider": firstProvider,
					"model":    firstModel,
				}
				entries[i] = entry
			}
		}
	}
	if !foundLLM {
		entries = append(entries, map[string]any{
			"id":   "llm-pi-ai",
			"name": "@deepseek-ai/dsh-llm-pi-ai",
			"config": map[string]any{
				"providers": managed,
			},
		})
	}
	if !foundDefault && firstProvider != "" {
		entries = append(entries, map[string]any{
			"id":   "agent-default-model",
			"name": "@deepseek-ai/dsh-agent-default-model",
			"config": map[string]any{
				"provider": firstProvider,
				"model":    firstModel,
			},
		})
	}

	out, err := yaml.Marshal(entries)
	if err != nil {
		return err
	}
	header := "# 沫沫工作台 managed overlay. Keep non-mh- providers when editing by hand.\n"
	return os.WriteFile(path, append([]byte(header), out...), 0o600)
}

func writeCredentials(home string, models []modelcatalog.StoredModel) error {
	path := filepath.Join(home, ".credentials.yaml")
	doc := map[string]any{
		"version": 1,
		"refs":    map[string]any{},
	}
	if raw, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(raw))) > 0 {
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return fmt.Errorf("读取 dsh credentials 失败: %w", err)
		}
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	if _, ok := doc["version"]; !ok {
		doc["version"] = 1
	}
	refs, _ := doc["refs"].(map[string]any)
	if refs == nil {
		refs = map[string]any{}
	}
	for key := range refs {
		if strings.HasPrefix(key, "MH_") && strings.HasSuffix(key, "_API_KEY") {
			delete(refs, key)
		}
	}
	for _, item := range models {
		if key := strings.TrimSpace(item.APIKey()); key != "" {
			refs[credentialRef(item.Alias)] = key
		}
	}
	doc["refs"] = refs
	raw, err := yaml.Marshal(doc)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

func credentialRef(alias string) string {
	cleaned := strings.ToUpper(strings.ReplaceAll(alias, "-", "_"))
	return "MH_" + cleaned + "_API_KEY"
}
