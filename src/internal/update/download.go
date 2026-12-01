package update

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
)

// DownloadZip streams the archive at rawURL into dest.
// A failed download leaves no file at dest.
func DownloadZip(ctx context.Context, client *http.Client, rawURL, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Errorf("не удалось скачать архив: %w", err)
	}
	req.Header.Set("User-Agent", "YandexMusicDownloader")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("не удалось скачать архив: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("не удалось скачать архив: %s", resp.Status)
	}

	f, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("не удалось скачать архив: %w", err)
	}
	_, copyErr := io.Copy(f, resp.Body)
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		os.Remove(dest)
		if copyErr != nil {
			return fmt.Errorf("не удалось скачать архив: %w", copyErr)
		}
		return fmt.Errorf("не удалось скачать архив: %w", closeErr)
	}
	return nil
}
