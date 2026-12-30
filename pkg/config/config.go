package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config holds user-facing terminal settings.
type Config struct {
	FontSize        float64
	Theme           string
	ScrollbackLines int
	Padding         int
	CopyOnSelect    bool
}

func Default() Config {
	return Config{
		FontSize:        13,
		Theme:           "system",
		ScrollbackLines: 10000,
		Padding:         12,
		CopyOnSelect:    true,
	}
}

func path() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "gritty", "config")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "gritty", "config")
}

// Load reads ~/.config/gritty/config. Missing files return defaults.
func Load() Config {
	cfg := Default()
	f, err := os.Open(path())
	if err != nil {
		return cfg
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(strings.ToLower(key))
		val = strings.TrimSpace(val)
		switch key {
		case "font-size":
			if n, err := strconv.ParseFloat(val, 64); err == nil && n >= 8 && n <= 48 {
				cfg.FontSize = n
			}
		case "theme":
			cfg.Theme = strings.ToLower(val)
		case "scrollback-lines":
			if n, err := strconv.Atoi(val); err == nil && n >= 0 {
				cfg.ScrollbackLines = n
			}
		case "padding":
			if n, err := strconv.Atoi(val); err == nil && n >= 0 && n <= 64 {
				cfg.Padding = n
			}
		case "copy-on-select":
			cfg.CopyOnSelect = val == "true" || val == "1" || val == "yes"
		}
	}
	return cfg
}
