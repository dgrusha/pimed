package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"pimed/internal/domain/feature"
)

// FeatureRepository implements feature.Repository.
type FeatureRepository struct{ db *sql.DB }

// NewFeatureRepository returns a FeatureRepository backed by db.
func NewFeatureRepository(db *sql.DB) *FeatureRepository { return &FeatureRepository{db: db} }

var _ feature.Repository = (*FeatureRepository)(nil)

// EnabledStates implements feature.Repository.
func (r *FeatureRepository) EnabledStates(ctx context.Context) (map[feature.Key]bool, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT key, enabled FROM feature_settings`)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list feature settings: %w", err)
	}
	defer rows.Close()
	states := map[feature.Key]bool{}
	for rows.Next() {
		var (
			key     string
			enabled bool
		)
		if err := rows.Scan(&key, &enabled); err != nil {
			return nil, fmt.Errorf("sqlite: scan feature setting: %w", err)
		}
		states[feature.Key(key)] = enabled
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: list feature settings: %w", err)
	}
	return states, nil
}

// SetEnabled implements feature.Repository.
func (r *FeatureRepository) SetEnabled(ctx context.Context, key feature.Key, enabled bool, at time.Time) error {
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO feature_settings (key, enabled, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT (key) DO UPDATE SET enabled = excluded.enabled, updated_at = excluded.updated_at`,
		string(key), enabled, unix(at)); err != nil {
		return fmt.Errorf("sqlite: set feature %s: %w", key, err)
	}
	return nil
}
