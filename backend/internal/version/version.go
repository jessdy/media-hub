package version

import (
	"os"
	"path/filepath"
	"strings"
)

const fallback = "dev"

func Read(root string) string {
	raw, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		return fallback
	}
	value := strings.TrimSpace(string(raw))
	if value == "" {
		return fallback
	}
	return value
}

func Changelog(root string) string {
	raw, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}
