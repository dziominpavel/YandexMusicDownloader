// Package downloader fetches audio from Yandex Music.
// v0.1: MP3 path here; lossless + fallback + events land in tasks 2.3-2.4.
package downloader

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const apiBase = "https://api.music.yandex.net"

// signSalt signs direct-link requests (part of the public API protocol).
const signSalt = "XGRlBW9FXlekgbPrRHuSiA"

// ErrAlreadyExists reports a skipped download: the file is already on disk.
var ErrAlreadyExists = errors.New("track file already exists")

// ErrNoDownloadOptions means the API returned no usable audio source.
var ErrNoDownloadOptions = errors.New("no download options available")

// ErrDestConflict means the upgrade destination already exists and belongs
// to another track.
var ErrDestConflict = errors.New("destination file belongs to another track")

// Track is the metadata subset needed for download and tagging.
type Track struct {
	ID         string
	Title      string
	Version    string
	Artists    []string
	Album      string
	AlbumID    string
	Year       string
	Genre      string
	TrackNum   int
	TrackTotal int
	DiscNum    int
	CoverURI   string
	Available  bool
	// DurationMs is the service track duration; 0 when the API omits it.
	DurationMs int64
	// Lyrics is the plain song text embedded into the tag.
	Lyrics string
	// LyricsLRC is the raw synchronized lyrics saved as .lrc.
	LyricsLRC string
	// lyricsLoaded marks that the lyrics request already ran for this
	// track (a fallback path must not ask twice).
	lyricsLoaded bool
}

// FullTitle is "Title Version" trimmed.
func (t Track) FullTitle() string {
	return strings.TrimSpace(strings.TrimSpace(t.Title) + " " + strings.TrimSpace(t.Version))
}

// Label is "Artist — Title" for logs.
func (t Track) Label() string {
	a := strings.TrimSpace(strings.Join(t.Artists, ", "))
	title := strings.TrimSpace(t.FullTitle())
	switch {
	case a != "" && title != "":
		return a + " — " + title
	case title != "":
		return title
	default:
		return strings.TrimSpace(t.ID)
	}
}

// userAgent identifies us like the other API clients do.
const userAgent = "Yandex-Music-API"

// TagFunc writes metadata into a downloaded temp file before publish.
// Wired by the tagger in task 3.1.
type TagFunc func(path string, track *Track) error

// Client talks to the Yandex Music API.
type Client struct {
	token string
	http  *http.Client
	// BaseURL overrides the API host (tests). Empty means apiBase.
	BaseURL string
	// accountMu caches account/status: the uid is needed by every
	// lossless request, and the Plus flag by the quality monitor.
	accountMu   sync.Mutex
	accountID   int64
	accountPlus bool
	accountSet  bool
	// probeFn, when set, replaces the network probe (tests).
	probeFn func(context.Context, string) (Probe, error)
	// Tag runs between download and publish; nil skips tagging.
	Tag TagFunc
	// ConvertM4A turns ALAC-in-M4A lossless into plain FLAC via the
	// ffmpeg.exe sidecar (see convert.go). No ffmpeg = M4A stays M4A.
	ConvertM4A bool
	// EmbedLyrics embeds song text into tags (EMBED_LYRICS, default true).
	EmbedLyrics bool
	// SaveLRC writes synchronized lyrics next to the audio file
	// (SAVE_LRC, default false).
	SaveLRC bool
	// Subdirs organizes files into subdirectories (SUBDIRS, default false).
	Subdirs bool
	// SubdirTemplate is the subdirectory template (SUBDIR_TEMPLATE).
	SubdirTemplate string
	// fetchTrack resolves metadata; override in tests to avoid network.
	fetchTrack func(string) (*Track, error)
	// fetchTrackCtx is the context-aware resolver used by the queue
	// (see DownloadTrackCtx). Tests override it the same way.
	fetchTrackCtx func(context.Context, string) (*Track, error)
	// downloadOne runs the per-track pipeline; override in tests.
	// Nil means DownloadTrack.
	downloadOne func(*Track, string, func(Event), ProgressFunc) (Result, error)
	// PlaylistWorkers caps parallel playlist downloads (PLAYLIST_WORKERS).
	// Zero or negative means DefaultWorkers (3); above MaxWorkers is capped.
	PlaylistWorkers int
	// OnPublished, when set, receives the path of every file that was
	// just published (after temp → rename). The UI uses it to keep the
	// library index fresh without rescanning.
	OnPublished func(path string)

	// Stop machinery for the «Остановить» button (stop.go): stopCtx is
	// the context every request carries, stop marks the current job as
	// stopped so the pool stops launching tracks. stopMu guards the ctx
	// pair; stop is read lock-free.
	stopMu     sync.Mutex
	stopCtx    context.Context
	stopCancel context.CancelFunc
	stop       atomic.Bool
}

// NewClient builds a downloader. Empty token = 30-second previews only.
func NewClient(token string) *Client {
	c := &Client{
		token: token, http: &http.Client{Timeout: 30 * time.Second},
		ConvertM4A: true, EmbedLyrics: true, SubdirTemplate: "%artist%/%album%",
		PlaylistWorkers: defaultPlaylistWorkers,
	}
	c.fetchTrack = c.TrackInfo
	c.fetchTrackCtx = c.TrackInfoCtx
	return c
}

// ResolveTrack fetches track metadata through the same path Download
// uses (tests override fetchTrack). The UI resolves first so it can run
// the duplicate check before any download starts.
func (c *Client) ResolveTrack(id string) (*Track, error) {
	return c.fetchTrack(id)
}

// ResolveTrackCtx is ResolveTrack with a per-task context: cancelling it
// aborts the metadata request without touching other tasks.
func (c *Client) ResolveTrackCtx(ctx context.Context, id string) (*Track, error) {
	if c.fetchTrackCtx != nil {
		return c.fetchTrackCtx(ctx, id)
	}
	return c.TrackInfoCtx(ctx, id)
}

// runTagHook applies the tag hook (no-op when unset).
func (c *Client) runTagHook(path string, track *Track) error {
	if c.Tag == nil {
		return nil
	}
	if err := c.Tag(path, track); err != nil {
		return fmt.Errorf("downloader: tag: %w", err)
	}
	return nil
}

// baseURL returns the API host, allowing tests to point at httptest.
func (c *Client) baseURL() string {
	if c.BaseURL != "" {
		return c.BaseURL
	}
	return apiBase
}

// newRequest builds an API request with the required headers. The
// request carries the job's context: «Остановить» cancels it and the
// transfer breaks mid-flight (see stop.go).
func (c *Client) newRequest(method, url string) (*http.Request, error) {
	return c.newRequestWithContext(c.reqCtx(), method, url)
}

// newRequestWithContext is newRequest with an explicit context, used by
// the quality probe/search paths that must not inherit a download job.
func (c *Client) newRequestWithContext(ctx context.Context, method, url string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	if c.token != "" {
		req.Header.Set("Authorization", "OAuth "+c.token)
	}
	return req, nil
}

func isRetryableNetworkErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr interface{ Timeout() bool }
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	// http transport errors often wrapped
	s := err.Error()
	if strings.Contains(s, "timeout") || strings.Contains(s, "connection refused") || strings.Contains(s, "broken pipe") || strings.Contains(s, "connection reset") || strings.Contains(s, "i/o timeout") {
		return true
	}
	return false
}

func (c *Client) get(url string, out any) error {
	return c.getCtx(c.reqCtx(), url, out)
}

// getCtx is get with an explicit context. Cancelling ctx (a task cancel
// or a stopped queue) breaks the request and the retry sleeps.
func (c *Client) getCtx(ctx context.Context, url string, out any) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		req, err := c.newRequestWithContext(ctx, http.MethodGet, url)
		if err != nil {
			return err
		}
		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = err
			if isRetryableNetworkErr(err) && attempt < 2 {
				if !sleepCtx(ctx, retryDelay(attempt)) {
					return ctx.Err()
				}
				continue
			}
			return fmt.Errorf("downloader: GET %s: %w", url, err)
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			// Don't retry 4xx business errors
			if resp.StatusCode >= 400 && resp.StatusCode < 500 {
				return fmt.Errorf("downloader: GET %s: http %d", url, resp.StatusCode)
			}
			lastErr = fmt.Errorf("downloader: GET %s: http %d", url, resp.StatusCode)
			if attempt < 2 {
				if !sleepCtx(ctx, retryDelay(attempt)) {
					return ctx.Err()
				}
				continue
			}
			return lastErr
		}
		err = json.NewDecoder(resp.Body).Decode(out)
		resp.Body.Close()
		if err != nil {
			lastErr = err
			if isRetryableNetworkErr(err) && attempt < 2 {
				if !sleepCtx(ctx, retryDelay(attempt)) {
					return ctx.Err()
				}
				continue
			}
			return fmt.Errorf("downloader: decode %s: %w", url, err)
		}
		return nil
	}
	return lastErr
}

type trackResult struct {
	Result []struct {
		ID        any    `json:"id"`
		Title     string `json:"title"`
		Version   string `json:"version"`
		Available bool   `json:"available"`
		CoverURI  string `json:"coverUri"`
		Artists   []struct {
			Name string `json:"name"`
		} `json:"artists"`
		Albums []struct {
			ID       any    `json:"id"`
			Title    string `json:"title"`
			Year     int    `json:"year"`
			Genre    string `json:"genre"`
			TrackCnt int    `json:"trackCount"`
			Position struct {
				Volume int `json:"volume"`
				Index  int `json:"index"`
			} `json:"trackPosition"`
		} `json:"albums"`
	} `json:"result"`
}

// TrackInfo fetches metadata for a track ID.
func (c *Client) TrackInfo(id string) (*Track, error) {
	return c.TrackInfoCtx(c.reqCtx(), id)
}

// TrackInfoCtx is TrackInfo with an explicit request context.
func (c *Client) TrackInfoCtx(ctx context.Context, id string) (*Track, error) {
	var data trackResult
	if err := c.getCtx(ctx, apiBase+"/tracks/"+id, &data); err != nil {
		return nil, err
	}
	if len(data.Result) == 0 {
		return nil, fmt.Errorf("downloader: track %s not found", id)
	}
	r := data.Result[0]
	t := &Track{ID: idString(r.ID), Title: r.Title, Version: r.Version, Available: r.Available, CoverURI: r.CoverURI}
	for _, a := range r.Artists {
		t.Artists = append(t.Artists, a.Name)
	}
	if len(r.Albums) > 0 {
		a := r.Albums[0]
		t.Album = a.Title
		t.AlbumID = idString(a.ID)
		if a.Year > 0 {
			t.Year = fmt.Sprintf("%d", a.Year)
		}
		t.Genre = a.Genre
		t.TrackNum = a.Position.Index
		t.TrackTotal = a.TrackCnt
		t.DiscNum = a.Position.Volume
	}
	return t, nil
}
