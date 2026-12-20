package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	Root                 string
	DatabaseURL          string
	HTTPAddr             string
	ObscuraPath          string
	ObscuraIdentitiesDir string
	DataDir              string
	UploadDir            string
	LogLevel             string
	LoginBrowserPath     string
	HeroUIAgentAPIKey    string
	HeroUIAgentID        string

	DSHEnabled   bool
	DSHHome      string
	DSHWorkspace string
	DSHPort      string
	DSHPublicURL string
	DSHBin       string
}

func Load(root string) (*Config, error) {
	_ = godotenvLoad(filepath.Join(root, ".env"))
	_ = godotenvLoad(".env")

	dataDir := absAgainst(root, env("DATA_DIR", filepath.Join(root, "data")))
	cfg := &Config{
		Root:                 root,
		DatabaseURL:          env("DATABASE_URL", "postgres://postgres:postgres@127.0.0.1:5432/media_hub?sslmode=disable"),
		HTTPAddr:             env("HTTP_ADDR", ":8088"),
		ObscuraPath:          env("OBSCURA_PATH", "obscura"),
		ObscuraIdentitiesDir: env("OBSCURA_IDENTITIES_DIR", filepath.Join(root, "data", "identities")),
		DataDir:              dataDir,
		UploadDir:            env("UPLOAD_DIR", filepath.Join(root, "data", "uploads")),
		LogLevel:             env("LOG_LEVEL", "info"),
		LoginBrowserPath:     env("LOGIN_BROWSER_PATH", ""),
		HeroUIAgentAPIKey:    env("HEROUI_AGENT_API_KEY", ""),
		HeroUIAgentID:        env("HEROUI_AGENT_ID", ""),

		DSHEnabled:   envBool("DSH_ENABLED", false),
		DSHHome:      absAgainst(root, env("DSH_HOME", filepath.Join(dataDir, "dsh"))),
		DSHWorkspace: absAgainst(root, env("DSH_WORKSPACE", filepath.Join(dataDir, "dsh-workspace"))),
		DSHPort:      env("DSH_PORT", "13080"),
		DSHPublicURL: env("DSH_PUBLIC_URL", "http://127.0.0.1:5174/dsh/"),
		DSHBin:       env("DSH_BIN", ""),
	}
	return cfg, nil
}

func absAgainst(root, path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return path
	}
	if filepath.IsAbs(path) {
		return path
	}
	abs, err := filepath.Abs(filepath.Join(root, path))
	if err != nil {
		return filepath.Join(root, path)
	}
	return abs
}

func (c *Config) ValidateDSH() error {
	if c == nil || !c.DSHEnabled {
		return nil
	}
	if strings.TrimSpace(c.DSHPort) == "" {
		return dshConfigError("DSH_PORT 不能为空")
	}
	if strings.TrimSpace(c.DSHHome) == "" {
		return dshConfigError("DSH_HOME 不能为空")
	}
	if strings.TrimSpace(c.DSHPublicURL) == "" {
		return dshConfigError("DSH_PUBLIC_URL 不能为空")
	}
	return nil
}

type dshConfigError string

func (e dshConfigError) Error() string { return string(e) }

func godotenvLoad(path string) error {
	return loadDotEnv(path)
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envBool(k string, def bool) bool {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}
