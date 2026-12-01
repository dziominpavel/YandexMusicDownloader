package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
)

// maxArchiveBytes caps the release archive: 256 MB is far above the ~42 MB the
// project ships, and a broken proxy answering with an endless body must not
// fill the temp drive before the checksum can reject it.
const maxArchiveBytes = 256 << 20

// DownloadZip streams the archive at rawURL into dest and returns the sha256
// hex of the bytes it wrote. A failed download leaves no file at dest.
func DownloadZip(ctx context.Context, client *http.Client, rawURL, dest string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", fmt.Errorf("не удалось скачать архив: %w", err)
	}
	req.Header.Set("User-Agent", "YandexMusicDownloader")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("не удалось скачать архив: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("не удалось скачать архив: %s", resp.Status)
	}
	if resp.ContentLength > maxArchiveBytes {
		return "", fmt.Errorf("не удалось скачать архив: файл больше %d МБ", maxArchiveBytes>>20)
	}

	// The checksum is computed while the bytes land on disk: one pass, no
	// second read of a 42 MB archive.
	sum := sha256.New()
	body := io.TeeReader(io.LimitReader(resp.Body, maxArchiveBytes+1), sum)
	n, err := writeStream(dest, body, 0o644)
	if err != nil {
		return "", fmt.Errorf("не удалось скачать архив: %w", err)
	}
	if n > maxArchiveBytes {
		os.Remove(dest)
		return "", fmt.Errorf("не удалось скачать архив: файл больше %d МБ", maxArchiveBytes>>20)
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}
