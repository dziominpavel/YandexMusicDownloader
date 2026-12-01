package update

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeSwapTree(t *testing.T, install, stage string, stageFiles map[string]string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(install, "downloads"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"app.exe":                               "old-app",
		"ffmpeg.exe":                            "old-ffmpeg",
		".env":                                  "TOKEN=secret",
		"app.log":                               "log-line",
		"flac-quality.json":                     "{\"ok\":true}",
		filepath.Join("downloads", "song.flac"): "audio",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(install, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(stage, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range stageFiles {
		if err := os.WriteFile(filepath.Join(stage, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func assertUserFiles(t *testing.T, install string) {
	t.Helper()
	checks := map[string]string{
		".env":                                  "TOKEN=secret",
		"app.log":                               "log-line",
		"flac-quality.json":                     "{\"ok\":true}",
		filepath.Join("downloads", "song.flac"): "audio",
	}
	for name, want := range checks {
		if readText(t, filepath.Join(install, name)) != want {
			t.Fatalf("%s changed", name)
		}
	}
}

func assertNoBak(t *testing.T, install string) {
	t.Helper()
	for _, name := range []string{"app.exe.bak", "ffmpeg.exe.bak"} {
		if _, err := os.Stat(filepath.Join(install, name)); !os.IsNotExist(err) {
			t.Fatalf("%s still present (%v)", name, err)
		}
	}
}

func TestSwap(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		root := t.TempDir()
		install := filepath.Join(root, "install")
		stage := filepath.Join(root, "stage")
		writeSwapTree(t, install, stage, map[string]string{
			"app.exe":    "new-app",
			"ffmpeg.exe": "new-ffmpeg",
		})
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
		if _, err := os.Stat(stage); !os.IsNotExist(err) {
			t.Fatal("stage dir still exists")
		}
	})

	t.Run("second file", func(t *testing.T) {
		root := t.TempDir()
		install := filepath.Join(root, "install")
		stage := filepath.Join(root, "stage")
		writeSwapTree(t, install, stage, map[string]string{
			"app.exe": "new-app",
		})
		var launched []string
		err := Swap(install, stage, func(exe string) error {
			launched = append(launched, readText(t, exe))
			return nil
		})
		if err == nil {
			t.Fatal("expected error")
		}
		if len(launched) != 1 || launched[0] != "old-app" {
			t.Fatalf("launched %#v, want old-app", launched)
		}
		if readText(t, filepath.Join(install, "app.exe")) != "old-app" {
			t.Fatal("app.exe not restored")
		}
		if readText(t, filepath.Join(install, "ffmpeg.exe")) != "old-ffmpeg" {
			t.Fatal("ffmpeg.exe not restored")
		}
		assertUserFiles(t, install)
		assertNoBak(t, install)
		if _, err := os.Stat(stage); !os.IsNotExist(err) {
			t.Fatal("stage dir still exists")
		}
	})

	t.Run("launch failed", func(t *testing.T) {
		root := t.TempDir()
		install := filepath.Join(root, "install")
		stage := filepath.Join(root, "stage")
		writeSwapTree(t, install, stage, map[string]string{
			"app.exe":    "new-app",
			"ffmpeg.exe": "new-ffmpeg",
		})
		var launched []string
		err := Swap(install, stage, func(exe string) error {
			body := readText(t, exe)
			launched = append(launched, body)
			if body == "new-app" {
				return errors.New("start failed")
			}
			return nil
		})
		if err == nil {
			t.Fatal("expected error")
		}
		if len(launched) != 2 || launched[0] != "new-app" || launched[1] != "old-app" {
			t.Fatalf("launched %#v", launched)
		}
		if readText(t, filepath.Join(install, "app.exe")) != "old-app" ||
			readText(t, filepath.Join(install, "ffmpeg.exe")) != "old-ffmpeg" {
			t.Fatal("binaries not restored")
		}
		assertUserFiles(t, install)
		assertNoBak(t, install)
		if _, err := os.Stat(stage); !os.IsNotExist(err) {
			t.Fatal("stage dir still exists")
		}
	})
}
