package update

import (
	"os/exec"
	"path/filepath"
)

// Launch starts exe with its own directory as the working dir, so a build
// started from a temp copy still looks for its files next to itself.
func Launch(exe string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	return cmd.Start()
}
