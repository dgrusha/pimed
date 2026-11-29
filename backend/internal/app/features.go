package app

import (
	"context"
	"fmt"

	"pimed/internal/domain/feature"
	"pimed/internal/domain/user"
)

// ListFeatures returns the feature catalogue merged with the stored toggles.
// Any signed-in user may call it.
func (s *Service) ListFeatures(ctx context.Context, _ user.User) ([]feature.Feature, error) {
	states, err := s.features.EnabledStates(ctx)
	if err != nil {
		return nil, fmt.Errorf("list features: %w", err)
	}
	return feature.All(states), nil
}

// SetFeatureEnabled turns a feature on or off and returns its new state.
// Only admins may call it; unknown keys yield feature.ErrUnknown.
func (s *Service) SetFeatureEnabled(ctx context.Context, actor user.User, key feature.Key, enabled bool) (feature.Feature, error) {
	if !actor.IsAdmin() {
		return feature.Feature{}, ErrForbidden
	}
	f, err := feature.Lookup(key, enabled)
	if err != nil {
		return feature.Feature{}, err
	}
	if err := s.features.SetEnabled(ctx, key, enabled, s.nowUTC()); err != nil {
		return feature.Feature{}, fmt.Errorf("set feature enabled: %w", err)
	}
	return f, nil
}
