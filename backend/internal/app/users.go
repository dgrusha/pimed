package app

import (
	"context"
	"fmt"

	"pimed/internal/domain/user"
)

// CreateUserInput is the input of CreateUser. An empty Role means user.RoleUser.
type CreateUserInput struct {
	Username string
	Password string
	Role     string
}

// CreateUser creates an account. Only admins may call it.
func (s *Service) CreateUser(ctx context.Context, actor user.User, in CreateUserInput) (user.User, error) {
	if !actor.IsAdmin() {
		return user.User{}, ErrForbidden
	}
	name, err := user.NormalizeUsername(in.Username)
	if err != nil {
		return user.User{}, err
	}
	if err := user.ValidatePassword(in.Password); err != nil {
		return user.User{}, err
	}
	role := user.RoleUser
	if in.Role != "" {
		if role, err = user.ParseRole(in.Role); err != nil {
			return user.User{}, err
		}
	}
	hash, err := s.hasher.Hash(ctx, in.Password)
	if err != nil {
		return user.User{}, fmt.Errorf("hash password: %w", err)
	}
	u, err := s.users.Create(ctx, user.NewUser{
		Username:     name,
		PasswordHash: hash,
		Role:         role,
		CreatedAt:    s.nowUTC(),
	})
	if err != nil {
		return user.User{}, fmt.Errorf("create user: %w", err)
	}
	return u, nil
}

// ListUsers returns all users ordered by id. Only admins may call it.
func (s *Service) ListUsers(ctx context.Context, actor user.User) ([]user.User, error) {
	if !actor.IsAdmin() {
		return nil, ErrForbidden
	}
	users, err := s.users.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	return users, nil
}

// SetUserDisabled disables or re-enables an account and returns it.
// Disabling revokes all of the user's sessions. Only admins may call it, and
// not on their own account (ErrSelfAction); the repository also refuses to
// disable the last active admin (user.ErrLastAdmin).
func (s *Service) SetUserDisabled(ctx context.Context, actor user.User, id int64, disabled bool) (user.User, error) {
	if !actor.IsAdmin() {
		return user.User{}, ErrForbidden
	}
	if disabled && id == actor.ID {
		return user.User{}, ErrSelfAction
	}
	u, err := s.users.SetDisabled(ctx, id, disabled, s.nowUTC())
	if err != nil {
		return user.User{}, fmt.Errorf("set user disabled: %w", err)
	}
	if u.Disabled {
		s.cleanupSessions(ctx, u.ID, u.SessionEpoch)
	}
	return u, nil
}

// DeleteUser deletes an account. Only admins may call it, and not on their
// own account (ErrSelfAction); the repository also refuses to delete the last
// active admin (user.ErrLastAdmin).
func (s *Service) DeleteUser(ctx context.Context, actor user.User, id int64) error {
	if !actor.IsAdmin() {
		return ErrForbidden
	}
	if id == actor.ID {
		return ErrSelfAction
	}
	// The user's sessions go with it (see user.Repository.Delete).
	if err := s.users.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	return nil
}

// ResetPassword sets a new password for another account and revokes all of
// its sessions. Only admins may call it; their own password must be changed
// with ChangePassword, which checks the current one (ErrOwnPassword).
func (s *Service) ResetPassword(ctx context.Context, actor user.User, id int64, password string) error {
	if !actor.IsAdmin() {
		return ErrForbidden
	}
	if id == actor.ID {
		return ErrOwnPassword
	}
	// Check existence before paying for a hash.
	if _, err := s.users.ByID(ctx, id); err != nil {
		return fmt.Errorf("get user: %w", err)
	}
	if err := user.ValidatePassword(password); err != nil {
		return err
	}
	hash, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	epoch, err := s.users.UpdatePasswordHash(ctx, id, hash)
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	s.cleanupSessions(ctx, id, epoch)
	return nil
}

// RevokeUserSessions signs an account out everywhere (on their own account,
// admins include the current session). Only admins may call it.
func (s *Service) RevokeUserSessions(ctx context.Context, actor user.User, id int64) error {
	if !actor.IsAdmin() {
		return ErrForbidden
	}
	epoch, err := s.users.BumpSessionEpoch(ctx, id)
	if err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	s.cleanupSessions(ctx, id, epoch)
	return nil
}
