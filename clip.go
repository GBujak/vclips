package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Clip is one recorded audio clip. File is stored relative to the data
// directory so the whole directory can be moved around freely.
type Clip struct {
	Name string `json:"name"`
	File string `json:"file"`
}

// State is the persisted contents of state.json.
type State struct {
	Clips []Clip `json:"clips"`
}

func statePath(dataDir string) string {
	return filepath.Join(dataDir, "state.json")
}

func loadState(dataDir string) (State, error) {
	path := statePath(dataDir)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return State{Clips: []Clip{}}, nil
	}
	if err != nil {
		return State{}, fmt.Errorf("read %s: %w", path, err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if state.Clips == nil {
		state.Clips = []Clip{}
	}
	return state, nil
}

func saveState(dataDir string, state State) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	path := statePath(dataDir)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
