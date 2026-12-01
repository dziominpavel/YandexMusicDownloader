package update

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const SwapModeFlag = "--yamdl-swap"

// RunSwapMode replaces app.exe and ffmpeg.exe when args select swap mode.
// Destination names are fixed and are not taken from args.
// handled is false for a normal launch, so main opens the window.
func RunSwapMode(args []string, start func(string) error) (handled bool, err error) {
	if len(args) < 2 || args[1] != SwapModeFlag {
		return false, nil
	}
	if len(args) < 5 {
		return true, fmt.Errorf("не удалось подменить файлы: не хватает аргументов")
	}
	install := args[2]
	appSrc, ffmpegSrc := args[3], args[4]
	// The payload comes from the directory the parent staged; Swap consumes
	// that directory, so both files must sit in it under the fixed names.
	stage := filepath.Dir(appSrc)
	if filepath.Dir(ffmpegSrc) != stage ||
		filepath.Base(appSrc) != AppExeName || filepath.Base(ffmpegSrc) != FFmpegExeName {
		return true, fmt.Errorf("не удалось подменить файлы: неверный состав каталога")
	}
	if err := Swap(install, stage, start); err != nil {
		return true, err
	}
	// The work dir still holds the archive and this running copy; the next
	// launch sweeps what Windows would not let this process delete.
	CleanWork(filepath.Dir(stage))
	return true, nil
}

// WorkDirPrefix names the temporary work dir the parent prepares; SweepTemp
// cleans it up after the updater, which cannot delete its own image.
const WorkDirPrefix = "yamdl-update-"

// CleanWork drops what a finished update no longer needs. It only touches a
// directory this package created.
func CleanWork(dir string) {
	if !strings.HasPrefix(filepath.Base(dir), WorkDirPrefix) {
		return
	}
	_ = os.Remove(filepath.Join(dir, "release.zip"))
	// Fails while this copy of app.exe runs; SweepTemp takes it next launch.
	_ = os.Remove(dir)
}

// SweepTemp removes leftover update dirs older than maxAge, so a running
// update is never touched.
func SweepTemp(root string, maxAge time.Duration) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-maxAge)
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), WorkDirPrefix) {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(root, e.Name()))
	}
}
