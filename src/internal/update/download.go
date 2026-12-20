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
// onProgress, when set, receives the running byte count after each chunk;
// total is the response ContentLength, or -1 when the server did not say.
func DownloadZip(ctx context.Context, client *http.Client, rawURL, dest string, onProgress func(done, total int64)) (string, error) {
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
	counted := &progressReader{r: body, total: resp.ContentLength, onProgress: onProgress}
	n, err := writeStream(dest, counted, 0o644)
	if err != nil {
		return "", fmt.Errorf("не удалось скачать архив: %w", err)
	}
	if n > maxArchiveBytes {
		os.Remove(dest)
		return "", fmt.Errorf("не удалось скачать архив: файл больше %d МБ", maxArchiveBytes>>20)
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// progressReader reports the running byte count to onProgress after each
// chunk; the wrapped reader drives totals and checksums as before.
type progressReader struct {
	r          io.Reader
	total      int64
	done       int64
	onProgress func(done, total int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.done += int64(n)
		if p.onProgress != nil {
			p.onProgress(p.done, p.total)
		}
	}
	return n, err
}
