// Package setupcode implements app.SetupCodes with a one-time code kept in a
// file, so the code survives restarts until first-run setup is done.
package setupcode

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// alphabet is Crockford's base32 (no I, L, O, U): 5 bits per character.
const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// codeLen characters give 60 bits of entropy, shown as XXXX-XXXX-XXXX.
const codeLen = 12

// Store holds the current setup code. The zero value is not usable; create
// one with Load or Closed.
type Store struct {
	mu   sync.Mutex
	path string
	code string // normalized; "" once setup is closed
	log  *slog.Logger
}

// Load returns a Store with the code from path, or with a newly generated
// code written to path (mode 0600) if the file is missing or invalid.
// log may be nil.
func Load(path string, log *slog.Logger) (*Store, error) {
	s := Closed(path, log)
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if code := normalize(string(data)); valid(code) {
			// Tighten a file created by hand or by an older version.
			if err := os.Chmod(path, 0o600); err != nil {
				return nil, fmt.Errorf("setupcode: chmod %s: %w", path, err)
			}
			s.code = code
			return s, nil
		}
		s.log.Warn("invalid setup code file, generating a new code", "file", path)
	case !errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("setupcode: read %s: %w", path, err)
	}
	code, err := generate()
	if err != nil {
		return nil, err
	}
	if err := writeAtomic(path, format(code)+"\n"); err != nil {
		return nil, err
	}
	s.code = code
	return s, nil
}

// Closed returns a Store without a code (setup already done): Verify always
// fails. Clear still removes a leftover file at path. log may be nil.
func Closed(path string, log *slog.Logger) *Store {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Store{path: path, log: log}
}

// Code returns the current code formatted as XXXX-XXXX-XXXX, or "".
func (s *Store) Code() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code == "" {
		return ""
	}
	return format(s.code)
}

// Verify implements app.SetupCodes. Case, dashes and spaces are ignored; the
// comparison takes constant time.
func (s *Store) Verify(code string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.code != "" && subtle.ConstantTimeCompare([]byte(normalize(code)), []byte(s.code)) == 1
}

// Clear implements app.SetupCodes: it forgets the code and deletes the file.
// A failed deletion is logged; the code is invalid either way.
func (s *Store) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.code = ""
	if err := os.Remove(s.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.log.Warn("could not delete setup code file", "file", s.path, "err", err)
	}
}

func normalize(code string) string {
	return strings.NewReplacer("-", "", " ", "").Replace(strings.ToUpper(strings.TrimSpace(code)))
}

func valid(code string) bool {
	if len(code) != codeLen {
		return false
	}
	for i := 0; i < len(code); i++ {
		if !strings.ContainsRune(alphabet, rune(code[i])) {
			return false
		}
	}
	return true
}

func format(code string) string {
	return code[0:4] + "-" + code[4:8] + "-" + code[8:12]
}

func generate() (string, error) {
	b := make([]byte, codeLen)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("setupcode: generate: %w", err)
	}
	for i := range b {
		b[i] = alphabet[b[i]%byte(len(alphabet))] // 256 is a multiple of 32: no bias
	}
	return string(b), nil
}

// writeAtomic writes data to a temporary file next to path (created 0600) and
// renames it into place, so readers never see a partial code.
func writeAtomic(path, data string) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".setup-code-*")
	if err != nil {
		return fmt.Errorf("setupcode: create temp file: %w", err)
	}
	tmp := f.Name()
	defer os.Remove(tmp) // no-op after a successful rename
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return fmt.Errorf("setupcode: chmod %s: %w", tmp, err)
	}
	if _, err := f.WriteString(data); err != nil {
		f.Close()
		return fmt.Errorf("setupcode: write %s: %w", tmp, err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return fmt.Errorf("setupcode: sync %s: %w", tmp, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("setupcode: close %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("setupcode: rename to %s: %w", path, err)
	}
	return nil
}
