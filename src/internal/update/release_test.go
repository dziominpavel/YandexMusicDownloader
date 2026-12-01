package update

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReleaseFetch(t *testing.T) {
	const zipURL = "https://example.test/files/YandexMusicDownloader-1.2.0-win-x64.zip"
	const apiAsset = "https://api.github.com/repos/dziominpavel/YandexMusicDownloader/releases/assets/1"
	const notes = "**Добавлено** <b>пункт</b>"
	body := fmt.Sprintf(`{
		"tag_name": "v1.2.0",
		"draft": false,
		"prerelease": false,
		"body": %q,
		"assets": [
			{
				"name": "other.zip",
				"url": "https://api.github.com/repos/dziominpavel/YandexMusicDownloader/releases/assets/9",
				"browser_download_url": "https://example.test/other.zip"
			},
			{
				"name": "YandexMusicDownloader-1.2.0-win-x64.zip",
				"url": %q,
				"digest": "sha256:7f2d12642932db964147a40ca25398fe1f5ad9fb9f796db2f3c20c7ab676da2f",
				"browser_download_url": %q
			}
		]
	}`, notes, apiAsset, zipURL)

	var method, ua, accept, auth, host string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		ua = r.Header.Get("User-Agent")
		accept = r.Header.Get("Accept")
		auth = r.Header.Get("Authorization")
		host = r.Host
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, body)
	}))
	defer srv.Close()

	rel, err := FetchLatest(context.Background(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if rel.Version != (Version{Major: 1, Minor: 2, Patch: 0}) {
		t.Fatalf("version = %+v", rel.Version)
	}
	if rel.Notes != notes {
		t.Fatalf("notes = %q", rel.Notes)
	}
	if rel.ZipURL != zipURL {
		t.Fatalf("zip = %q", rel.ZipURL)
	}
	if method != http.MethodGet {
		t.Fatalf("method = %s", method)
	}
	if ua == "" {
		t.Fatal("empty User-Agent")
	}
	if accept != "application/vnd.github+json" {
		t.Fatalf("Accept = %q", accept)
	}
	if auth != "" {
		t.Fatalf("Authorization = %q", auth)
	}
	if host == "api.github.com" {
		t.Fatal("called api.github.com")
	}
}
