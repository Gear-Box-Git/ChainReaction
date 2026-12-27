package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	"github.com/Gear-Box-Git/ChainReaction/internal/ai"
)

// settings is what the game remembers between runs. Losing it only costs some
// typing, so errors while reading or writing are ignored.
type settings struct {
	Players [2]string `json:"players"` // names used on this computer
	Name    string    `json:"name"`    // name used on the network
	Address string    `json:"address"` // last host joined
	Level   *int      `json:"level"`   // the computer's, or nil before the first game against it
	Muted   bool      `json:"muted"`

	// For the countdown game.
	TurnTime int  `json:"turnTime"` // seconds, or 0 before the first one
	Friend   bool `json:"friend"`   // played against a person rather than the computer

	path string
}

// settingsPath returns the file to use in dir, or in the user's own directory
// if dir is empty. It returns "" when the system has no place for settings.
func settingsPath(dir string) string {
	if dir == "" {
		var err error
		if dir, err = os.UserConfigDir(); err != nil {
			return ""
		}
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

// level returns the computer's level to suggest.
func (s *settings) level() int {
	if s.Level == nil || *s.Level < 0 || *s.Level >= ai.Levels {
		return int(ai.Medium)
	}
	return *s.Level
}

// turnTime returns the index in turnTimes to suggest.
func (s *settings) turnTime() int {
	if i := slices.Index(turnTimes, s.TurnTime); i >= 0 {
		return i
	}
	return slices.Index(turnTimes, defaultTurnTime)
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
