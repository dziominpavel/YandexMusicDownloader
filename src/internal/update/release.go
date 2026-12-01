package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// ErrNotStable means the endpoint returned a draft or a prerelease.
var ErrNotStable = errors.New("релиз не стабильный")

// ErrNoArchive means the win-x64 zip or its download URL is missing.
var ErrNoArchive = errors.New("в релизе нет архива")

// LatestReleaseURL is the public GitHub endpoint for the newest stable release.
const LatestReleaseURL = "https://api.github.com/repos/dziominpavel/YandexMusicDownloader/releases/latest"

// maxReleaseBytes caps the release JSON: the real document is tens of KB, so a
// proxy page or a hostile body is not buffered whole.
const maxReleaseBytes = 1 << 20

// Release is a GitHub release the app may offer.
type Release struct {
	Version Version
	Notes   string
	ZipURL  string
	// Digest is the lowercase sha256 hex of the archive.
	Digest string
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
}

type githubRelease struct {
	TagName    string        `json:"tag_name"`
	Draft      bool          `json:"draft"`
	Prerelease bool          `json:"prerelease"`
	Body       string        `json:"body"`
	Assets     []githubAsset `json:"assets"`
}

// FetchLatest GETs endpoint and returns the win-x64 archive of that release.
func FetchLatest(ctx context.Context, client *http.Client, endpoint string) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Release{}, fmt.Errorf("не удалось проверить версию: %w", err)
	}
	req.Header.Set("User-Agent", "YandexMusicDownloader")
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := client.Do(req)
	if err != nil {
		return Release{}, fmt.Errorf("не удалось проверить версию: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("не удалось проверить версию: %s", resp.Status)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxReleaseBytes))
	if err != nil {
		return Release{}, fmt.Errorf("не удалось проверить версию: %w", err)
	}
	var doc githubRelease
	if err := json.Unmarshal(raw, &doc); err != nil {
		return Release{}, fmt.Errorf("не удалось проверить версию: %w", err)
	}
	if doc.Draft || doc.Prerelease {
		return Release{}, ErrNotStable
	}
	ver, err := Parse(doc.TagName)
	if err != nil {
		return Release{}, err
	}
	name := fmt.Sprintf("YandexMusicDownloader-%s-win-x64.zip", ver)
	for _, asset := range doc.Assets {
		if asset.Name != name || asset.BrowserDownloadURL == "" {
			continue
		}
		digest, err := ParseDigest(asset.Digest)
		if err != nil {
			return Release{}, err
		}
		return Release{Version: ver, Notes: doc.Body, ZipURL: asset.BrowserDownloadURL, Digest: digest}, nil
	}
	return Release{}, ErrNoArchive
}
