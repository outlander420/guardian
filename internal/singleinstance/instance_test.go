package singleinstance

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAcquireRejectsSecondInstance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "guardian", "guardian.lock")
	first, err := Acquire(path)
	if err != nil {
		t.Fatalf("first Acquire: %v", err)
	}
	defer first.Release()

	second, err := Acquire(path)
	if !errors.Is(err, ErrAlreadyRunning) {
		if second != nil {
			_ = second.Release()
		}
		t.Fatalf("second Acquire error = %v, want ErrAlreadyRunning", err)
	}
	if second != nil {
		t.Fatal("second Acquire returned a lock while another instance holds it")
	}

	if err := first.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	third, err := Acquire(path)
	if err != nil {
		t.Fatalf("Acquire after Release: %v", err)
	}
	if err := third.Release(); err != nil {
		t.Fatalf("third Release: %v", err)
	}
}

func TestReleaseIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "guardian.lock")
	lock, err := Acquire(path)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("first Release: %v", err)
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("second Release: %v", err)
	}
	var nilLock *Lock
	if err := nilLock.Release(); err != nil {
		t.Fatalf("nil Release: %v", err)
	}
}

func TestAcquireEmptyPath(t *testing.T) {
	if _, err := Acquire(""); err == nil {
		t.Fatal("Acquire(\"\") succeeded, want an error")
	}
}

func TestAcquireReportsBadFolder(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "not-a-folder")
	if err := os.WriteFile(parent, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(parent, "guardian.lock")
	if _, err := Acquire(path); err == nil {
		t.Fatal("Acquire under a regular file succeeded, want an error")
	}
}

func TestLockFileAndFolderPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix file permission bits do not apply on Windows")
	}
	dir := filepath.Join(t.TempDir(), "guardian")
	path := filepath.Join(dir, "guardian.lock")
	lock, err := Acquire(path)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}

	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0o700 {
		t.Errorf("lock folder mode = %o, want 700", perm)
	}
	fileInfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fileInfo.Mode().Perm(); perm != 0o600 {
		t.Errorf("lock file mode = %o, want 600", perm)
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("lock file should stay in place after Release: %v", err)
	}
}

func TestDefaultPathIsPerUserConfig(t *testing.T) {
	path, err := DefaultPath()
	if err != nil {
		t.Skipf("user config dir unavailable: %v", err)
	}
	if filepath.Base(path) != "guardian.lock" {
		t.Errorf("DefaultPath() = %q, want base guardian.lock", path)
	}
	if filepath.Base(filepath.Dir(path)) != "guardian" {
		t.Errorf("DefaultPath() = %q, want parent folder guardian", path)
	}
	if !filepath.IsAbs(path) {
		t.Errorf("DefaultPath() = %q, want an absolute path", path)
	}
}

func TestEndpointURLCarriesTokenInFragment(t *testing.T) {
	dir := t.TempDir()
	lockPath := filepath.Join(dir, "guardian.lock")
	if err := WriteEndpoint(lockPath, "http://127.0.0.1:8787", "deadbeef"); err != nil {
		t.Fatal(err)
	}
	got := EndpointURL(lockPath)
	parsed, err := url.Parse(got)
	if err != nil || parsed.Fragment != "token=deadbeef" || parsed.RawQuery != "" {
		t.Fatalf("token must be in fragment only: %q (err=%v)", got, err)
	}
}
