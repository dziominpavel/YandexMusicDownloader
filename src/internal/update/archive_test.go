package update

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func writeArchive(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestArchiveExtractsBinaries(t *testing.T) {
	root := t.TempDir()
	install := filepath.Join(root, "install")
	stage := filepath.Join(root, "stage")
	if err := os.MkdirAll(install, 0o755); err != nil {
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
	zipPath := filepath.Join(root, "rel.zip")
	writeArchive(t, zipPath, map[string]string{
		"YandexMusicDownloader/app.exe":    "new-app",
		"YandexMusicDownloader/ffmpeg.exe": "new-ffmpeg",
	})

	appPath, ffmpegPath, err := ExtractBinaries(zipPath, stage)
	if err != nil {
		t.Fatal(err)
	}
	if appPath != filepath.Join(stage, "app.exe") || readText(t, appPath) != "new-app" {
		t.Fatalf("app = %s %q", appPath, readText(t, appPath))
	}
	if ffmpegPath != filepath.Join(stage, "ffmpeg.exe") || readText(t, ffmpegPath) != "new-ffmpeg" {
		t.Fatalf("ffmpeg = %s %q", ffmpegPath, readText(t, ffmpegPath))
	}
	entries, err := os.ReadDir(stage)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("stage has %d entries, want 2", len(entries))
	}
	if readText(t, filepath.Join(install, "app.exe")) != "old-app" {
		t.Fatal("install app.exe changed")
	}
	if readText(t, filepath.Join(install, "ffmpeg.exe")) != "old-ffmpeg" {
		t.Fatal("install ffmpeg.exe changed")
	}
	if readText(t, filepath.Join(install, ".env")) != "TOKEN=secret" {
		t.Fatal("install .env changed")
	}
}

func TestArchiveRejectsForeignPath(t *testing.T) {
	cases := []string{
		`YandexMusicDownloader/../../evil.exe`,
		`../evil.exe`,
		`other/app.exe`,
		`/tmp/app.exe`,
		`YandexMusicDownloader/../app.exe`,
	}
	for _, bad := range cases {
		t.Run(bad, func(t *testing.T) {
			root := t.TempDir()
			install := filepath.Join(root, "install")
			stage := filepath.Join(root, "stage")
			if err := os.MkdirAll(install, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(install, "app.exe"), []byte("old-app"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(install, "ffmpeg.exe"), []byte("old-ffmpeg"), 0o644); err != nil {
				t.Fatal(err)
			}
			zipPath := filepath.Join(root, "rel.zip")
			writeArchive(t, zipPath, map[string]string{
				"YandexMusicDownloader/app.exe":    "new-app",
				"YandexMusicDownloader/ffmpeg.exe": "new-ffmpeg",
				bad:                                "evil",
			})

			if _, _, err := ExtractBinaries(zipPath, stage); err == nil {
				t.Fatal("expected reject")
			}
			if _, err := os.Stat(filepath.Join(stage, "app.exe")); !os.IsNotExist(err) {
				t.Fatal("stage app.exe was written")
			}
			if _, err := os.Stat(filepath.Join(stage, "ffmpeg.exe")); !os.IsNotExist(err) {
				t.Fatal("stage ffmpeg.exe was written")
			}
			if readText(t, filepath.Join(install, "app.exe")) != "old-app" {
				t.Fatal("install app.exe changed")
			}
			if readText(t, filepath.Join(install, "ffmpeg.exe")) != "old-ffmpeg" {
				t.Fatal("install ffmpeg.exe changed")
			}
		})
	}
}

func TestArchiveMissingFile(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
	}{
		{name: "no app", files: map[string]string{"YandexMusicDownloader/ffmpeg.exe": "new-ffmpeg"}},
		{name: "no ffmpeg", files: map[string]string{"YandexMusicDownloader/app.exe": "new-app"}},
		{name: "empty", files: map[string]string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			install := filepath.Join(root, "install")
			stage := filepath.Join(root, "stage")
			if err := os.MkdirAll(install, 0o755); err != nil {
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
			zipPath := filepath.Join(root, "rel.zip")
			writeArchive(t, zipPath, tc.files)

			if _, _, err := ExtractBinaries(zipPath, stage); err == nil {
				t.Fatal("expected error")
			}
			if _, err := os.Stat(filepath.Join(stage, "app.exe")); !os.IsNotExist(err) {
				t.Fatal("stage app.exe was written")
			}
			if _, err := os.Stat(filepath.Join(stage, "ffmpeg.exe")); !os.IsNotExist(err) {
				t.Fatal("stage ffmpeg.exe was written")
			}
			if readText(t, filepath.Join(install, "app.exe")) != "old-app" {
				t.Fatal("install app.exe changed")
			}
			if readText(t, filepath.Join(install, "ffmpeg.exe")) != "old-ffmpeg" {
				t.Fatal("install ffmpeg.exe changed")
			}
			if readText(t, filepath.Join(install, ".env")) != "TOKEN=secret" {
				t.Fatal("install .env changed")
			}
		})
	}
}
