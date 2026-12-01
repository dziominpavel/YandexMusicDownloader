package update

import (
	"fmt"
	"os"
	"path/filepath"
)

// ProbeWrite creates and removes a probe file in installDir.
// A read-only directory returns an error; the caller owns any cleanup.
func ProbeWrite(installDir string) error {
	probe := filepath.Join(installDir, ".yamdl-write-probe")
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("нет права на запись: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(probe)
		return fmt.Errorf("нет права на запись: %w", err)
	}
	if err := os.Remove(probe); err != nil {
		return fmt.Errorf("нет права на запись: %w", err)
	}
	return nil
}
