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
	if len(args) < 3 {
		return true, swapFailed("не хватает аргументов")
	}
	install := args[2]
	// fail covers every path that stops before the swap: the reason is stored
	// for the next launch, and the installed build is started again so the user
	// is not left without a window.
	fail := func(reason string) (bool, error) {
		noteFailure(install, reason)
		relaunchOld(install, start)
		return true, swapFailed(reason)
	}
	if len(args) < 5 {
		return fail("не хватает аргументов")
	}
	appSrc, ffmpegSrc := args[3], args[4]
	// The payload comes from the directory the parent staged; Swap consumes
	// that directory, so both files must sit in it under the fixed names.
	stage := filepath.Dir(appSrc)
	if filepath.Dir(ffmpegSrc) != stage ||
		filepath.Base(appSrc) != AppExeName || filepath.Base(ffmpegSrc) != FFmpegExeName {
		return fail("неверный состав каталога")
	}
	if err := Swap(install, stage, start); err != nil {
		// Swap restored the pair and started the previous build itself; the
		// reason only has to reach the marker the next launch reads.
		noteFailure(install, err.Error())
		CleanWork(filepath.Dir(stage))
		return true, swapFailed(err.Error())
	}
	// The work dir still holds the archive and this running copy; the next
	// launch sweeps what Windows would not let this process delete.
	CleanWork(filepath.Dir(stage))
	return true, nil
}

// swapFailedPrefix is the one wording of a failed replacement.
const swapFailedPrefix = "не удалось подменить файлы: "

func swapFailed(reason string) error {
	return fmt.Errorf("%s%s", swapFailedPrefix, reason)
}

// noteFailure stores the reason where the next launch will find it. The updater
// has no window (and logs into %TEMP% from its copy), so the application itself
// writes the line when it reads the marker.
func noteFailure(install, reason string) {
	_ = WriteFailure(install, reason)
}

// relaunchOld starts the installed build again when it is still there, so a
// failed update does not leave the user with no window at all.
func relaunchOld(install string, start func(string) error) {
	old := filepath.Join(install, AppExeName)
	if _, err := os.Stat(old); err != nil {
		return
	}
	_ = start(old)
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
