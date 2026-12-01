package update

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSwapMode(t *testing.T) {
	t.Run("not swap mode", func(t *testing.T) {
		root := t.TempDir()
		install := filepath.Join(root, "install")
		stage := filepath.Join(root, "stage")
		writeSwapTree(t, install, stage, nil)

		var launched []string
		handled, err := RunSwapMode([]string{"app.exe"}, func(exe string) error {
			launched = append(launched, exe)
			return nil
		})
		if handled || err != nil {
			t.Fatalf("handled=%v err=%v", handled, err)
		}
		if len(launched) != 0 {
			t.Fatalf("launched %#v", launched)
		}
		if readText(t, filepath.Join(install, "app.exe")) != "old-app" ||
			readText(t, filepath.Join(install, "ffmpeg.exe")) != "old-ffmpeg" {
			t.Fatal("binaries changed")
		}
		assertUserFiles(t, install)
	})

	t.Run("fixed names", func(t *testing.T) {
		root := t.TempDir()
		install := filepath.Join(root, "install")
		stage := filepath.Join(root, "stage")
		writeSwapTree(t, install, stage, nil)

		payload := filepath.Join(root, "payload")
		if err := os.MkdirAll(payload, 0o755); err != nil {
			t.Fatal(err)
		}
		appSrc := filepath.Join(payload, AppExeName)
		ffmpegSrc := filepath.Join(payload, FFmpegExeName)
		if err := os.WriteFile(appSrc, []byte("new-app"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ffmpegSrc, []byte("new-ffmpeg"), 0o644); err != nil {
			t.Fatal(err)
		}
		decoy := filepath.Join(root, "elsewhere", "custom.exe")

		var launched []string
		handled, err := RunSwapMode([]string{
			filepath.Join(root, "updater.exe"),
			"--yamdl-swap",
			install,
			appSrc,
			ffmpegSrc,
			decoy,
		}, func(exe string) error {
			if exe != filepath.Join(install, "app.exe") {
				t.Fatalf("start path %s", exe)
			}
			launched = append(launched, readText(t, exe))
			return nil
		})
		if !handled {
			t.Fatal("not handled")
		}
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
		if _, statErr := os.Stat(decoy); !os.IsNotExist(statErr) {
			t.Fatal("destination was taken from args")
		}
		if _, statErr := os.Stat(payload); !os.IsNotExist(statErr) {
			t.Fatal("stage dir still exists")
		}
		assertUserFiles(t, install)
		assertNoBak(t, install)
	})
}
