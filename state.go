package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// forgetAfter: a vehicle missing from the page for this long counts as new when
// it returns. Shorter gaps are treated as hiccups of the shop.
const forgetAfter = 24 * time.Hour

type Announced struct {
	At       time.Time `json:"at"`
	LastSeen time.Time `json:"last_seen"`
}

type State struct {
	Vehicles []Vehicle `json:"vehicles,omitempty"` // last successful read
	// Announced holds vehicles for sale that were already reported. Sold or
	// reserved vehicles are removed, so they are reported again if they return.
	Announced map[string]Announced `json:"announced,omitempty"`
	LastOK    time.Time            `json:"last_ok,omitzero"`
	LastHit   time.Time            `json:"last_hit,omitzero"`
	// FailingSince and FailureSent drive the "watch is broken" message.
	FailingSince time.Time `json:"failing_since,omitzero"`
	FailureSent  bool      `json:"failure_sent,omitempty"`
	Devices      []*Device `json:"devices,omitempty"`
}

// Update stores the current list and returns vehicles not announced yet.
func (s *State) Update(vs []Vehicle, now time.Time) []Vehicle {
	if s.Announced == nil {
		s.Announced = map[string]Announced{}
	}
	s.Vehicles, s.LastOK = vs, now
	for id, a := range s.Announced {
		if now.Sub(a.LastSeen) > forgetAfter {
			delete(s.Announced, id)
		}
	}
	var fresh []Vehicle
	for _, v := range vs {
		if v.Status != StatusForSale {
			delete(s.Announced, v.ID)
			continue
		}
		a, known := s.Announced[v.ID]
		if !known {
			a.At = now
			fresh = append(fresh, v)
		}
		a.LastSeen = now
		s.Announced[v.ID] = a
	}
	if len(fresh) > 0 {
		s.LastHit = now
	}
	return fresh
}

func loadState(path string) (*State, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return &State{}, nil
	}
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%s ist kaputt: %w", path, err)
	}
	return &s, nil
}

func saveState(path string, s *State) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
