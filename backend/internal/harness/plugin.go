package harness

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const builtinPlugin = "media-hub-dsh"

func (s *Supervisor) profileDir() string {
	return filepath.Join(s.Cfg.DSHHome, "profiles", "web")
}

func (s *Supervisor) builtinPatchPath() string {
	return filepath.Join(s.pluginDir(), "builtin.patch.yml")
}

func (s *Supervisor) ensureBuiltinPlugin() error {
	if err := ensureBuiltinBundleSelected(filepath.Join(s.profileDir(), "package.json")); err != nil {
		return err
	}
	return clearBuiltinDisable(filepath.Join(s.profileDir(), "cordis.patch.yml"))
}

func ensureBuiltinBundleSelected(manifestPath string) error {
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return fmt.Errorf("读取工作室 profile 清单失败: %w", err)
	}
	dsh, _ := manifest["dsh"].(map[string]any)
	if dsh == nil {
		dsh = map[string]any{}
		manifest["dsh"] = dsh
	}
	profile, _ := dsh["profile"].(map[string]any)
	if profile == nil {
		profile = map[string]any{}
		dsh["profile"] = profile
	}
	bundles := stringList(profile["bundles"])
	if containsString(bundles, builtinPlugin) {
		return nil
	}
	profile["bundles"] = append(bundles, builtinPlugin)
	out, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(manifestPath, append(out, '\n'), 0o600)
}

func clearBuiltinDisable(patchPath string) error {
	raw, err := os.ReadFile(patchPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "[]" {
		return nil
	}
	var entries []map[string]any
	if err := yaml.Unmarshal(raw, &entries); err != nil {
		return fmt.Errorf("读取工作室 profile patch 失败: %w", err)
	}
	changed := false
	kept := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		id, _ := entry["id"].(string)
		if id != builtinPlugin {
			kept = append(kept, entry)
			continue
		}
		if disabled, ok := entry["disabled"].(bool); ok && disabled {
			changed = true
			if len(entry) == 2 {
				continue
			}
			delete(entry, "disabled")
		}
		kept = append(kept, entry)
	}
	if !changed {
		return nil
	}
	out, err := yaml.Marshal(kept)
	if err != nil {
		return err
	}
	return os.WriteFile(patchPath, out, 0o600)
}

func stringList(value any) []string {
	items, _ := value.([]any)
	if items == nil {
		if typed, ok := value.([]string); ok {
			return append([]string{}, typed...)
		}
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok && text != "" {
			out = append(out, text)
		}
	}
	return out
}

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
