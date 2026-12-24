package version

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadAndChangelog(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "VERSION"), []byte("0.1.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "CHANGELOG.md"), []byte("# 版本更新说明\n\n## 0.1.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Read(root); got != "0.1.0" {
		t.Fatalf("version=%q", got)
	}
	if got := Changelog(root); got == "" {
		t.Fatal("changelog empty")
	}
}

func TestReadFallsBackWhenMissing(t *testing.T) {
	if got := Read(t.TempDir()); got != "dev" {
		t.Fatalf("version=%q", got)
	}
}
