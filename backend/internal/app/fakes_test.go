package app

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"pimed/internal/domain/feature"
	"pimed/internal/domain/session"
	"pimed/internal/domain/user"
)

type fakeUsers struct {
	mu     sync.Mutex
	users  []user.User
	lastID int64
}

func (f *fakeUsers) Count(context.Context) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.users), nil
}

func (f *fakeUsers) insert(u user.NewUser) (user.User, error) {
	for _, e := range f.users {
		if e.Username == u.Username {
			return user.User{}, user.ErrUsernameTaken
		}
	}
	f.lastID++
	nu := user.User{ID: f.lastID, Username: u.Username, PasswordHash: u.PasswordHash, Role: u.Role, CreatedAt: u.CreatedAt}
	f.users = append(f.users, nu)
	return nu, nil
}

func (f *fakeUsers) Create(_ context.Context, u user.NewUser) (user.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.insert(u)
}

func (f *fakeUsers) CreateFirstAdmin(_ context.Context, u user.NewUser) (user.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.users) > 0 {
		return user.User{}, user.ErrSetupCompleted
	}
	return f.insert(u)
}

func (f *fakeUsers) ByID(_ context.Context, id int64) (user.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.ID == id {
			return u, nil
		}
	}
	return user.User{}, user.ErrNotFound
}

func (f *fakeUsers) ByUsername(_ context.Context, name string) (user.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.Username == name {
			return u, nil
		}
	}
	return user.User{}, user.ErrNotFound
}

func (f *fakeUsers) List(context.Context) ([]user.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.users), nil
}

// update applies fn to the user with id, or returns user.ErrNotFound.
func (f *fakeUsers) update(id int64, fn func(*user.User)) (user.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.users {
		if f.users[i].ID == id {
			fn(&f.users[i])
			return f.users[i], nil
		}
	}
	return user.User{}, user.ErrNotFound
}

// lastActiveAdmin reports whether u is the only admin that is not disabled.
// Caller holds mu.
func (f *fakeUsers) lastActiveAdmin(u user.User) bool {
	if !u.IsAdmin() || u.Disabled {
		return false
	}
	for _, o := range f.users {
		if o.ID != u.ID && o.IsAdmin() && !o.Disabled {
			return false
		}
	}
	return true
}

func (f *fakeUsers) SetDisabled(_ context.Context, id int64, disabled bool, _ time.Time) (user.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.users {
		u := &f.users[i]
		if u.ID != id {
			continue
		}
		if disabled {
			if f.lastActiveAdmin(*u) {
				return user.User{}, user.ErrLastAdmin
			}
			u.SessionEpoch++
		}
		u.Disabled = disabled
		return *u, nil
	}
	return user.User{}, user.ErrNotFound
}

func (f *fakeUsers) UpdatePasswordHash(_ context.Context, id int64, hash string) (int64, error) {
	u, err := f.update(id, func(u *user.User) { u.PasswordHash = hash; u.SessionEpoch++ })
	return u.SessionEpoch, err
}

func (f *fakeUsers) BumpSessionEpoch(_ context.Context, id int64) (int64, error) {
	u, err := f.update(id, func(u *user.User) { u.SessionEpoch++ })
	return u.SessionEpoch, err
}

func (f *fakeUsers) Delete(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, u := range f.users {
		if u.ID == id {
			if f.lastActiveAdmin(u) {
				return user.ErrLastAdmin
			}
			f.users = slices.Delete(f.users, i, i+1)
			return nil
		}
	}
	return user.ErrNotFound
}

type fakeSetupCodes struct {
	mu      sync.Mutex
	code    string
	cleared bool
}

func (f *fakeSetupCodes) Verify(code string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.cleared && code == f.code
}

func (f *fakeSetupCodes) Clear() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cleared = true
}

type fakeFeatures struct {
	mu sync.Mutex
	m  map[feature.Key]bool
}

func (f *fakeFeatures) EnabledStates(context.Context) (map[feature.Key]bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.m), nil
}

func (f *fakeFeatures) SetEnabled(_ context.Context, key feature.Key, enabled bool, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.m == nil {
		f.m = map[feature.Key]bool{}
	}
	f.m[key] = enabled
	return nil
}

type fakeSessions struct {
	mu sync.Mutex
	m  map[string]session.Session
}

func newFakeSessions() *fakeSessions { return &fakeSessions{m: map[string]session.Session{}} }

func (f *fakeSessions) Create(_ context.Context, s session.Session) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.m[s.TokenHash] = s
	return nil
}

func (f *fakeSessions) Get(_ context.Context, h string) (session.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.m[h]
	if !ok {
		return session.Session{}, session.ErrNotFound
	}
	return s, nil
}

func (f *fakeSessions) Delete(_ context.Context, h string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.m, h)
	return nil
}

func (f *fakeSessions) DeleteStale(_ context.Context, userID, epoch int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for h, s := range f.m {
		if s.UserID == userID && s.Epoch < epoch {
			delete(f.m, h)
		}
	}
	return nil
}

// countOf returns the number of sessions of the user.
func (f *fakeSessions) countOf(userID int64) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, s := range f.m {
		if s.UserID == userID {
			n++
		}
	}
	return n
}

func (f *fakeSessions) DeleteExpired(_ context.Context, now time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var n int64
	for h, s := range f.m {
		if s.Expired(now) {
			delete(f.m, h)
			n++
		}
	}
	return n, nil
}

func (f *fakeSessions) len() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.m)
}

// fakeHasher "hashes" by prefixing; counts Verify calls.
type fakeHasher struct {
	mu       sync.Mutex
	verifies int
	err      error  // returned by Verify when set
	during   func() // called inside Verify when set (simulates a slow hash)
}

func (h *fakeHasher) Hash(_ context.Context, p string) (string, error) { return "hash:" + p, nil }

func (h *fakeHasher) Verify(_ context.Context, p, encoded string) (bool, error) {
	h.mu.Lock()
	h.verifies++
	err, during := h.err, h.during
	h.mu.Unlock()
	if during != nil {
		during()
	}
	if err != nil {
		return false, err
	}
	if !strings.HasPrefix(encoded, "hash:") {
		return false, fmt.Errorf("malformed hash")
	}
	return encoded == "hash:"+p, nil
}

type seqTokens struct {
	mu sync.Mutex
	n  int
}

func (t *seqTokens) NewToken() (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.n++
	return fmt.Sprintf("token-%d", t.n), nil
}

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}
