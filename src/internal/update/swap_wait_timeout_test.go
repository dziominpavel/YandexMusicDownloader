package update

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSwapWaitTimeout(t *testing.T) {
	prevPause, prevLimit := swapRetryPause, swapRetryLimit
	swapRetryPause = 5 * time.Millisecond
	swapRetryLimit = 50 * time.Millisecond
	t.Cleanup(func() {
		swapRetryPause = prevPause
		swapRetryLimit = prevLimit
	})

	t.Run("app.exe stays busy", func(t *testing.T) {
		root := t.TempDir()
		install := filepath.Join(root, "install")
		stage := filepath.Join(root, "stage")
		writeSwapTree(t, install, stage, map[string]string{
			"app.exe":    "new-app",
			"ffmpeg.exe": "new-ffmpeg",
		})
		held := lockNoDelete(t, filepath.Join(install, "app.exe"))
		defer held.Close()

		var launched []string
		start := time.Now()
		err := Swap(install, stage, func(exe string) error {
			launched = append(launched, readText(t, exe))
			return nil
		})
		waited := time.Since(start)
		if err == nil {
			t.Fatal("expected error")
		}
		if swapRetryLimit > waited {
			t.Fatalf("waited %s, want at least %s", waited, swapRetryLimit)
		}
		if len(launched) != 1 || launched[0] != "old-app" {
			t.Fatalf("launched %#v, want old-app", launched)
		}
		if readText(t, filepath.Join(install, "app.exe")) != "old-app" ||
			readText(t, filepath.Join(install, "ffmpeg.exe")) != "old-ffmpeg" {
			t.Fatal("binaries changed")
		}
		assertUserFiles(t, install)
		assertNoBak(t, install)
		if _, statErr := os.Stat(stage); !os.IsNotExist(statErr) {
			t.Fatal("stage dir still exists")
		}
	})

	t.Run("ffmpeg.exe stays busy", func(t *testing.T) {
		root := t.TempDir()
		install := filepath.Join(root, "install")
		stage := filepath.Join(root, "stage")
		writeSwapTree(t, install, stage, map[string]string{
			"app.exe":    "new-app",
			"ffmpeg.exe": "new-ffmpeg",
		})
		held := lockNoDelete(t, filepath.Join(install, "ffmpeg.exe"))
		defer held.Close()

		var launched []string
		start := time.Now()
		err := Swap(install, stage, func(exe string) error {
			launched = append(launched, readText(t, exe))
			return nil
		})
		waited := time.Since(start)
		if err == nil {
			t.Fatal("expected error")
		}
		if swapRetryLimit > waited {
			t.Fatalf("waited %s, want at least %s", waited, swapRetryLimit)
		}
		if len(launched) != 1 || launched[0] != "old-app" {
			t.Fatalf("launched %#v, want old-app", launched)
		}
		if readText(t, filepath.Join(install, "app.exe")) != "old-app" ||
			readText(t, filepath.Join(install, "ffmpeg.exe")) != "old-ffmpeg" {
			t.Fatal("binaries not restored")
		}
		assertUserFiles(t, install)
		assertNoBak(t, install)
		if _, statErr := os.Stat(stage); !os.IsNotExist(statErr) {
			t.Fatal("stage dir still exists")
		}
	})
}
