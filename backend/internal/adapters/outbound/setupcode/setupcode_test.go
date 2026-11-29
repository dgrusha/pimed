package setupcode

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

var codeRE = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}$`)

func TestLoadGeneratesAndReuses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup-code")
	s, err := Load(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	code := s.Code()
	if !codeRE.MatchString(code) {
		t.Fatalf("code %q has the wrong format", code)
	}
	data, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(data)) != code {
		t.Fatalf("file = %q, %v", data, err)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %v", fi.Mode().Perm())
		}
	}

	// A restart keeps the code while setup is open.
	again, err := Load(path, nil)
	if err != nil || again.Code() != code {
		t.Fatalf("reloaded code = %q, %v; want %q", again.Code(), err, code)
	}
	if other, _ := Load(filepath.Join(t.TempDir(), "setup-code"), nil); other.Code() == code {
		t.Fatal("two stores generated the same code")
	}
	if leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".setup-code-*")); len(leftovers) != 0 {
		t.Fatalf("temp files left behind: %v", leftovers)
	}
}

func TestLoadReplacesInvalidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup-code")
	if err := os.WriteFile(path, []byte("weak\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path, nil)
	if err != nil || !codeRE.MatchString(s.Code()) {
		t.Fatalf("Load = %q, %v", s.Code(), err)
	}
	if s.Verify("weak") {
		t.Fatal("invalid file content accepted as code")
	}
}

func TestVerifyAndClear(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup-code")
	if err := os.WriteFile(path, []byte(" abcd-efgh-jkmn \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path, nil)
	if err != nil || s.Code() != "ABCD-EFGH-JKMN" {
		t.Fatalf("Load = %q, %v", s.Code(), err)
	}
	if fi, _ := os.Stat(path); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("existing file mode = %v", fi.Mode().Perm())
	}
	for in, want := range map[string]bool{
		"ABCD-EFGH-JKMN":   true,
		"abcdefghjkmn":     true,
		" abcd efgh jkmn ": true,
		"ABCD-EFGH-JKMP":   false,
		"ABCD-EFGH":        false,
		"":                 false,
	} {
		if got := s.Verify(in); got != want {
			t.Errorf("Verify(%q) = %v, want %v", in, got, want)
		}
	}

	s.Clear()
	if s.Verify("ABCD-EFGH-JKMN") || s.Code() != "" {
		t.Fatal("code still valid after Clear")
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("file not deleted: %v", err)
	}
	s.Clear() // idempotent
}

func TestClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup-code")
	if err := os.WriteFile(path, []byte("ABCD-EFGH-JKMN\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Closed(path, nil)
	if s.Verify("ABCD-EFGH-JKMN") || s.Code() != "" {
		t.Fatal("closed store accepted a code")
	}
	s.Clear()
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("leftover file not deleted: %v", err)
	}
}
