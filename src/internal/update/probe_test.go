package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupProbeDirs(t *testing.T) (install, temp string) {
	t.Helper()
	root := t.TempDir()
	install = filepath.Join(root, "install")
	temp = filepath.Join(root, "temp")
	if err := os.MkdirAll(install, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(temp, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"app.exe":    "old-app",
		"ffmpeg.exe": "old-ffmpeg",
		".env":       "TOKEN=secret",
	} {
		if err := os.WriteFile(filepath.Join(install, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(temp, "payload.bin"), []byte("zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	return install, temp
}

func assertInstallUntouched(t *testing.T, install string) {
	t.Helper()
	if readText(t, filepath.Join(install, "app.exe")) != "old-app" ||
		readText(t, filepath.Join(install, "ffmpeg.exe")) != "old-ffmpeg" ||
		readText(t, filepath.Join(install, ".env")) != "TOKEN=secret" {
		t.Fatal("install files changed")
	}
}

func TestProbeWrite(t *testing.T) {
	t.Run("writable", func(t *testing.T) {
		install, temp := setupProbeDirs(t)
		if err := ProbeWrite(install); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(install)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 3 {
			t.Fatalf("install has %d entries, want 3", len(entries))
		}
		assertInstallUntouched(t, install)
		if _, err := os.Stat(filepath.Join(temp, "payload.bin")); err != nil {
			t.Fatal("temp dir was removed")
		}
	})

	t.Run("not writable", func(t *testing.T) {
		install, temp := setupProbeDirs(t)
		// Каталог на месте пробного файла: создать файл нельзя, как и без права на запись.
		if err := os.Mkdir(filepath.Join(install, ".yamdl-write-probe"), 0o755); err != nil {
			t.Fatal(err)
		}
		err := ProbeWrite(install)
		if err == nil || !strings.Contains(err.Error(), "нет права") {
			t.Fatalf("err = %v", err)
		}
		// The probe owns only its own file; the caller's temp dir stays.
		if _, statErr := os.Stat(filepath.Join(temp, "payload.bin")); statErr != nil {
			t.Fatal("temp dir was removed")
		}
		assertInstallUntouched(t, install)
	})
}
