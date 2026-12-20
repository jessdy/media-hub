package harness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureBuiltinBundleSelected(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "package.json")
	if err := os.WriteFile(path, []byte(`{
  "name": "dsh-profile-web",
  "dsh": { "profile": { "bundles": ["@deepseek-ai/dsh-base", "@deepseek-ai/dsh-web-app"] } }
}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ensureBuiltinBundleSelected(path); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	dsh, _ := manifest["dsh"].(map[string]any)
	profile, _ := dsh["profile"].(map[string]any)
	if !containsString(stringList(profile["bundles"]), builtinPlugin) {
		t.Fatalf("builtin bundle missing: %s", raw)
	}
}

func TestClearBuiltinDisable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cordis.patch.yml")
	if err := os.WriteFile(path, []byte(`- id: llm-pi-ai
  name: '@deepseek-ai/dsh-llm-pi-ai'
- id: media-hub-dsh
  disabled: true
`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := clearBuiltinDisable(path); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, "disabled: true") {
		t.Fatalf("disable override remained: %s", text)
	}
	if !strings.Contains(text, "llm-pi-ai") {
		t.Fatalf("unrelated patch dropped: %s", text)
	}
}
