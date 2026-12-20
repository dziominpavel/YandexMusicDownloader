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
	updateNotReady       = "обновление ещё не скачано"
)

const (
	updateUpdaterName = "YandexMusicDownloader-updater.exe"
	updateHTTPTimeout = 30 * time.Second
	updateZipTimeout  = 10 * time.Minute
)

// updatePhase is one step of the self-update state machine. The download
// runs in the background under its own context, so closing the settings
// window (or saving it) never cancels it — only CancelUpdateDownload does.
type updatePhase string

const (
	updateIdle        updatePhase = "idle"
	updateChecking    updatePhase = "checking"
	updateOffered     updatePhase = "offered"
	updateDownloading updatePhase = "downloading"
	updatePreparing   updatePhase = "preparing"
	updateReady       updatePhase = "ready"
)

// UpdateInfo is the result of a version check for the window.
type UpdateInfo struct {
	Available bool   `json:"available"`
	Version   string `json:"version"`
	Notes     string `json:"notes"`
	Message   string `json:"message"`
}

// UpdateState is a snapshot of the update state machine for the window:
// GetUpdateState returns it on demand, update-state events broadcast it on
// every phase transition.
type UpdateState struct {
	Phase     string `json:"phase"`
	Available bool   `json:"available"`
	Version   string `json:"version"`
	Notes     string `json:"notes"`
	Message   string `json:"message"`
	Error     string `json:"error"`
	Done      int64  `json:"done"`
	Total     int64  `json:"total"` // -1 = size unknown
}

// CheckUpdate compares the embedded version with the latest stable release.
// Only this method and the download goroutine touch the network.
func (a *App) CheckUpdate() (UpdateInfo, error) {
	ctx, gen, ok := a.beginCheck()
	if !ok {
		return UpdateInfo{Message: updateAlreadyRunning}, nil
	}
	defer a.endCheck(gen)
	a.emitUpdateState()

	current, err := update.Embedded(BuildVersion)
	if err != nil {
		a.setUpdateOffer(nil)
		return UpdateInfo{}, err
	}
	rel, err := a.fetchRelease(ctx)
	if err != nil {
		a.setUpdateOffer(nil)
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

// StartUpdateDownload begins the background download of the offered release.
// The write probe runs synchronously so a read-only install folder fails at
// once; everything else happens in a goroutine and reports through
// update-state/update-progress events. A repeat call while a download,
// preparation or a staged update is in flight is ignored.
func (a *App) StartUpdateDownload() error {
	a.mu.Lock()
	phase, offer := a.updatePhase, a.updateOffer
	a.mu.Unlock()
	if offer == nil {
		return errors.New(updateNeedsCheck)
	}
	switch phase {
	case updateDownloading, updatePreparing, updateReady:
		return nil // already running or staged
	case updateChecking:
		return errors.New(updateAlreadyRunning)
	case updateOffered, updateIdle:
	default:
		return errors.New(updateNeedsCheck)
	}

	install, err := a.exeDir()
	if err != nil {
		return fmt.Errorf("не удалось найти папку приложения: %w", err)
	}
	// The probe is the cheapest check: a read-only folder fails here, before
	// anything is downloaded or unpacked.
	if err := a.probeWrite(install); err != nil {
		a.recordUpdateError(err)
		return err
	}
	work, err := a.newUpdateTempDir()
	if err != nil {
		return fmt.Errorf("не удалось создать временную папку: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	if a.updatePhase != updateOffered && a.updatePhase != updateIdle {
		// Another call won the race while the probe ran.
		a.mu.Unlock()
		cancel()
		os.RemoveAll(work)
		return nil
	}
	a.updateDlGen++
	gen := a.updateDlGen
	a.updatePhase = updateDownloading
	a.updateDlCancel = cancel
	a.updateWork = work
	a.updateInstallDir = install
	a.updateErr = ""
	a.updateDone, a.updateTotal = 0, -1
	a.updateLastEmit = time.Time{}
	a.updateLastPct = -1
	a.mu.Unlock()

	a.emitUpdateState()
	go a.runUpdateDownload(ctx, gen, offer, work)
	return nil
}

// runUpdateDownload is the background half of the update: download, verify,
// unpack, stage the updater copy, then wait in updateReady for InstallUpdate.
// Cancellation bumps the generation, so every late result lands here as a
// no-op and the deferred cleanup removes the work dir.
func (a *App) runUpdateDownload(ctx context.Context, gen int, offer *update.Release, work string) {
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(work)
		}
	}()

	zipPath := filepath.Join(work, "release.zip")
	got, err := a.downloadZip(ctx, offer.ZipURL, zipPath, func(done, total int64) {
		a.reportUpdateProgress(gen, done, total)
	})
	if err != nil {
		a.failUpdateDownload(gen, err, ctx)
		return
	}
	// The checksum rode along with the download (tee); verifying is a string
	// compare, then the archive is unpacked and the updater staged.
	if !a.setUpdatePhase(gen, updatePreparing) {
		return
	}
	if err := update.VerifyDigest(offer.Digest, got); err != nil {
		a.failUpdateDownload(gen, err, ctx)
		return
	}
	stage := filepath.Join(work, "stage")
	appPath, ffmpegPath, err := a.extractBinaries(zipPath, stage)
	if err != nil {
		a.failUpdateDownload(gen, err, ctx)
		return
	}
	os.Remove(zipPath) // the archive is dead weight once the binaries are out

	updater := filepath.Join(work, updateUpdaterName)
	if err := a.copySelf(updater); err != nil {
		a.failUpdateDownload(gen, fmt.Errorf("не удалось подготовить обновление: %w", err), ctx)
		return
	}

	a.mu.Lock()
	if gen != a.updateDlGen {
		a.mu.Unlock()
		return
	}
	a.updateStageApp = appPath
	a.updateStageFFmpeg = ffmpegPath
	a.updateStageUpdater = updater
	a.updatePhase = updateReady
	a.updateDlCancel = nil
	a.mu.Unlock()
	keep = true // the updater runs from work, so success leaves it in place
	a.emitUpdateState()
}

// InstallUpdate swaps the staged binaries in via the updater copy and closes
// the window. It runs only from the ready phase; the confirmation dialog is
// the frontend's job and must happen before this call.
func (a *App) InstallUpdate() error {
	a.mu.Lock()
	if a.updatePhase != updateReady {
		offer := a.updateOffer
		a.mu.Unlock()
		if offer == nil {
			return errors.New(updateNeedsCheck)
		}
		return errors.New(updateNotReady)
	}
	args := []string{update.SwapModeFlag, a.updateInstallDir, a.updateStageApp, a.updateStageFFmpeg}
	updater := a.updateStageUpdater
	a.mu.Unlock()

	if err := a.startUpdater(updater, args); err != nil {
		return fmt.Errorf("не удалось запустить обновление: %w", err)
	}
	a.quitApp()
	return nil
}

// CancelUpdateDownload stops the background download (or discards a staged
// update) and returns to the offered state. Closing the settings window
// never calls it; only the explicit cancel buttons do.
func (a *App) CancelUpdateDownload() {
	a.mu.Lock()
	switch a.updatePhase {
	case updateDownloading, updatePreparing:
		cancel := a.updateDlCancel
		a.updateDlGen++
		a.updateDlCancel = nil
		a.updatePhase = updateOffered
		a.updateDone, a.updateTotal = 0, -1
		a.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		a.emitUpdateState()
	case updateReady:
		work := a.updateWork
		a.updateWork = ""
		a.updateStageApp, a.updateStageFFmpeg, a.updateStageUpdater = "", "", ""
		a.updatePhase = updateOffered
		a.mu.Unlock()
		os.RemoveAll(work)
		a.emitUpdateState()
	default:
		a.mu.Unlock()
	}
}

// GetUpdateState returns the current snapshot so the settings window can
// render the right phase when it opens mid-download or at readiness.
func (a *App) GetUpdateState() UpdateState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.updateSnapshotLocked()
}

// CancelUpdate stops an in-flight version check. Closing the settings
// window calls it so a hidden section does not keep the check alive; a
// running download is deliberately not touched.
func (a *App) CancelUpdate() {
	a.mu.Lock()
	cancel := a.updateCheckCancel
	if cancel != nil {
		a.updateCheckGen++
		a.updateCheckCancel = nil
		if a.updatePhase == updateChecking {
			a.updatePhase = a.offeredPhaseLocked()
		}
	}
	a.mu.Unlock()
	if cancel != nil {
		cancel()
		a.emitUpdateState()
	}
}

// beginCheck marks a check in flight; false means another request (check,
// download, preparation) owns the state machine.
func (a *App) beginCheck() (context.Context, int, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch a.updatePhase {
	case updateChecking, updateDownloading, updatePreparing, updateReady:
		return nil, 0, false
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.updatePhase = updateChecking
	a.updateCheckCancel = cancel
	a.updateCheckGen++
	a.updateErr = ""
	return ctx, a.updateCheckGen, true
}

// endCheck settles a finished check into offered/idle, unless a cancel or a
// newer check already moved the state on.
func (a *App) endCheck(gen int) {
	a.mu.Lock()
	if gen == a.updateCheckGen {
		a.updateCheckCancel = nil
		if a.updatePhase == updateChecking {
			a.updatePhase = a.offeredPhaseLocked()
		}
	}
	a.mu.Unlock()
	a.emitUpdateState()
}

func (a *App) offeredPhaseLocked() updatePhase {
	if a.updateOffer != nil {
		return updateOffered
	}
	return updateIdle
}

// setUpdateOffer remembers the release the window may download.
func (a *App) setUpdateOffer(rel *update.Release) {
	a.mu.Lock()
	a.updateOffer = rel
	a.mu.Unlock()
}

// setUpdatePhase moves a live download into the next phase; false means the
// download was cancelled in the meantime and the goroutine must stop.
func (a *App) setUpdatePhase(gen int, phase updatePhase) bool {
	a.mu.Lock()
	if gen != a.updateDlGen || a.updatePhase != updateDownloading {
		a.mu.Unlock()
		return false
	}
	a.updatePhase = phase
	a.mu.Unlock()
	a.emitUpdateState()
	return true
}

// failUpdateDownload returns a failed or cancelled download to the offered
// state; a stale generation (explicit cancel) only leaves cleanup behind.
func (a *App) failUpdateDownload(gen int, err error, ctx context.Context) {
	a.mu.Lock()
	if gen != a.updateDlGen {
		a.mu.Unlock()
		return
	}
	cancelled := ctx.Err() != nil
	a.updatePhase = updateOffered
	a.updateDlCancel = nil
	a.updateDone, a.updateTotal = 0, -1
	if !cancelled {
		a.updateErr = err.Error()
	}
	a.mu.Unlock()
	if !cancelled {
		a.log("скачивание обновления не удалось: "+err.Error(), "error")
	}
	a.emitUpdateState()
}

// reportUpdateProgress stores the live counters and emits update-progress
// throttled to ~250 ms or a changed percent, whichever comes first.
func (a *App) reportUpdateProgress(gen int, done, total int64) {
	a.mu.Lock()
	if gen != a.updateDlGen || a.updatePhase != updateDownloading {
		a.mu.Unlock()
		return
	}
	a.updateDone, a.updateTotal = done, total
	pct := -1
	if total > 0 {
		pct = int(done * 100 / total)
	}
	now := time.Now()
	emit := pct != a.updateLastPct || now.Sub(a.updateLastEmit) >= 250*time.Millisecond
	if emit {
		a.updateLastPct = pct
		a.updateLastEmit = now
	}
	a.mu.Unlock()
	if emit {
		a.emit("update-progress", done, total)
	}
}

// recordUpdateError parks a synchronous start failure in the state so it is
// still visible when the settings window reopens.
func (a *App) recordUpdateError(err error) {
	a.mu.Lock()
	a.updateErr = err.Error()
	a.mu.Unlock()
	a.emitUpdateState()
}

// updateSnapshotLocked builds the frontend snapshot; caller holds a.mu.
func (a *App) updateSnapshotLocked() UpdateState {
	phase := a.updatePhase
	if phase == "" {
		phase = updateIdle
	}
	st := UpdateState{
		Phase: string(phase),
		Error: a.updateErr,
		Done:  a.updateDone,
		Total: a.updateTotal,
	}
	if a.updateOffer != nil {
		st.Available = true
		st.Version = a.updateOffer.Version.String()
		st.Notes = a.updateOffer.Notes
		if phase == updateOffered {
			st.Message = fmt.Sprintf(updateAvailable, a.updateOffer.Version)
		}
	}
	return st
}

// emitUpdateState broadcasts the current snapshot on a phase transition.
func (a *App) emitUpdateState() {
	a.mu.Lock()
	st := a.updateSnapshotLocked()
	a.mu.Unlock()
	a.emit("update-state", st)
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

// Below are the real implementations; tests replace them through the seams.

func (a *App) fetchRelease(ctx context.Context) (update.Release, error) {
	if a.updateFetchHook != nil {
		return a.updateFetchHook(ctx)
	}
	return update.FetchLatest(ctx, &http.Client{Timeout: updateHTTPTimeout}, update.LatestReleaseURL)
}

func (a *App) downloadZip(ctx context.Context, url, dest string, onProgress func(done, total int64)) (string, error) {
	if a.updateDownloadHook != nil {
		return a.updateDownloadHook(ctx, url, dest, onProgress)
	}
	return update.DownloadZip(ctx, &http.Client{Timeout: updateZipTimeout}, url, dest, onProgress)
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
