package update

import (
	"path/filepath"
	"testing"
	"time"
)

// TestSwapWaitShortLock pins the rename budget: a file held longer than the
// old two-second limit still has to be waited out, otherwise a running
// antivirus scanner rolls the update back for no reason.
func TestSwapWaitShortLock(t *testing.T) {
	root := t.TempDir()
	install := filepath.Join(root, "install")
	stage := filepath.Join(root, "stage")
	writeSwapTree(t, install, stage, map[string]string{
		AppExeName:    "new-app",
		FFmpegExeName: "new-ffmpeg",
	})

	held := lockNoDelete(t, filepath.Join(install, AppExeName))
	released := make(chan struct{})
	go func() {
		time.Sleep(3 * time.Second)
		held.Close()
		close(released)
	}()
	t.Cleanup(func() { <-released })

	var launched []string
	err := Swap(install, stage, func(exe string) error {
		launched = append(launched, readText(t, exe))
		return nil
	})
	if err != nil {
		t.Fatalf("swap must wait out a short lock: %v", err)
	}
	if readText(t, filepath.Join(install, AppExeName)) != "new-app" ||
		readText(t, filepath.Join(install, FFmpegExeName)) != "new-ffmpeg" {
		t.Fatal("binaries not replaced")
	}
	if len(launched) != 1 || launched[0] != "new-app" {
		t.Fatalf("launched %#v, want new-app", launched)
	}
	assertUserFiles(t, install)
	assertNoBak(t, install)
}
