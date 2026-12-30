package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOverrides(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "gritty"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "font-size = 15\ntheme = dark\nscrollback-lines = 2000\ncopy-on-select = false\n"
	if err := os.WriteFile(filepath.Join(dir, "gritty", "config"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Load()
	if cfg.FontSize != 15 || cfg.Theme != "dark" || cfg.ScrollbackLines != 2000 || cfg.CopyOnSelect {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}
