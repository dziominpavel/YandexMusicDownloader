package update

import (
	"os"
	"path/filepath"
	"testing"
)

type swapInstall struct {
	root    string
	install string
}

func newSwapInstall(t *testing.T) swapInstall {
	t.Helper()
	root := t.TempDir()
	install := filepath.Join(root, "install")
	if err := os.MkdirAll(install, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		AppExeName:    "old-app",
		FFmpegExeName: "old-ffmpeg",
		".env":        "YANDEX_TOKEN=t",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(install, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return swapInstall{root: root, install: install}
}

// badSwapCall builds an invocation that fails before the first rename: the
// payload files are missing from the list.
func badSwapCall(t *testing.T, install, payload string) []string {
	t.Helper()
	if err := os.MkdirAll(payload, 0o755); err != nil {
		t.Fatal(err)
	}
	appSrc := filepath.Join(payload, AppExeName)
	if err := os.WriteFile(appSrc, []byte("new-app"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The ffmpeg path is missing from the arguments on purpose.
	return []string{"app.exe", SwapModeFlag, install, appSrc}
}

func TestSwapModeLogsFailure(t *testing.T) {
	f := newSwapInstall(t)
	payload := filepath.Join(f.root, "payload")

	handled, err := RunSwapMode(badSwapCall(t, f.install, payload), func(string) error { return nil })
	if !handled || err == nil {
		t.Fatalf("handled=%v err=%v, want handled error", handled, err)
	}

	// The updater runs from %TEMP%, so it leaves the reason in the marker; the
	// application writes the line into its own log when it reads it.
	reason, markerErr := ReadFailure(f.install)
	if markerErr != nil {
		t.Fatal(markerErr)
	}
	if reason == "" {
		t.Fatal("failure marker must be written")
	}
	if _, statErr := os.Stat(filepath.Join(f.install, "app.log")); !os.IsNotExist(statErr) {
		t.Fatal("the updater must not write the application log")
	}
	if readText(t, filepath.Join(f.install, AppExeName)) != "old-app" {
		t.Fatal("install dir must stay untouched")
	}
}

func TestSwapModeRelaunchesOldBuild(t *testing.T) {
	f := newSwapInstall(t)
	payload := filepath.Join(f.root, "payload")

	var launched []string
	handled, err := RunSwapMode(badSwapCall(t, f.install, payload), func(exe string) error {
		launched = append(launched, exe)
		return nil
	})
	if !handled || err == nil {
		t.Fatalf("handled=%v err=%v, want handled error", handled, err)
	}
	if len(launched) != 1 || launched[0] != filepath.Join(f.install, AppExeName) {
		t.Fatalf("launched %#v, want the installed app.exe", launched)
	}
}
