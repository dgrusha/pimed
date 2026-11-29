// Package feature holds the catalogue of home-screen features (tabs), their
// per-build availability and the port persisting the admin's on/off toggles.
package feature

import (
	"context"
	"errors"
	"time"
)

// ErrUnknown is returned for a key that is not in the catalogue.
var ErrUnknown = errors.New("unknown feature")

// Key identifies a feature.
type Key string

// Catalogue keys.
const (
	Files   Key = "files"
	Videos  Key = "videos"
	Music   Key = "music"
	Devices Key = "devices"
	Console Key = "console"
)

// Feature is a catalogue entry merged with its stored state.
type Feature struct {
	Key Key
	// Available reports whether the feature is implemented in this build.
	Available bool
	// Enabled is the admin toggle; true unless an admin turned it off.
	Enabled bool
}

// catalogue lists every feature in display order with its availability.
var catalogue = []struct {
	key       Key
	available bool
}{
	{Files, false},
	{Videos, false},
	{Music, false},
	{Devices, false},
	{Console, false},
}

// All returns the catalogue in display order merged with the stored enabled
// states; keys missing from enabled default to true.
func All(enabled map[Key]bool) []Feature {
	out := make([]Feature, 0, len(catalogue))
	for _, c := range catalogue {
		on, ok := enabled[c.key]
		if !ok {
			on = true
		}
		out = append(out, Feature{Key: c.key, Available: c.available, Enabled: on})
	}
	return out
}

// Lookup returns the catalogue entry for key with the given enabled state, or
// ErrUnknown.
func Lookup(key Key, enabled bool) (Feature, error) {
	for _, c := range catalogue {
		if c.key == key {
			return Feature{Key: key, Available: c.available, Enabled: enabled}, nil
		}
	}
	return Feature{}, ErrUnknown
}

// Repository persists the admin's enabled toggles.
type Repository interface {
	// EnabledStates returns the stored toggles; keys never set are absent.
	EnabledStates(ctx context.Context) (map[Key]bool, error)
	// SetEnabled stores the toggle for key (insert or update), changed at at.
	SetEnabled(ctx context.Context, key Key, enabled bool, at time.Time) error
}
