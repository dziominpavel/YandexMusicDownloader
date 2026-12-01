package update

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// FailureMarker carries the reason of a failed update to the next launch.
// The updater runs without a window, so the marker is how the app learns
// that the swap did not happen.
const FailureMarker = ".update-failed"

// maxFailureBytes caps the marker read: the file sits in a user-writable
// directory, so a tampered file must not be buffered whole at startup.
const maxFailureBytes = 4 << 10

// WriteFailure stores the reason of a failed update next to the application.
// The write is atomic (temp then rename), like every other file the project
// publishes: a crash mid-write must not leave half a sentence to report.
func WriteFailure(installDir, reason string) error {
	path := filepath.Join(installDir, FailureMarker)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.TrimSpace(reason)), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// ReadFailure returns the stored reason without touching the marker; RemoveFailure
// deletes it once the reason has been shown. An absent marker is empty, not an error.
func ReadFailure(installDir string) (string, error) {
	f, err := os.Open(filepath.Join(installDir, FailureMarker))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxFailureBytes))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}

// RemoveFailure deletes the marker after its reason has been shown, so one
// failure is reported once. A missing marker is not an error.
func RemoveFailure(installDir string) error {
	err := os.Remove(filepath.Join(installDir, FailureMarker))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
