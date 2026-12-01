package update

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// AppExeName and FFmpegExeName are the only files a release may replace.
const (
	AppExeName    = "app.exe"
	FFmpegExeName = "ffmpeg.exe"
)

func ExtractBinaries(zipPath, stageDir string) (string, string, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", "", err
	}
	defer r.Close()

	var appFile, ffmpegFile *zip.File
	for _, f := range r.File {
		if zipPathRejected(f.Name) {
			return "", "", fmt.Errorf("в архиве чужой путь")
		}
		if f.FileInfo().IsDir() {
			continue
		}
		switch path.Clean(filepath.ToSlash(f.Name)) {
		case "YandexMusicDownloader/" + AppExeName:
			appFile = f
		case "YandexMusicDownloader/" + FFmpegExeName:
			ffmpegFile = f
		}
	}
	if appFile == nil || ffmpegFile == nil {
		return "", "", fmt.Errorf("в архиве нет app.exe или ffmpeg.exe")
	}
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		return "", "", err
	}
	appPath := filepath.Join(stageDir, AppExeName)
	ffmpegPath := filepath.Join(stageDir, FFmpegExeName)
	if err := copyZipFile(appFile, appPath); err != nil {
		return "", "", err
	}
	if err := copyZipFile(ffmpegFile, ffmpegPath); err != nil {
		return "", "", err
	}
	return appPath, ffmpegPath, nil
}

// zipPathRejected reports a zip entry whose cleaned path is not inside YandexMusicDownloader/.
func zipPathRejected(name string) bool {
	slash := filepath.ToSlash(name)
	if slash == "" || strings.HasPrefix(slash, "/") || strings.Contains(slash, ":") {
		return true
	}
	cleaned := path.Clean(slash)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return true
	}
	return cleaned != "YandexMusicDownloader" && !strings.HasPrefix(cleaned, "YandexMusicDownloader/")
}

func copyZipFile(f *zip.File, dest string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, rc)
	closeErr := out.Close()
	// A truncated exe would only surface later, as a spawn error after the swap.
	if copyErr != nil || closeErr != nil {
		os.Remove(dest)
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	}
	return nil
}
