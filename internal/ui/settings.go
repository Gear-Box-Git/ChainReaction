package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// settings is what the game remembers between runs. Losing it only costs some
// typing, so errors while reading or writing are ignored.
type settings struct {
	Players [2]string `json:"players"` // names used on this computer
	Name    string    `json:"name"`    // name used on the network
	Address string    `json:"address"` // last host joined
	Muted   bool      `json:"muted"`

	path string
}

// settingsPath returns "" when the system has no place for settings.
func settingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "ChainReaction", "settings.json")
}

func loadSettings(path string) *settings {
	s := &settings{}
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, s) != nil {
		s = &settings{}
	}
	s.path = path
	return s
}

func (s *settings) save() {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil || s.path == "" {
		return
	}
	if os.MkdirAll(filepath.Dir(s.path), 0o755) == nil {
		_ = os.WriteFile(s.path, data, 0o644)
	}
}
