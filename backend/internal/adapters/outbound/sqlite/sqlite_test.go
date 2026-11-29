package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pimed/internal/domain/feature"
	"pimed/internal/domain/session"
	"pimed/internal/domain/user"
)

func openTest(t *testing.T) *sql.DB {
	t.Helper()
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

var t0 = time.Date(2026, 11, 14, 19, 40, 0, 0, time.UTC)

func newUser(name string, role user.Role) user.NewUser {
	return user.NewUser{Username: name, PasswordHash: "h", Role: role, CreatedAt: t0}
}

func TestMigrateIdempotentAndPragmas(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "m.db")
	for range 2 {
		db, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		var version int
		if err := db.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil || version != 3 {
			t.Fatalf("version = %d, %v", version, err)
		}
		var mode string
		var fk int
		db.QueryRow(`PRAGMA journal_mode`).Scan(&mode)
		db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk)
		if mode != "wal" || fk != 1 {
			t.Fatalf("journal_mode=%q foreign_keys=%d", mode, fk)
		}
		db.Close()
	}
}

func TestUserRepository(t *testing.T) {
	ctx := context.Background()
	repo := NewUserRepository(openTest(t))

	if n, err := repo.Count(ctx); err != nil || n != 0 {
		t.Fatalf("Count = %d, %v", n, err)
	}
	admin, err := repo.CreateFirstAdmin(ctx, newUser("admin", user.RoleAdmin))
	if err != nil || admin.ID == 0 || !admin.CreatedAt.Equal(t0) || admin.Role != user.RoleAdmin {
		t.Fatalf("CreateFirstAdmin = %+v, %v", admin, err)
	}
	if _, err := repo.CreateFirstAdmin(ctx, newUser("admin2", user.RoleAdmin)); !errors.Is(err, user.ErrSetupCompleted) {
		t.Fatalf("second CreateFirstAdmin err = %v", err)
	}
	bob, err := repo.Create(ctx, newUser("bob", user.RoleUser))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Create(ctx, newUser("bob", user.RoleUser)); !errors.Is(err, user.ErrUsernameTaken) {
		t.Fatalf("duplicate err = %v", err)
	}
	if _, err := repo.Create(ctx, newUser("Bob", user.RoleUser)); err == nil {
		t.Fatal("non-lowercase username accepted by schema")
	}

	tests := []struct {
		name    string
		get     func() (user.User, error)
		wantID  int64
		wantErr error
	}{
		{"by id", func() (user.User, error) { return repo.ByID(ctx, bob.ID) }, bob.ID, nil},
		{"by name", func() (user.User, error) { return repo.ByUsername(ctx, "admin") }, admin.ID, nil},
		{"missing id", func() (user.User, error) { return repo.ByID(ctx, 999) }, 0, user.ErrNotFound},
		{"missing name", func() (user.User, error) { return repo.ByUsername(ctx, "nobody") }, 0, user.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, err := tt.get()
			if !errors.Is(err, tt.wantErr) || u.ID != tt.wantID {
				t.Fatalf("got %+v, %v", u, err)
			}
		})
	}

	list, err := repo.List(ctx)
	if err != nil || len(list) != 2 || list[0].ID != admin.ID || list[1].ID != bob.ID {
		t.Fatalf("List = %+v, %v", list, err)
	}
}

func TestUserRepositoryAccessControl(t *testing.T) {
	ctx := context.Background()
	db := openTest(t)
	repo := NewUserRepository(db)
	sessions := NewSessionRepository(db)

	bob, err := repo.Create(ctx, newUser("bob", user.RoleUser))
	if err != nil || bob.Disabled {
		t.Fatalf("Create = %+v, %v", bob, err)
	}

	// Disable (bumps the epoch), disable again (keeps the first time), enable.
	u, err := repo.SetDisabled(ctx, bob.ID, true, t0)
	if err != nil || !u.Disabled || u.ID != bob.ID || u.SessionEpoch != 1 {
		t.Fatalf("SetDisabled(true) = %+v, %v", u, err)
	}
	if u, err := repo.SetDisabled(ctx, bob.ID, true, t0.Add(time.Hour)); err != nil || u.SessionEpoch != 2 {
		t.Fatalf("second SetDisabled(true) = %+v, %v", u, err)
	}
	var at int64
	if err := db.QueryRow(`SELECT disabled_at FROM users WHERE id = ?`, bob.ID).Scan(&at); err != nil || at != t0.Unix() {
		t.Fatalf("disabled_at = %d, %v", at, err)
	}
	if u, err := repo.ByUsername(ctx, "bob"); err != nil || !u.Disabled {
		t.Fatalf("ByUsername = %+v, %v", u, err)
	}
	if u, err := repo.SetDisabled(ctx, bob.ID, false, t0); err != nil || u.Disabled || u.SessionEpoch != 2 {
		t.Fatalf("SetDisabled(false) = %+v, %v", u, err)
	}
	if _, err := repo.SetDisabled(ctx, 999, true, t0); !errors.Is(err, user.ErrNotFound) {
		t.Fatalf("SetDisabled missing err = %v", err)
	}

	if epoch, err := repo.UpdatePasswordHash(ctx, bob.ID, "h2"); err != nil || epoch != 3 {
		t.Fatalf("UpdatePasswordHash = %d, %v", epoch, err)
	}
	if u, _ := repo.ByID(ctx, bob.ID); u.PasswordHash != "h2" || u.SessionEpoch != 3 {
		t.Fatalf("after password update = %+v", u)
	}
	if _, err := repo.UpdatePasswordHash(ctx, 999, "h"); !errors.Is(err, user.ErrNotFound) {
		t.Fatalf("UpdatePasswordHash missing err = %v", err)
	}
	if epoch, err := repo.BumpSessionEpoch(ctx, bob.ID); err != nil || epoch != 4 {
		t.Fatalf("BumpSessionEpoch = %d, %v", epoch, err)
	}
	if _, err := repo.BumpSessionEpoch(ctx, 999); !errors.Is(err, user.ErrNotFound) {
		t.Fatalf("BumpSessionEpoch missing err = %v", err)
	}

	// Deleting a user cascades to their sessions.
	if err := sessions.Create(ctx, session.Session{TokenHash: "s", UserID: bob.ID, CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(ctx, bob.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := sessions.Get(ctx, "s"); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("session after user delete err = %v", err)
	}
	if err := repo.Delete(ctx, bob.ID); !errors.Is(err, user.ErrNotFound) {
		t.Fatalf("second Delete err = %v", err)
	}
	// A session for a deleted user is refused distinctly.
	if err := sessions.Create(ctx, session.Session{TokenHash: "late", UserID: bob.ID, CreatedAt: t0, ExpiresAt: t0}); !errors.Is(err, session.ErrUnknownUser) {
		t.Fatalf("session for deleted user err = %v", err)
	}
}

func TestLastActiveAdmin(t *testing.T) {
	ctx := context.Background()
	repo := NewUserRepository(openTest(t))
	a, _ := repo.Create(ctx, newUser("a", user.RoleAdmin))
	b, _ := repo.Create(ctx, newUser("b", user.RoleAdmin))
	plain, _ := repo.Create(ctx, newUser("plain", user.RoleUser))

	if _, err := repo.SetDisabled(ctx, b.ID, true, t0); err != nil {
		t.Fatalf("disable one of two admins: %v", err)
	}
	if _, err := repo.SetDisabled(ctx, a.ID, true, t0); !errors.Is(err, user.ErrLastAdmin) {
		t.Fatalf("disable last admin err = %v", err)
	}
	if err := repo.Delete(ctx, a.ID); !errors.Is(err, user.ErrLastAdmin) {
		t.Fatalf("delete last admin err = %v", err)
	}
	// Non-admins and disabled admins are never "the last admin".
	if _, err := repo.SetDisabled(ctx, plain.ID, true, t0); err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(ctx, b.ID); err != nil {
		t.Fatalf("delete disabled admin: %v", err)
	}
	if u, err := repo.ByID(ctx, a.ID); err != nil || u.Disabled {
		t.Fatalf("last admin = %+v, %v", u, err)
	}

	// Concurrent mutual disables leave an active admin.
	c, _ := repo.Create(ctx, newUser("c", user.RoleAdmin))
	var wg sync.WaitGroup
	for _, id := range []int64{a.ID, c.ID} {
		wg.Go(func() { repo.SetDisabled(ctx, id, true, t0) })
	}
	wg.Wait()
	ua, _ := repo.ByID(ctx, a.ID)
	uc, _ := repo.ByID(ctx, c.ID)
	if ua.Disabled == uc.Disabled {
		t.Fatalf("a disabled=%v, c disabled=%v; want exactly one", ua.Disabled, uc.Disabled)
	}
}

func TestFeatureRepository(t *testing.T) {
	ctx := context.Background()
	repo := NewFeatureRepository(openTest(t))

	if states, err := repo.EnabledStates(ctx); err != nil || len(states) != 0 {
		t.Fatalf("EnabledStates = %v, %v", states, err)
	}
	for _, step := range []struct {
		key     feature.Key
		enabled bool
	}{{feature.Music, false}, {feature.Files, true}, {feature.Music, true}, {feature.Music, false}} {
		if err := repo.SetEnabled(ctx, step.key, step.enabled, t0); err != nil {
			t.Fatal(err)
		}
	}
	states, err := repo.EnabledStates(ctx)
	if err != nil || len(states) != 2 || states[feature.Music] || !states[feature.Files] {
		t.Fatalf("EnabledStates = %v, %v", states, err)
	}
	var updated int64
	if err := repo.db.QueryRow(`SELECT updated_at FROM feature_settings WHERE key = 'music'`).Scan(&updated); err != nil || updated != t0.Unix() {
		t.Fatalf("updated_at = %d, %v", updated, err)
	}
}

func TestCreateFirstAdminRace(t *testing.T) {
	ctx := context.Background()
	repo := NewUserRepository(openTest(t))

	var wg sync.WaitGroup
	var ok, completed atomic.Int32
	start := make(chan struct{})
	for i := range 20 {
		wg.Go(func() {
			<-start
			_, err := repo.CreateFirstAdmin(ctx, newUser(fmt.Sprintf("admin%d", i), user.RoleAdmin))
			switch {
			case err == nil:
				ok.Add(1)
			case errors.Is(err, user.ErrSetupCompleted):
				completed.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
	close(start)
	wg.Wait()
	if ok.Load() != 1 || completed.Load() != 19 {
		t.Fatalf("ok=%d completed=%d", ok.Load(), completed.Load())
	}
	if n, _ := repo.Count(ctx); n != 1 {
		t.Fatalf("users = %d", n)
	}
}

func TestSessionRepository(t *testing.T) {
	ctx := context.Background()
	db := openTest(t)
	users := NewUserRepository(db)
	repo := NewSessionRepository(db)

	u, err := users.Create(ctx, newUser("alice", user.RoleUser))
	if err != nil {
		t.Fatal(err)
	}
	live := session.Session{TokenHash: "live", UserID: u.ID, Epoch: 7, CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)}
	dead := session.Session{TokenHash: "dead", UserID: u.ID, CreatedAt: t0, ExpiresAt: t0.Add(time.Minute)}
	for _, s := range []session.Session{live, dead} {
		if err := repo.Create(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.Create(ctx, session.Session{TokenHash: "orphan", UserID: 999, CreatedAt: t0, ExpiresAt: t0}); !errors.Is(err, session.ErrUnknownUser) {
		t.Fatalf("orphan session err = %v", err)
	}

	got, err := repo.Get(ctx, "live")
	if err != nil || got != live {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	if _, err := repo.Get(ctx, "nope"); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("Get missing err = %v", err)
	}

	n, err := repo.DeleteExpired(ctx, t0.Add(30*time.Minute))
	if err != nil || n != 1 {
		t.Fatalf("DeleteExpired = %d, %v", n, err)
	}
	if err := repo.Delete(ctx, "live"); err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(ctx, "live"); err != nil {
		t.Fatalf("second delete: %v", err)
	}
	if _, err := repo.Get(ctx, "live"); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("after delete err = %v", err)
	}

	// Stale sessions are deleted per user by epoch.
	bob, err := users.Create(ctx, newUser("bob", user.RoleUser))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []session.Session{
		{TokenHash: "a1", UserID: u.ID, Epoch: 1}, {TokenHash: "a2", UserID: u.ID, Epoch: 2}, {TokenHash: "a3", UserID: u.ID, Epoch: 3},
		{TokenHash: "b1", UserID: bob.ID, Epoch: 1},
	} {
		s.CreatedAt, s.ExpiresAt = t0, t0.Add(time.Hour)
		if err := repo.Create(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	exists := func(h string) bool {
		_, err := repo.Get(ctx, h)
		return err == nil
	}
	if err := repo.DeleteStale(ctx, u.ID, 3); err != nil {
		t.Fatal(err)
	}
	if exists("a1") || exists("a2") || !exists("a3") || !exists("b1") {
		t.Fatal("DeleteStale removed the wrong sessions")
	}
}
