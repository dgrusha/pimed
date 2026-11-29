package user

import (
	"context"
	"time"
)

// Repository persists users. Usernames passed in must already be normalized.
//
// Every user has a session epoch: sessions are only valid while they carry
// the user's current epoch, so bumping it revokes all of them at once, even
// sessions being created concurrently from an older read of the user.
type Repository interface {
	// Count returns the number of users.
	Count(ctx context.Context) (int, error)
	// Create inserts a user. Returns ErrUsernameTaken on conflict.
	Create(ctx context.Context, u NewUser) (User, error)
	// CreateFirstAdmin atomically inserts u only if no users exist yet.
	// Returns ErrSetupCompleted otherwise. Must be race-safe.
	CreateFirstAdmin(ctx context.Context, u NewUser) (User, error)
	// ByID returns ErrNotFound if absent.
	ByID(ctx context.Context, id int64) (User, error)
	// ByUsername returns ErrNotFound if absent.
	ByUsername(ctx context.Context, username string) (User, error)
	// List returns all users ordered by id.
	List(ctx context.Context) ([]User, error)
	// SetDisabled disables (as of at) or re-enables the user and returns it.
	// Disabling keeps the original time of an already disabled user, bumps
	// the session epoch and fails with ErrLastAdmin if the user is the last
	// active admin; all in one atomic step. Returns ErrNotFound if absent.
	SetDisabled(ctx context.Context, id int64, disabled bool, at time.Time) (User, error)
	// UpdatePasswordHash replaces the user's password hash and atomically
	// bumps the session epoch, returning the new epoch. Returns ErrNotFound
	// if absent.
	UpdatePasswordHash(ctx context.Context, id int64, hash string) (int64, error)
	// BumpSessionEpoch revokes all of the user's sessions and returns the new
	// epoch. Returns ErrNotFound if absent.
	BumpSessionEpoch(ctx context.Context, id int64) (int64, error)
	// Delete removes the user together with their sessions. It atomically
	// fails with ErrLastAdmin if the user is the last active admin. Returns
	// ErrNotFound if absent.
	Delete(ctx context.Context, id int64) error
}

// PasswordHasher hashes and verifies passwords. Both methods may block
// while the hasher is saturated; they give up when ctx is done and return
// ErrHasherBusy when too many callers are already waiting.
type PasswordHasher interface {
	Hash(ctx context.Context, password string) (string, error)
	// Verify reports whether password matches encoded. A malformed encoded
	// hash is an error.
	Verify(ctx context.Context, password, encoded string) (bool, error)
}
