package update

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCleanWork(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, WorkDirPrefix+"1")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	for name := range map[string]bool{"release.zip": true, AppExeName: true} {
		if err := os.WriteFile(filepath.Join(work, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	CleanWork(work)

	if _, err := os.Stat(filepath.Join(work, "release.zip")); !os.IsNotExist(err) {
		t.Fatal("archive must be removed")
	}
	if _, err := os.Stat(filepath.Join(work, AppExeName)); err != nil {
		t.Fatal("the running image must stay")
	}
}

func TestCleanWorkLeavesForeignDirs(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "workspace")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "release.zip"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	CleanWork(dir)

	if _, err := os.Stat(filepath.Join(dir, "release.zip")); err != nil {
		t.Fatal("a dir this package did not create must not be touched")
	}
}

func TestSweepTemp(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, WorkDirPrefix+"old")
	fresh := filepath.Join(root, WorkDirPrefix+"fresh")
	other := filepath.Join(root, "keep-me")
	for _, dir := range []string{old, fresh, other} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	stamp := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(old, stamp, stamp); err != nil {
		t.Fatal(err)
	}

	SweepTemp(root, time.Hour)

	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("stale work dir must be removed")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatal("a fresh work dir belongs to a running update and must stay")
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("a foreign dir must stay")
	}
}
