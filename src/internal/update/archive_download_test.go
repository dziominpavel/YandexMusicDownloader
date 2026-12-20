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
	if _, err := DownloadZip(context.Background(), srv.Client(), srv.URL, dest, nil); err != nil {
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

	_, err := DownloadZip(context.Background(), srv.Client(), srv.URL, dest, nil)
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
	_, err := DownloadZip(context.Background(), client, "http://127.0.0.1:1/a.zip", dest, nil)
	if err == nil || !strings.Contains(err.Error(), "не удалось") {
		t.Fatalf("err = %v", err)
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatal("zip file left behind")
	}
}

type progressCall struct{ done, total int64 }

func runDownloadProgress(t *testing.T, chunked bool) []progressCall {
	t.Helper()
	payload := []byte(strings.Repeat("0123456789abcdef", 64)) // 1024 bytes
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !chunked {
			w.Header().Set("Content-Length", "1024")
		}
		fl, _ := w.(http.Flusher)
		if fl != nil {
			fl.Flush() // after this the length can no longer be sniffed
		}
		for off := 0; off < len(payload); off += 100 {
			end := off + 100
			if end > len(payload) {
				end = len(payload)
			}
			if _, err := w.Write(payload[off:end]); err != nil {
				t.Errorf("write: %v", err)
			}
			if fl != nil {
				fl.Flush()
			}
		}
	}))
	t.Cleanup(srv.Close)

	var calls []progressCall
	dest := filepath.Join(t.TempDir(), "rel.zip")
	_, err := DownloadZip(context.Background(), srv.Client(), srv.URL, dest, func(done, total int64) {
		calls = append(calls, progressCall{done, total})
	})
	if err != nil {
		t.Fatal(err)
	}
	return calls
}

func TestDownloadProgressKnownTotal(t *testing.T) {
	calls := runDownloadProgress(t, false)
	if len(calls) == 0 {
		t.Fatal("no progress reported")
	}
	prev := int64(-1)
	for _, c := range calls {
		if c.total != 1024 {
			t.Fatalf("total = %d, want 1024", c.total)
		}
		if c.done <= prev {
			t.Fatalf("done not growing: %d after %d", c.done, prev)
		}
		prev = c.done
	}
	if prev != 1024 {
		t.Fatalf("final done = %d, want 1024", prev)
	}
}

func TestDownloadProgressUnknownTotal(t *testing.T) {
	calls := runDownloadProgress(t, true)
	if len(calls) == 0 {
		t.Fatal("no progress reported")
	}
	for _, c := range calls {
		if c.total != -1 {
			t.Fatalf("total = %d, want -1 for chunked response", c.total)
		}
	}
	if last := calls[len(calls)-1]; last.done != 1024 {
		t.Fatalf("final done = %d, want 1024", last.done)
	}
}
