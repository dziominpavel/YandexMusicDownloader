package update

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// lockNoDelete holds path open without FILE_SHARE_DELETE so Rename fails
// until the handle is closed — the same sharing violation a running exe causes.
func lockNoDelete(t *testing.T, path string) *os.File {
	t.Helper()
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(
		p,
		syscall.GENERIC_READ,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil,
		syscall.OPEN_EXISTING,
		syscall.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	return os.NewFile(uintptr(h), path)
}

func TestSwapWait(t *testing.T) {
	root := t.TempDir()
	install := filepath.Join(root, "install")
	stage := filepath.Join(root, "stage")
	writeSwapTree(t, install, stage, map[string]string{
		"app.exe":    "new-app",
		"ffmpeg.exe": "new-ffmpeg",
	})
	held := lockNoDelete(t, filepath.Join(install, "app.exe"))
	go func() {
		time.Sleep(200 * time.Millisecond)
		held.Close()
	}()

	var launched []string
	err := Swap(install, stage, func(exe string) error {
		if exe != filepath.Join(install, "app.exe") {
			t.Fatalf("start path %s", exe)
		}
		launched = append(launched, readText(t, exe))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(launched) != 1 || launched[0] != "new-app" {
		t.Fatalf("launched %#v", launched)
	}
	if readText(t, filepath.Join(install, "app.exe")) != "new-app" {
		t.Fatal("app.exe not replaced")
	}
	if readText(t, filepath.Join(install, "ffmpeg.exe")) != "new-ffmpeg" {
		t.Fatal("ffmpeg.exe not replaced")
	}
	assertUserFiles(t, install)
	assertNoBak(t, install)
	if _, statErr := os.Stat(stage); !os.IsNotExist(statErr) {
		t.Fatal("stage dir still exists")
	}
}
