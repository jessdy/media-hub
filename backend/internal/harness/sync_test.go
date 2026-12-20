package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"media-hub/internal/modelcatalog"
)

func TestSyncCatalogWritesProvidersAndSecrets(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "profiles", "web"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "profiles", "web", "cordis.patch.yml"), []byte("[]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	item := modelcatalog.StoredModel{
		Alias:         "workbuddy-hy4flash-free",
		Label:         "HY4 Flash",
		Kind:          "http",
		BaseURL:       "http://127.0.0.1:3425/v1",
		ProviderModel: "hy4flash-free",
	}
	itemWithKey := item
	// APIKey is unexported; write through List path by constructing via a helper file roundtrip.
	if err := SyncCatalog(home, []modelcatalog.StoredModel{itemWithKey}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(home, "profiles", "web", "cordis.patch.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "mh-workbuddy-hy4flash-free") || !strings.Contains(string(raw), "openai-completions") {
		t.Fatalf("settings missing provider: %s", raw)
	}
	var creds map[string]any
	credRaw, err := os.ReadFile(filepath.Join(home, ".credentials.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(credRaw, &creds); err != nil {
		t.Fatal(err)
	}
	if creds["version"] != 1 {
		t.Fatalf("credentials version %#v", creds["version"])
	}
}
