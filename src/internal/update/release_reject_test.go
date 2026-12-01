package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReleaseEndpoint(t *testing.T) {
	const want = "https://api.github.com/repos/dziominpavel/YandexMusicDownloader/releases/latest"
	if LatestReleaseURL != want {
		t.Fatalf("LatestReleaseURL = %q, want %q", LatestReleaseURL, want)
	}
}

func TestReleaseRejected(t *testing.T) {
	const zipURL = "https://example.test/files/app.zip"
	stable := fmt.Sprintf(`{
		"tag_name": "v1.2.0",
		"draft": false,
		"prerelease": false,
		"body": "notes",
		"assets": [{
			"name": "YandexMusicDownloader-1.2.0-win-x64.zip",
			"url": "https://api.github.com/repos/dziominpavel/YandexMusicDownloader/releases/assets/9",
			"browser_download_url": %q
		}]
	}`, zipURL)

	cases := []struct {
		name   string
		status int
		body   string
		want   error
		substr string
	}{
		{
			name:   "draft",
			status: http.StatusOK,
			body:   strings.Replace(stable, `"draft": false`, `"draft": true`, 1),
			want:   ErrNotStable,
		},
		{
			name:   "prerelease",
			status: http.StatusOK,
			body:   strings.Replace(stable, `"prerelease": false`, `"prerelease": true`, 1),
			want:   ErrNotStable,
		},
		{
			name:   "bad tag",
			status: http.StatusOK,
			body:   strings.Replace(stable, `"tag_name": "v1.2.0"`, `"tag_name": "1.2"`, 1),
			want:   ErrBadVersion,
		},
		{
			name:   "no archive",
			status: http.StatusOK,
			body:   strings.Replace(stable, "YandexMusicDownloader-1.2.0-win-x64.zip", "YandexMusicDownloader-v1.2.0-win-x64.zip", 1),
			want:   ErrNoArchive,
		},
		{
			name:   "empty download url",
			status: http.StatusOK,
			body:   strings.Replace(stable, zipURL, "", 1),
			want:   ErrNoArchive,
		},
		{
			name:   "http error",
			status: http.StatusServiceUnavailable,
			body:   stable,
			substr: "не удалось",
		},
		{
			name:   "bad json",
			status: http.StatusOK,
			body:   "{",
			substr: "не удалось",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer srv.Close()

			rel, err := FetchLatest(context.Background(), srv.Client(), srv.URL)
			if tc.want != nil {
				if !errors.Is(err, tc.want) {
					t.Fatalf("err = %v, want %v", err, tc.want)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.substr) {
				t.Fatalf("err = %v, want text %q", err, tc.substr)
			}
			if rel.ZipURL != "" {
				t.Fatalf("ZipURL = %q, want empty", rel.ZipURL)
			}
		})
	}

	client := &http.Client{Transport: roundTripErr{}}
	rel, err := FetchLatest(context.Background(), client, "http://127.0.0.1:1/latest")
	if err == nil || !strings.Contains(err.Error(), "не удалось") || rel.ZipURL != "" {
		t.Fatalf("network err = %v zip = %q", err, rel.ZipURL)
	}
}

type roundTripErr struct{}

func (roundTripErr) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("dial failed")
}
