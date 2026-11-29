package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"pimed/internal/domain/user"
)

// UserRepository implements user.Repository.
type UserRepository struct{ db *sql.DB }

// NewUserRepository returns a UserRepository backed by db.
func NewUserRepository(db *sql.DB) *UserRepository { return &UserRepository{db: db} }

var _ user.Repository = (*UserRepository)(nil)

const userColumns = `id, username, password_hash, role, created_at, disabled_at, session_epoch`

type rowScanner interface{ Scan(dest ...any) error }

func scanUser(s rowScanner) (user.User, error) {
	var (
		u        user.User
		role     string
		created  int64
		disabled sql.NullInt64
	)
	if err := s.Scan(&u.ID, &u.Username, &u.PasswordHash, &role, &created, &disabled, &u.SessionEpoch); err != nil {
		return user.User{}, err
	}
	u.Role, u.CreatedAt, u.Disabled = user.Role(role), fromUnix(created), disabled.Valid
	return u, nil
}

// Count implements user.Repository.
func (r *UserRepository) Count(ctx context.Context) (int, error) {
	var n int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		return 0, fmt.Errorf("sqlite: count users: %w", err)
	}
	return n, nil
}

// Create implements user.Repository.
func (r *UserRepository) Create(ctx context.Context, u user.NewUser) (user.User, error) {
	row := r.db.QueryRowContext(ctx,
		`INSERT INTO users (username, password_hash, role, created_at) VALUES (?, ?, ?, ?)
		 RETURNING `+userColumns,
		u.Username, u.PasswordHash, string(u.Role), unix(u.CreatedAt))
	created, err := scanUser(row)
	if isUniqueViolation(err) {
		return user.User{}, user.ErrUsernameTaken
	}
	if err != nil {
		return user.User{}, fmt.Errorf("sqlite: insert user: %w", err)
	}
	return created, nil
}

// CreateFirstAdmin implements user.Repository. The emptiness check and the
// insert are a single statement, which SQLite executes atomically under its
// write lock, so concurrent callers cannot both succeed.
func (r *UserRepository) CreateFirstAdmin(ctx context.Context, u user.NewUser) (user.User, error) {
	row := r.db.QueryRowContext(ctx,
		`INSERT INTO users (username, password_hash, role, created_at)
		 SELECT ?, ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM users)
		 RETURNING `+userColumns,
		u.Username, u.PasswordHash, string(u.Role), unix(u.CreatedAt))
	created, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return user.User{}, user.ErrSetupCompleted
	}
	if err != nil {
		return user.User{}, fmt.Errorf("sqlite: insert first admin: %w", err)
	}
	return created, nil
}

// ByID implements user.Repository.
func (r *UserRepository) ByID(ctx context.Context, id int64) (user.User, error) {
	return r.one(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id)
}

// ByUsername implements user.Repository.
func (r *UserRepository) ByUsername(ctx context.Context, username string) (user.User, error) {
	return r.one(ctx, `SELECT `+userColumns+` FROM users WHERE username = ?`, username)
}

func (r *UserRepository) one(ctx context.Context, query string, arg any) (user.User, error) {
	u, err := scanUser(r.db.QueryRowContext(ctx, query, arg))
	if errors.Is(err, sql.ErrNoRows) {
		return user.User{}, user.ErrNotFound
	}
	if err != nil {
		return user.User{}, fmt.Errorf("sqlite: get user: %w", err)
	}
	return u, nil
}

// List implements user.Repository.
func (r *UserRepository) List(ctx context.Context) ([]user.User, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+userColumns+` FROM users ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list users: %w", err)
	}
	defer rows.Close()
	users := []user.User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("sqlite: scan user: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: list users: %w", err)
	}
	return users, nil
}

// lastActiveAdmin is a condition on the users row being updated or deleted:
// it is the only admin that is not disabled.
const lastActiveAdmin = `role = 'admin' AND disabled_at IS NULL AND NOT EXISTS (
	SELECT 1 FROM users AS other
	WHERE other.role = 'admin' AND other.disabled_at IS NULL AND other.id <> users.id)`

// SetDisabled implements user.Repository. The last-admin check, the update
// and the epoch bump are one statement, so concurrent calls cannot disable
// every admin.
func (r *UserRepository) SetDisabled(ctx context.Context, id int64, disabled bool, at time.Time) (user.User, error) {
	u, err := scanUser(r.db.QueryRowContext(ctx,
		`UPDATE users SET
			disabled_at   = CASE WHEN ? THEN COALESCE(disabled_at, ?) END,
			session_epoch = session_epoch + CASE WHEN ? THEN 1 ELSE 0 END
		 WHERE id = ? AND NOT (? AND `+lastActiveAdmin+`)
		 RETURNING `+userColumns,
		disabled, unix(at), disabled, id, disabled))
	if errors.Is(err, sql.ErrNoRows) {
		return user.User{}, r.notFoundOrLastAdmin(ctx, id)
	}
	if err != nil {
		return user.User{}, fmt.Errorf("sqlite: set user disabled: %w", err)
	}
	return u, nil
}

// UpdatePasswordHash implements user.Repository.
func (r *UserRepository) UpdatePasswordHash(ctx context.Context, id int64, hash string) (int64, error) {
	return r.bumpEpoch(ctx, `password_hash = ?, `, hash, id)
}

// BumpSessionEpoch implements user.Repository.
func (r *UserRepository) BumpSessionEpoch(ctx context.Context, id int64) (int64, error) {
	return r.bumpEpoch(ctx, ``, id)
}

// bumpEpoch increments the user's session epoch, applying the extra SET
// assignments (ending in ", ") in the same statement, and returns the new
// epoch. args are the assignments' values followed by the id.
func (r *UserRepository) bumpEpoch(ctx context.Context, set string, args ...any) (int64, error) {
	var epoch int64
	err := r.db.QueryRowContext(ctx,
		`UPDATE users SET `+set+`session_epoch = session_epoch + 1 WHERE id = ? RETURNING session_epoch`,
		args...).Scan(&epoch)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, user.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("sqlite: bump session epoch: %w", err)
	}
	return epoch, nil
}

// Delete implements user.Repository. The user's sessions are removed by the
// ON DELETE CASCADE foreign key; the last-admin check is part of the
// statement.
func (r *UserRepository) Delete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM users WHERE id = ? AND NOT (`+lastActiveAdmin+`)`, id)
	if err != nil {
		return fmt.Errorf("sqlite: delete user: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("sqlite: delete user: %w", err)
	}
	if n == 0 {
		return r.notFoundOrLastAdmin(ctx, id)
	}
	return nil
}

// notFoundOrLastAdmin explains why a guarded statement affected no row.
func (r *UserRepository) notFoundOrLastAdmin(ctx context.Context, id int64) error {
	var exists bool
	if err := r.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = ?)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("sqlite: get user: %w", err)
	}
	if exists {
		return user.ErrLastAdmin
	}
	return user.ErrNotFound
}
