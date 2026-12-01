package update

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchiveStreamsZip(t *testing.T) {
	root := t.TempDir()
	srcZip := filepath.Join(root, "src.zip")
	writeArchive(t, srcZip, map[string]string{
		"YandexMusicDownloader/app.exe":    "new-app",
		"YandexMusicDownloader/ffmpeg.exe": "new-ffmpeg",
	})
	payload, err := os.ReadFile(srcZip)
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		if _, err := io.Copy(w, strings.NewReader(string(payload))); err != nil {
			t.Errorf("copy: %v", err)
		}
	}))
	t.Cleanup(srv.Close)

	dest := filepath.Join(root, "rel.zip")
	if _, err := DownloadZip(context.Background(), srv.Client(), srv.URL, dest); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("zip bytes differ: got %d want %d", len(got), len(payload))
	}

	appPath, ffmpegPath, err := ExtractBinaries(dest, filepath.Join(root, "bin"))
	if err != nil {
		t.Fatal(err)
	}
	if readText(t, appPath) != "new-app" || readText(t, ffmpegPath) != "new-ffmpeg" {
		t.Fatal("extracted bytes mismatch")
	}
}

func TestArchiveStreamHTTPError(t *testing.T) {
	root := t.TempDir()
	dest := filepath.Join(root, "rel.zip")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		io.WriteString(w, "nope")
	}))
	t.Cleanup(srv.Close)

	_, err := DownloadZip(context.Background(), srv.Client(), srv.URL, dest)
	if err == nil || !strings.Contains(err.Error(), "не удалось") {
		t.Fatalf("err = %v", err)
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatal("zip file left behind")
	}
}

func TestArchiveStreamNetworkError(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "rel.zip")
	client := &http.Client{Transport: roundTripErr{}}
	_, err := DownloadZip(context.Background(), client, "http://127.0.0.1:1/a.zip", dest)
	if err == nil || !strings.Contains(err.Error(), "не удалось") {
		t.Fatalf("err = %v", err)
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatal("zip file left behind")
	}
}
