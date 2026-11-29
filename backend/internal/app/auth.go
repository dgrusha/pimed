package app

import (
	"context"
	"errors"
	"fmt"

	"pimed/internal/domain/session"
	"pimed/internal/domain/user"
)

// maxTokenLen bounds tokens accepted from clients (ours are 43 chars).
const maxTokenLen = 128

// Login verifies credentials and starts a session. Unknown users, wrong
// passwords and disabled accounts all yield user.ErrInvalidCredentials after
// one hash verification.
func (s *Service) Login(ctx context.Context, username, password string) (AuthResult, error) {
	name, nameErr := user.NormalizeUsername(username)
	var u user.User
	encoded := s.dummyHash
	if nameErr == nil {
		found, err := s.users.ByUsername(ctx, name)
		switch {
		case err == nil:
			u, encoded = found, found.PasswordHash
		case !errors.Is(err, user.ErrNotFound):
			return AuthResult{}, fmt.Errorf("find user: %w", err)
		}
	}
	ok, err := s.hasher.Verify(ctx, password, encoded)
	if err != nil {
		return AuthResult{}, fmt.Errorf("verify password: %w", err)
	}
	// Disabled accounts get the same answer as wrong credentials, after the
	// same verification, so neither timing nor message reveals the state.
	if !ok || u.ID == 0 || u.Disabled {
		return AuthResult{}, user.ErrInvalidCredentials
	}
	// The session carries the epoch read before the (slow) verification, so a
	// revocation meanwhile (password reset, disable, sign-out everywhere) also
	// invalidates it.
	res, err := s.startSession(ctx, u)
	if errors.Is(err, session.ErrUnknownUser) {
		return AuthResult{}, user.ErrInvalidCredentials // deleted meanwhile
	}
	return res, err
}

// Logout deletes the session identified by token, if any.
func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" || len(token) > maxTokenLen {
		return nil
	}
	if err := s.sessions.Delete(ctx, session.HashToken(token)); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// CurrentUser resolves a session token to its user. Missing, unknown,
// expired and revoked sessions (user disabled, or created before the user's
// session epoch moved on) yield ErrUnauthenticated; expired and revoked ones
// are deleted.
func (s *Service) CurrentUser(ctx context.Context, token string) (user.User, error) {
	if token == "" || len(token) > maxTokenLen {
		return user.User{}, ErrUnauthenticated
	}
	hash := session.HashToken(token)
	sess, err := s.sessions.Get(ctx, hash)
	if errors.Is(err, session.ErrNotFound) {
		return user.User{}, ErrUnauthenticated
	}
	if err != nil {
		return user.User{}, fmt.Errorf("get session: %w", err)
	}
	if sess.Expired(s.now()) {
		if err := s.sessions.Delete(ctx, hash); err != nil {
			return user.User{}, fmt.Errorf("delete expired session: %w", err)
		}
		return user.User{}, ErrUnauthenticated
	}
	u, err := s.users.ByID(ctx, sess.UserID)
	if errors.Is(err, user.ErrNotFound) {
		return user.User{}, ErrUnauthenticated
	}
	if err != nil {
		return user.User{}, fmt.Errorf("get session user: %w", err)
	}
	if u.Disabled || sess.Epoch != u.SessionEpoch {
		if err := s.sessions.Delete(ctx, hash); err != nil {
			return user.User{}, fmt.Errorf("delete revoked session: %w", err)
		}
		return user.User{}, ErrUnauthenticated
	}
	return u, nil
}

// PruneSessions deletes all expired sessions.
func (s *Service) PruneSessions(ctx context.Context) (int64, error) {
	n, err := s.sessions.DeleteExpired(ctx, s.now())
	if err != nil {
		return 0, fmt.Errorf("prune sessions: %w", err)
	}
	return n, nil
}

// ChangePassword replaces the actor's password after checking the current
// one (ErrWrongPassword otherwise) and revokes all of the actor's sessions,
// including the caller's: the result is a fresh session to replace it.
func (s *Service) ChangePassword(ctx context.Context, actor user.User, currentPassword, newPassword string) (AuthResult, error) {
	if err := user.ValidatePassword(newPassword); err != nil {
		return AuthResult{}, err
	}
	ok, err := s.hasher.Verify(ctx, currentPassword, actor.PasswordHash)
	if err != nil {
		return AuthResult{}, fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return AuthResult{}, ErrWrongPassword
	}
	hash, err := s.hasher.Hash(ctx, newPassword)
	if err != nil {
		return AuthResult{}, fmt.Errorf("hash password: %w", err)
	}
	epoch, err := s.users.UpdatePasswordHash(ctx, actor.ID, hash)
	if err != nil {
		return AuthResult{}, fmt.Errorf("update password: %w", err)
	}
	actor.PasswordHash = hash
	return s.rotateSession(ctx, actor, epoch)
}

// RevokeOtherSessions revokes all of the actor's sessions, including the
// caller's: the result is a fresh session to replace it, so a leaked copy of
// the old cookie stops working too.
func (s *Service) RevokeOtherSessions(ctx context.Context, actor user.User) (AuthResult, error) {
	epoch, err := s.users.BumpSessionEpoch(ctx, actor.ID)
	if err != nil {
		return AuthResult{}, fmt.Errorf("revoke sessions: %w", err)
	}
	return s.rotateSession(ctx, actor, epoch)
}

// rotateSession starts a session for u at its new epoch and cleans up the
// sessions of older epochs (the caller's previous one included).
func (s *Service) rotateSession(ctx context.Context, u user.User, epoch int64) (AuthResult, error) {
	u.SessionEpoch = epoch
	res, err := s.startSession(ctx, u)
	if err != nil {
		return AuthResult{}, err
	}
	s.cleanupSessions(ctx, u.ID, epoch)
	return res, nil
}

// cleanupSessions deletes the user's sessions from epochs before epoch. They
// are already invalid (CurrentUser rejects and deletes them), so this is best
// effort: a failure must not fail the change that revoked them.
func (s *Service) cleanupSessions(ctx context.Context, userID, epoch int64) {
	_ = s.sessions.DeleteStale(ctx, userID, epoch)
}
