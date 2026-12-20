package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

const testDigestHex = "7f2d12642932db964147a40ca25398fe1f5ad9fb9f796db2f3c20c7ab676da2f"

func releaseServer(t *testing.T, digest string) *httptest.Server {
	t.Helper()
	body := fmt.Sprintf(`{
		"tag_name":"v1.2.0","draft":false,"prerelease":false,"body":"notes",
		"assets":[{
			"name":"YandexMusicDownloader-1.2.0-win-x64.zip",
			"digest":%q,
			"browser_download_url":"https://example.test/rel.zip"
		}]
	}`, digest)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestReleaseDigest(t *testing.T) {
	srv := releaseServer(t, "sha256:"+testDigestHex)

	rel, err := FetchLatest(context.Background(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if rel.Digest != testDigestHex {
		t.Fatalf("digest = %q, want %q", rel.Digest, testDigestHex)
	}
}

func TestReleaseDigestMissing(t *testing.T) {
	srv := releaseServer(t, "")

	_, err := FetchLatest(context.Background(), srv.Client(), srv.URL)
	if !errors.Is(err, ErrNoDigest) {
		t.Fatalf("err = %v, want ErrNoDigest", err)
	}
}

func TestReleaseDigestForeignAlgorithm(t *testing.T) {
	srv := releaseServer(t, "md5:abc")

	_, err := FetchLatest(context.Background(), srv.Client(), srv.URL)
	if !errors.Is(err, ErrNoDigest) {
		t.Fatalf("err = %v, want ErrNoDigest", err)
	}
}

func TestDownloadDigest(t *testing.T) {
	body := []byte("release archive bytes")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)

	dest := filepath.Join(t.TempDir(), "release.zip")
	got, err := DownloadZip(context.Background(), srv.Client(), srv.URL, dest, nil)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	if got != hex.EncodeToString(sum[:]) {
		t.Fatalf("digest = %q, want %s", got, hex.EncodeToString(sum[:]))
	}
	if raw, err := os.ReadFile(dest); err != nil || string(raw) != string(body) {
		t.Fatalf("archive not written: %v", err)
	}
}
