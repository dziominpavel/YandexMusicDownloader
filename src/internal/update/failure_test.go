package update

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFailureMarker(t *testing.T) {
	dir := t.TempDir()

	reason, err := ReadFailure(dir)
	if err != nil {
		t.Fatalf("absent marker: %v", err)
	}
	if reason != "" {
		t.Fatalf("absent marker reason = %q, want empty", reason)
	}

	if err := WriteFailure(dir, "  нет права на запись  "); err != nil {
		t.Fatal(err)
	}
	reason, err = ReadFailure(dir)
	if err != nil {
		t.Fatal(err)
	}
	if reason != "нет права на запись" {
		t.Fatalf("reason = %q", reason)
	}
	if _, err := os.Stat(filepath.Join(dir, FailureMarker)); err != nil {
		t.Fatal("reading must keep the marker until it is removed")
	}

	if err := RemoveFailure(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, FailureMarker)); !os.IsNotExist(err) {
		t.Fatal("marker must be gone after removal")
	}
}

func TestRemoveFailureTwice(t *testing.T) {
	dir := t.TempDir()
	if err := RemoveFailure(dir); err != nil {
		t.Fatalf("missing marker must not be an error: %v", err)
	}
	reason, err := ReadFailure(dir)
	if err != nil {
		t.Fatal(err)
	}
	if reason != "" {
		t.Fatalf("read after removal = %q, want empty", reason)
	}
}
