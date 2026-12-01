package ui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"yamdl/internal/update"
)

// Lines of the «О приложении» section that the backend owns.
const (
	updateUpToDate       = "У вас последняя версия"
	updateAvailable      = "Доступна версия %s"
	updateNeedsCheck     = "сначала проверьте версию"
	updateAlreadyRunning = "Проверка уже идёт…"
)

const (
	updateUpdaterName = "YandexMusicDownloader-updater.exe"
	updateHTTPTimeout = 30 * time.Second
	updateZipTimeout  = 10 * time.Minute
)

// UpdateInfo is the result of a version check for the window.
type UpdateInfo struct {
	Available bool   `json:"available"`
	Version   string `json:"version"`
	Notes     string `json:"notes"`
	Message   string `json:"message"`
}

// CheckUpdate compares the embedded version with the latest stable release.
// Only this method and ApplyUpdate touch the network.
func (a *App) CheckUpdate() (UpdateInfo, error) {
	ctx, done, ok := a.beginUpdate()
	if !ok {
		return UpdateInfo{Message: updateAlreadyRunning}, nil
	}
	defer done()

	current, err := update.Embedded(BuildVersion)
	if err != nil {
		return UpdateInfo{}, err
	}
	rel, err := a.fetchRelease(ctx)
	if err != nil {
		return UpdateInfo{}, err
	}
	if !rel.Version.NewerThan(current) {
		a.setUpdateOffer(nil)
		return UpdateInfo{Message: updateUpToDate}, nil
	}
	a.setUpdateOffer(&rel)
	return UpdateInfo{
		Available: true,
		Version:   rel.Version.String(),
		Notes:     rel.Notes,
		Message:   fmt.Sprintf(updateAvailable, rel.Version),
	}, nil
}

// ApplyUpdate downloads the offered release, verifies the archive and the
// write permission, then starts the updater copy and closes the window.
// Every failure before the quit leaves the window and the old files alone.
func (a *App) ApplyUpdate() error {
	a.mu.Lock()
	offer := a.updateOffer
	a.mu.Unlock()
	if offer == nil {
		return errors.New(updateNeedsCheck)
	}
	ctx, done, ok := a.beginUpdate()
	if !ok {
		return nil // a request is already running
	}
	defer done()

	install, err := a.exeDir()
	if err != nil {
		return fmt.Errorf("не удалось найти папку приложения: %w", err)
	}
	// The probe is the cheapest check: a read-only folder fails here, before
	// anything is downloaded or unpacked.
	if err := a.probeWrite(install); err != nil {
		return err
	}
	work, err := a.newUpdateTempDir()
	if err != nil {
		return fmt.Errorf("не удалось создать временную папку: %w", err)
	}
	// The updater runs from work, so success leaves it in place; every other
	// path removes it here.
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(work)
		}
	}()

	zipPath := filepath.Join(work, "release.zip")
	got, err := a.downloadZip(ctx, offer.ZipURL, zipPath)
	if err != nil {
		return err
	}
	if err := update.VerifyDigest(offer.Digest, got); err != nil {
		return err
	}
	stage := filepath.Join(work, "stage")
	appPath, ffmpegPath, err := a.extractBinaries(zipPath, stage)
	if err != nil {
		return err
	}
	os.Remove(zipPath) // the archive is dead weight once the binaries are out

	updater := filepath.Join(work, updateUpdaterName)
	if err := a.copySelf(updater); err != nil {
		return fmt.Errorf("не удалось подготовить обновление: %w", err)
	}
	args := []string{update.SwapModeFlag, install, appPath, ffmpegPath}
	if err := a.startUpdater(updater, args); err != nil {
		return fmt.Errorf("не удалось запустить обновление: %w", err)
	}
	keep = true
	a.quitApp()
	return nil
}

// setUpdateOffer remembers the release the window may apply.
func (a *App) setUpdateOffer(rel *update.Release) {
	a.mu.Lock()
	a.updateOffer = rel
	a.mu.Unlock()
}

// logUpdateFailure surfaces a failed swap from the previous run: the updater
// has no window, so it leaves the reason in a marker next to the application.
func (a *App) logUpdateFailure() {
	install, err := a.exeDir()
	if err != nil {
		return
	}
	reason, err := update.ReadFailure(install)
	if err != nil || reason == "" {
		return
	}
	a.log("обновление не удалось: "+reason, "error")
	_ = update.RemoveFailure(install)
}

// CancelUpdate stops an in-flight check or download. Closing the settings
// window calls it so a hidden section does not keep the request alive.
func (a *App) CancelUpdate() {
	a.mu.Lock()
	cancel := a.updateCancel
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// beginUpdate marks a request in flight; false means another one is running.
func (a *App) beginUpdate() (context.Context, func(), bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.updateBusy {
		return nil, nil, false
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.updateBusy = true
	a.updateCancel = cancel
	done := func() {
		cancel()
		a.mu.Lock()
		a.updateBusy = false
		a.updateCancel = nil
		a.mu.Unlock()
	}
	return ctx, done, true
}

// Below are the real implementations; tests replace them through the seams.

func (a *App) fetchRelease(ctx context.Context) (update.Release, error) {
	if a.updateFetchHook != nil {
		return a.updateFetchHook(ctx)
	}
	return update.FetchLatest(ctx, &http.Client{Timeout: updateHTTPTimeout}, update.LatestReleaseURL)
}

func (a *App) downloadZip(ctx context.Context, url, dest string) (string, error) {
	if a.updateDownloadHook != nil {
		return a.updateDownloadHook(ctx, url, dest)
	}
	return update.DownloadZip(ctx, &http.Client{Timeout: updateZipTimeout}, url, dest)
}

func (a *App) extractBinaries(zipPath, stageDir string) (string, string, error) {
	if a.updateExtractHook != nil {
		return a.updateExtractHook(zipPath, stageDir)
	}
	return update.ExtractBinaries(zipPath, stageDir)
}

func (a *App) probeWrite(installDir string) error {
	if a.updateProbeHook != nil {
		return a.updateProbeHook(installDir)
	}
	return update.ProbeWrite(installDir)
}

func (a *App) startUpdater(exe string, args []string) error {
	if a.updateStartHook != nil {
		return a.updateStartHook(exe, args)
	}
	return update.Launch(exe, args...)
}

func (a *App) copySelf(dst string) error {
	if a.copySelfHook != nil {
		return a.copySelfHook(dst)
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	return update.CopyFile(self, dst)
}

func (a *App) exeDir() (string, error) {
	if a.exeDirHook != nil {
		return a.exeDirHook()
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Dir(exe), nil
}

func (a *App) newUpdateTempDir() (string, error) {
	if a.updateTempDirHook != nil {
		return a.updateTempDirHook()
	}
	return os.MkdirTemp("", update.WorkDirPrefix)
}

func (a *App) quitApp() {
	if a.updateQuitHook != nil {
		a.updateQuitHook()
		return
	}
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
}
