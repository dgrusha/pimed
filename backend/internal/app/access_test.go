package app

import (
	"context"
	"errors"
	"testing"

	"pimed/internal/domain/user"
)

// accessEnv is an env with an admin and a user "bob", each signed in twice.
type accessEnv struct {
	*env
	admin, bob             user.User
	adminToken, adminOther string
	bobToken, bobOther     string
}

func newAccessEnv(t *testing.T) *accessEnv {
	t.Helper()
	ctx := context.Background()
	e := &accessEnv{env: newEnv(t)}
	res := e.setupAdmin(t)
	e.admin, e.adminToken = res.User, res.Token
	if _, err := e.svc.CreateUser(ctx, e.admin, CreateUserInput{Username: "bob", Password: "password2"}); err != nil {
		t.Fatal(err)
	}
	e.adminOther = e.login(t, "admin", "password1").Token
	bob := e.login(t, "bob", "password2")
	e.bob, e.bobToken = bob.User, bob.Token
	e.bobOther = e.login(t, "bob", "password2").Token
	return e
}

func (e *accessEnv) login(t *testing.T, username, password string) AuthResult {
	t.Helper()
	res, err := e.svc.Login(context.Background(), username, password)
	if err != nil {
		t.Fatalf("login %s: %v", username, err)
	}
	return res
}

// valid reports whether token still resolves to a user.
func (e *accessEnv) valid(token string) bool {
	_, err := e.svc.CurrentUser(context.Background(), token)
	return err == nil
}

func TestAccessControlForbiddenForNonAdmins(t *testing.T) {
	ctx := context.Background()
	e := newAccessEnv(t)
	calls := map[string]func() error{
		"disable": func() error { _, err := e.svc.SetUserDisabled(ctx, e.bob, e.admin.ID, true); return err },
		"delete":  func() error { return e.svc.DeleteUser(ctx, e.bob, e.admin.ID) },
		"reset":   func() error { return e.svc.ResetPassword(ctx, e.bob, e.admin.ID, "password9") },
		"revoke":  func() error { return e.svc.RevokeUserSessions(ctx, e.bob, e.admin.ID) },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, ErrForbidden) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if !e.valid(e.adminToken) || !e.valid(e.adminOther) {
		t.Fatal("forbidden calls revoked sessions")
	}
}

func TestAccessControlNotFound(t *testing.T) {
	ctx := context.Background()
	e := newAccessEnv(t)
	calls := map[string]func() error{
		"disable": func() error { _, err := e.svc.SetUserDisabled(ctx, e.admin, 99, true); return err },
		"delete":  func() error { return e.svc.DeleteUser(ctx, e.admin, 99) },
		"reset":   func() error { return e.svc.ResetPassword(ctx, e.admin, 99, "password9") },
		"revoke":  func() error { return e.svc.RevokeUserSessions(ctx, e.admin, 99) },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, user.ErrNotFound) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestAdminCannotTargetThemselves(t *testing.T) {
	ctx := context.Background()
	e := newAccessEnv(t)
	if _, err := e.svc.SetUserDisabled(ctx, e.admin, e.admin.ID, true); !errors.Is(err, ErrSelfAction) {
		t.Fatalf("self-disable err = %v", err)
	}
	if err := e.svc.DeleteUser(ctx, e.admin, e.admin.ID); !errors.Is(err, ErrSelfAction) {
		t.Fatalf("self-delete err = %v", err)
	}
	// Resetting your own password would skip the current-password check.
	if err := e.svc.ResetPassword(ctx, e.admin, e.admin.ID, "password9"); !errors.Is(err, ErrOwnPassword) {
		t.Fatalf("self-reset err = %v", err)
	}
	// Enabling yourself is a harmless no-op.
	if u, err := e.svc.SetUserDisabled(ctx, e.admin, e.admin.ID, false); err != nil || u.Disabled {
		t.Fatalf("self-enable = %+v, %v", u, err)
	}
	if !e.valid(e.adminToken) || !e.valid(e.adminOther) {
		t.Fatal("admin sessions revoked")
	}
	e.login(t, "admin", "password1")
}

func TestLastActiveAdminRemains(t *testing.T) {
	ctx := context.Background()
	e := newAccessEnv(t)
	carol, err := e.svc.CreateUser(ctx, e.admin, CreateUserInput{Username: "carol", Password: "password3", Role: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	// Admin disables carol; carol's (stale) actor then races to disable admin,
	// which would leave no active admin.
	if _, err := e.svc.SetUserDisabled(ctx, e.admin, carol.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SetUserDisabled(ctx, carol, e.admin.ID, true); !errors.Is(err, user.ErrLastAdmin) {
		t.Fatalf("disable last admin err = %v", err)
	}
	if err := e.svc.DeleteUser(ctx, carol, e.admin.ID); !errors.Is(err, user.ErrLastAdmin) {
		t.Fatalf("delete last admin err = %v", err)
	}
	// With carol active again, either admin may remove the other.
	if _, err := e.svc.SetUserDisabled(ctx, e.admin, carol.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.DeleteUser(ctx, carol, e.admin.ID); err != nil {
		t.Fatalf("delete with another admin left: %v", err)
	}
}

func TestDisableUser(t *testing.T) {
	ctx := context.Background()
	e := newAccessEnv(t)

	u, err := e.svc.SetUserDisabled(ctx, e.admin, e.bob.ID, true)
	if err != nil || !u.Disabled || u.ID != e.bob.ID {
		t.Fatalf("disable = %+v, %v", u, err)
	}
	if n := e.sessions.countOf(e.bob.ID); n != 0 {
		t.Fatalf("bob still has %d sessions", n)
	}
	if !e.valid(e.adminToken) {
		t.Fatal("admin session revoked")
	}

	// The correct password fails exactly like a wrong one, after one verification.
	before := e.hasher.verifies
	if _, err := e.svc.Login(ctx, "bob", "password2"); !errors.Is(err, user.ErrInvalidCredentials) {
		t.Fatalf("disabled login err = %v", err)
	}
	if e.hasher.verifies != before+1 {
		t.Fatalf("verifications = %d", e.hasher.verifies-before)
	}

	// Re-enabling allows signing in again; the revoked sessions stay revoked.
	if u, err := e.svc.SetUserDisabled(ctx, e.admin, e.bob.ID, false); err != nil || u.Disabled {
		t.Fatalf("enable = %+v, %v", u, err)
	}
	e.login(t, "bob", "password2")
	if e.valid(e.bobToken) {
		t.Fatal("old session valid again after re-enable")
	}
}

// TestRevocationRacesLogin starts a login whose user was read before an admin
// revokes the account's sessions; the session it then creates must be invalid.
func TestRevocationRacesLogin(t *testing.T) {
	ctx := context.Background()
	revocations := map[string]func(e *accessEnv) error{
		"disable": func(e *accessEnv) error { _, err := e.svc.SetUserDisabled(ctx, e.admin, e.bob.ID, true); return err },
		"reset":   func(e *accessEnv) error { return e.svc.ResetPassword(ctx, e.admin, e.bob.ID, "new-password") },
		"revoke":  func(e *accessEnv) error { return e.svc.RevokeUserSessions(ctx, e.admin, e.bob.ID) },
	}
	for name, revoke := range revocations {
		t.Run(name, func(t *testing.T) {
			e := newAccessEnv(t)
			e.hasher.during = func() {
				e.hasher.during = nil // only the racing login
				if err := revoke(e); err != nil {
					t.Fatal(err)
				}
			}
			res, err := e.svc.Login(ctx, "bob", "password2")
			if err != nil {
				t.Fatalf("racing login: %v", err)
			}
			if e.valid(res.Token) {
				t.Fatal("session created during the revocation is valid")
			}
			if e.sessions.countOf(e.bob.ID) != 0 {
				t.Fatal("rejected session not deleted")
			}
		})
	}
}

func TestDeleteUser(t *testing.T) {
	ctx := context.Background()
	e := newAccessEnv(t)
	if err := e.svc.DeleteUser(ctx, e.admin, e.bob.ID); err != nil {
		t.Fatal(err)
	}
	if e.valid(e.bobToken) {
		t.Fatal("bob's session survived deletion")
	}
	if list, _ := e.svc.ListUsers(ctx, e.admin); len(list) != 1 {
		t.Fatalf("users = %+v", list)
	}
	if err := e.svc.DeleteUser(ctx, e.admin, e.bob.ID); !errors.Is(err, user.ErrNotFound) {
		t.Fatalf("second delete err = %v", err)
	}
}

func TestResetPassword(t *testing.T) {
	ctx := context.Background()
	e := newAccessEnv(t)

	if err := e.svc.ResetPassword(ctx, e.admin, e.bob.ID, "short"); !isValidation(err) {
		t.Fatalf("short password err = %v", err)
	}
	if !e.valid(e.bobToken) {
		t.Fatal("invalid reset revoked sessions")
	}
	if err := e.svc.ResetPassword(ctx, e.admin, e.bob.ID, "new-password"); err != nil {
		t.Fatal(err)
	}
	if e.valid(e.bobToken) || e.valid(e.bobOther) || e.sessions.countOf(e.bob.ID) != 0 {
		t.Fatal("bob's sessions survived the reset")
	}
	if !e.valid(e.adminToken) {
		t.Fatal("admin session revoked")
	}
	if _, err := e.svc.Login(ctx, "bob", "password2"); !errors.Is(err, user.ErrInvalidCredentials) {
		t.Fatalf("old password err = %v", err)
	}
	e.login(t, "bob", "new-password")
}

func TestRevokeUserSessions(t *testing.T) {
	ctx := context.Background()
	e := newAccessEnv(t)
	if err := e.svc.RevokeUserSessions(ctx, e.admin, e.bob.ID); err != nil {
		t.Fatal(err)
	}
	if e.valid(e.bobToken) || e.valid(e.bobOther) || !e.valid(e.adminToken) || !e.valid(e.adminOther) {
		t.Fatal("wrong sessions revoked")
	}
	e.login(t, "bob", "password2")
	// On yourself it signs out this session too.
	if err := e.svc.RevokeUserSessions(ctx, e.admin, e.admin.ID); err != nil {
		t.Fatal(err)
	}
	if e.valid(e.adminToken) || e.valid(e.adminOther) {
		t.Fatal("self revoke left sessions")
	}
}

func TestChangePassword(t *testing.T) {
	ctx := context.Background()
	e := newAccessEnv(t)

	if _, err := e.svc.ChangePassword(ctx, e.bob, "wrong-password", "new-password"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong current err = %v", err)
	}
	if _, err := e.svc.ChangePassword(ctx, e.bob, "password2", "short"); !isValidation(err) {
		t.Fatalf("short new password err = %v", err)
	}
	if !e.valid(e.bobToken) || !e.valid(e.bobOther) {
		t.Fatal("failed change revoked sessions")
	}

	// Every old session (the caller's too) is revoked; the caller gets a new one.
	res, err := e.svc.ChangePassword(ctx, e.bob, "password2", "new-password")
	if err != nil || res.Token == "" || res.Token == e.bobToken || res.User.ID != e.bob.ID {
		t.Fatalf("ChangePassword = %+v, %v", res, err)
	}
	if !e.valid(res.Token) || e.valid(e.bobToken) || e.valid(e.bobOther) || !e.valid(e.adminToken) {
		t.Fatal("wrong sessions revoked")
	}
	if e.sessions.countOf(e.bob.ID) != 1 {
		t.Fatalf("bob has %d sessions, want only the new one", e.sessions.countOf(e.bob.ID))
	}
	if _, err := e.svc.Login(ctx, "bob", "password2"); !errors.Is(err, user.ErrInvalidCredentials) {
		t.Fatalf("old password err = %v", err)
	}
	e.login(t, "bob", "new-password")
}

func TestRevokeOtherSessions(t *testing.T) {
	e := newAccessEnv(t)
	res, err := e.svc.RevokeOtherSessions(context.Background(), e.bob)
	if err != nil || res.Token == "" || res.Token == e.bobToken {
		t.Fatalf("RevokeOtherSessions = %+v, %v", res, err)
	}
	if !e.valid(res.Token) || e.valid(e.bobToken) || e.valid(e.bobOther) || !e.valid(e.adminOther) {
		t.Fatal("wrong sessions revoked")
	}
}
