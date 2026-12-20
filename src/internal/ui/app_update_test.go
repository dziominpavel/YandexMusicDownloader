package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"yamdl/internal/update"
)

// updateFake stands in for the network, the archive and the launched updater,
// so the App methods run without a real release and without a window.
const fakeDigest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

type updateFake struct {
	mu sync.Mutex

	root    string
	install string
	work    string

	rel      update.Release
	fetchErr error
	downErr  error
	extErr   error
	probeErr error
	startErr error
	copyErr  error

	// digest is what the fake download reports for the archive it wrote.
	digest string

	fetches   int
	downloads int
	extracts  int
	probes    int
	starts    int
	quits     int

	startExe  string
	startArgs []string

	downloadGate    chan struct{}
	downloadStarted chan struct{}
}

func newUpdateFake(t *testing.T) *updateFake {
	t.Helper()
	root := t.TempDir()
	f := &updateFake{root: root, install: filepath.Join(root, "install"), digest: fakeDigest}
	if err := os.MkdirAll(f.install, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"app.exe":    "old-app",
		"ffmpeg.exe": "old-ffmpeg",
		".env":       "YANDEX_TOKEN=t",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(f.install, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f *updateFake) app(t *testing.T) *App {
	t.Helper()
	return &App{
		updateFetchHook: func(context.Context) (update.Release, error) {
			f.mu.Lock()
			f.fetches++
			f.mu.Unlock()
			if f.fetchErr != nil {
				return update.Release{}, f.fetchErr
			}
			return f.rel, nil
		},
		updateDownloadHook: func(ctx context.Context, url, dest string, onProgress func(done, total int64)) (string, error) {
			f.mu.Lock()
			f.downloads++
			gate, started := f.downloadGate, f.downloadStarted
			f.mu.Unlock()
			if onProgress != nil {
				onProgress(3, 3) // the payload below is the 3-byte "zip"
			}
			if started != nil {
				select {
				case started <- struct{}{}:
				default:
				}
			}
			if gate != nil {
				select {
				case <-gate:
				case <-ctx.Done():
					return "", ctx.Err()
				}
			}
			if f.downErr != nil {
				return "", f.downErr
			}
			if err := os.WriteFile(dest, []byte("zip"), 0o644); err != nil {
				return "", err
			}
			return f.digest, nil
		},
		updateExtractHook: func(zipPath, stageDir string) (string, string, error) {
			f.mu.Lock()
			f.extracts++
			f.mu.Unlock()
			if f.extErr != nil {
				return "", "", f.extErr
			}
			if err := os.MkdirAll(stageDir, 0o755); err != nil {
				return "", "", err
			}
			appPath := filepath.Join(stageDir, "app.exe")
			ffPath := filepath.Join(stageDir, "ffmpeg.exe")
			if err := os.WriteFile(appPath, []byte("new-app"), 0o644); err != nil {
				return "", "", err
			}
			if err := os.WriteFile(ffPath, []byte("new-ffmpeg"), 0o644); err != nil {
				return "", "", err
			}
			return appPath, ffPath, nil
		},
		updateProbeHook: func(installDir string) error {
			f.mu.Lock()
			f.probes++
			f.mu.Unlock()
			return f.probeErr
		},
		updateStartHook: func(exe string, args []string) error {
			f.mu.Lock()
			f.starts++
			f.startExe = exe
			f.startArgs = append([]string(nil), args...)
			f.mu.Unlock()
			return f.startErr
		},
		updateQuitHook: func() {
			f.mu.Lock()
			f.quits++
			f.mu.Unlock()
		},
		copySelfHook: func(dst string) error {
			if f.copyErr != nil {
				return f.copyErr
			}
			return os.WriteFile(dst, []byte("self"), 0o755)
		},
		exeDirHook: func() (string, error) { return f.install, nil },
		updateTempDirHook: func() (string, error) {
			dir := filepath.Join(f.root, "work")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return "", err
			}
			f.mu.Lock()
			f.work = dir
			f.mu.Unlock()
			return dir, nil
		},
	}
}

func (f *updateFake) counts() (fetches, downloads, extracts, probes, starts, quits int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fetches, f.downloads, f.extracts, f.probes, f.starts, f.quits
}

func (f *updateFake) workDir() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.work
}

func withBuildVersion(t *testing.T, v string) {
	t.Helper()
	old := BuildVersion
	BuildVersion = v
	t.Cleanup(func() { BuildVersion = old })
}

// offeredApp returns an App whose check already offered release 1.2.0.
func offeredApp(t *testing.T) (*App, *updateFake) {
	t.Helper()
	withBuildVersion(t, "1.0.0")
	f := newUpdateFake(t)
	f.rel = update.Release{
		Version: update.Version{Major: 1, Minor: 2, Patch: 0},
		Notes:   "**Добавлено** пункт",
		ZipURL:  "https://example.test/rel.zip",
		Digest:  fakeDigest,
	}
	a := f.app(t)
	if _, err := a.CheckUpdate(); err != nil {
		t.Fatal(err)
	}
	return a, f
}

// waitState polls the snapshot until cond holds (the download goroutine is
// asynchronous) and returns it for assertions.
func waitState(t *testing.T, a *App, cond func(UpdateState) bool) UpdateState {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		st := a.GetUpdateState()
		if cond(st) {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("state never matched: %+v", st)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func waitWorkRemoved(t *testing.T, f *updateFake) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(f.workDir()); os.IsNotExist(err) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("work dir %q still exists", f.workDir())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func assertInstallUntouched(t *testing.T, f *updateFake) {
	t.Helper()
	if readText(t, filepath.Join(f.install, "app.exe")) != "old-app" ||
		readText(t, filepath.Join(f.install, "ffmpeg.exe")) != "old-ffmpeg" {
		t.Fatal("install dir must stay untouched")
	}
	if readText(t, filepath.Join(f.install, ".env")) != "YANDEX_TOKEN=t" {
		t.Fatal(".env must stay untouched")
	}
}

func TestCheckUpdateUnversionedBuild(t *testing.T) {
	withBuildVersion(t, "")
	f := newUpdateFake(t)
	a := f.app(t)

	info, err := a.CheckUpdate()

	if err == nil || !strings.Contains(err.Error(), "сравнивать не с чем") {
		t.Fatalf("err = %v, want «сравнивать не с чем»", err)
	}
	if info.Available {
		t.Fatal("unversioned build must not offer an update")
	}
	if fetches, _, _, _, _, _ := f.counts(); fetches != 0 {
		t.Fatalf("fetches = %d, want 0: no network without a version", fetches)
	}
}

func TestCheckUpdateOffersNewerRelease(t *testing.T) {
	withBuildVersion(t, "1.0.0")
	f := newUpdateFake(t)
	f.rel = update.Release{
		Version: update.Version{Major: 1, Minor: 2, Patch: 0},
		Notes:   "**Добавлено** <b>пункт</b>",
		ZipURL:  "https://example.test/rel.zip",
	}
	a := f.app(t)

	info, err := a.CheckUpdate()
	if err != nil {
		t.Fatal(err)
	}
	if !info.Available {
		t.Fatal("newer release must be offered")
	}
	if info.Version != "1.2.0" {
		t.Fatalf("version = %q, want 1.2.0", info.Version)
	}
	if info.Notes != f.rel.Notes {
		t.Fatalf("notes = %q, want the release body as text", info.Notes)
	}
	st := a.GetUpdateState()
	if st.Phase != "offered" || !st.Available || st.Version != "1.2.0" {
		t.Fatalf("state = %+v, want offered 1.2.0", st)
	}
}

func TestCheckUpdateSameVersion(t *testing.T) {
	withBuildVersion(t, "1.2.0")
	f := newUpdateFake(t)
	f.rel = update.Release{Version: update.Version{Major: 1, Minor: 2, Patch: 0}}
	a := f.app(t)

	info, err := a.CheckUpdate()
	if err != nil {
		t.Fatal(err)
	}
	if info.Available {
		t.Fatal("same version must not offer an update")
	}
	if info.Message != "У вас последняя версия" {
		t.Fatalf("message = %q", info.Message)
	}
	if st := a.GetUpdateState(); st.Phase != "idle" || st.Available {
		t.Fatalf("state = %+v, want idle without offer", st)
	}
}

func TestCheckUpdateNetworkError(t *testing.T) {
	withBuildVersion(t, "1.0.0")
	f := newUpdateFake(t)
	f.fetchErr = errors.New("нет ответа")
	a := f.app(t)

	info, err := a.CheckUpdate()
	if err == nil {
		t.Fatal("network error must be reported")
	}
	if info.Available {
		t.Fatal("a failed check must not offer an update")
	}
}

func TestStartUpdateDownloadNeedsCheck(t *testing.T) {
	withBuildVersion(t, "1.0.0")
	f := newUpdateFake(t)
	a := f.app(t)

	if err := a.StartUpdateDownload(); err == nil {
		t.Fatal("download without a check must fail")
	}
	if _, downloads, _, _, _, quits := f.counts(); downloads != 0 || quits != 0 {
		t.Fatalf("downloads = %d, quits = %d, want 0/0", downloads, quits)
	}
}

func TestStartUpdateDownloadProbeFailure(t *testing.T) {
	a, f := offeredApp(t)
	f.probeErr = errors.New("папка недоступна для записи")

	err := a.StartUpdateDownload()
	if err == nil {
		t.Fatal("probe failure must be reported at once")
	}
	if _, downloads, _, _, _, _ := f.counts(); downloads != 0 {
		t.Fatalf("downloads = %d, want 0: nothing fetched after a failed probe", downloads)
	}
	st := a.GetUpdateState()
	if st.Phase != "offered" || !strings.Contains(st.Error, "недоступна для записи") {
		t.Fatalf("state = %+v, want offered with the probe error", st)
	}
}

func TestStartUpdateDownloadRepeatsIgnored(t *testing.T) {
	a, f := offeredApp(t)
	f.downloadGate = make(chan struct{})
	f.downloadStarted = make(chan struct{}, 1)

	if err := a.StartUpdateDownload(); err != nil {
		t.Fatal(err)
	}
	<-f.downloadStarted

	if err := a.StartUpdateDownload(); err != nil {
		t.Fatalf("second call returned %v, want ignored", err)
	}
	if _, downloads, _, _, _, _ := f.counts(); downloads != 1 {
		t.Fatalf("downloads = %d, want 1", downloads)
	}
	st := a.GetUpdateState()
	if st.Phase != "downloading" || st.Done != 3 || st.Total != 3 {
		t.Fatalf("state = %+v, want downloading 3/3", st)
	}

	close(f.downloadGate)
	waitState(t, a, func(s UpdateState) bool { return s.Phase == "ready" })
	if _, downloads, _, _, starts, quits := f.counts(); downloads != 1 || starts != 0 || quits != 0 {
		t.Fatalf("downloads/starts/quits = %d/%d/%d, want staged only (1/0/0)", downloads, starts, quits)
	}
	// A repeat while staged is ignored too.
	if err := a.StartUpdateDownload(); err != nil {
		t.Fatal(err)
	}
	if _, downloads, _, _, _, _ := f.counts(); downloads != 1 {
		t.Fatalf("downloads after staged repeat = %d, want 1", downloads)
	}
}

func TestCancelUpdateDoesNotCancelDownload(t *testing.T) {
	a, f := offeredApp(t)
	f.downloadGate = make(chan struct{})
	f.downloadStarted = make(chan struct{}, 1)

	if err := a.StartUpdateDownload(); err != nil {
		t.Fatal(err)
	}
	<-f.downloadStarted

	// Closing the settings window cancels only the version check.
	a.CancelUpdate()
	close(f.downloadGate)

	waitState(t, a, func(s UpdateState) bool { return s.Phase == "ready" })
}

func TestCancelUpdateDownload(t *testing.T) {
	a, f := offeredApp(t)
	f.downloadGate = make(chan struct{})
	f.downloadStarted = make(chan struct{}, 1)

	if err := a.StartUpdateDownload(); err != nil {
		t.Fatal(err)
	}
	<-f.downloadStarted
	a.CancelUpdateDownload()

	st := a.GetUpdateState()
	if st.Phase != "offered" || st.Error != "" {
		t.Fatalf("state = %+v, want clean offered after cancel", st)
	}
	waitWorkRemoved(t, f)
	assertInstallUntouched(t, f)

	// The offer survives a cancel: downloading again works.
	close(f.downloadGate)
	if err := a.StartUpdateDownload(); err != nil {
		t.Fatal(err)
	}
	waitState(t, a, func(s UpdateState) bool { return s.Phase == "ready" })
	if _, downloads, _, _, _, _ := f.counts(); downloads != 2 {
		t.Fatalf("downloads = %d, want 2 after restart", downloads)
	}
}

func TestInstallUpdateStartsUpdaterAndQuits(t *testing.T) {
	a, f := offeredApp(t)

	if err := a.StartUpdateDownload(); err != nil {
		t.Fatal(err)
	}
	waitState(t, a, func(s UpdateState) bool { return s.Phase == "ready" })

	if err := a.InstallUpdate(); err != nil {
		t.Fatal(err)
	}
	_, downloads, extracts, probes, starts, quits := f.counts()
	if downloads != 1 || extracts != 1 || probes != 1 {
		t.Fatalf("downloads = %d, extracts = %d, probes = %d, want 1/1/1", downloads, extracts, probes)
	}
	if starts != 1 || quits != 1 {
		t.Fatalf("starts = %d, quits = %d, want 1/1", starts, quits)
	}
	f.mu.Lock()
	exe, args := f.startExe, append([]string(nil), f.startArgs...)
	f.mu.Unlock()
	if !strings.Contains(exe, "updater") {
		t.Fatalf("updater exe = %q", exe)
	}
	if len(args) != 4 || args[0] != update.SwapModeFlag || args[1] != f.install {
		t.Fatalf("args = %#v", args)
	}
	if !strings.HasSuffix(args[2], "app.exe") || !strings.HasSuffix(args[3], "ffmpeg.exe") {
		t.Fatalf("payload args = %#v", args[2:])
	}
	if _, err := os.Stat(f.workDir()); err != nil {
		t.Fatalf("work dir must stay for the updater: %v", err)
	}
	if readText(t, filepath.Join(f.install, "app.exe")) != "old-app" {
		t.Fatal("parent must not replace files itself")
	}
}

func TestInstallUpdateNotReady(t *testing.T) {
	a, f := offeredApp(t)

	if err := a.InstallUpdate(); err == nil {
		t.Fatal("install before the download must fail")
	}
	if _, _, _, _, starts, quits := f.counts(); starts != 0 || quits != 0 {
		t.Fatalf("starts = %d, quits = %d, want 0/0", starts, quits)
	}
}

func TestUpdateChecksumMismatchKeepsOffer(t *testing.T) {
	a, f := offeredApp(t)
	f.digest = strings.Repeat("0", 64)

	if err := a.StartUpdateDownload(); err != nil {
		t.Fatal(err)
	}
	st := waitState(t, a, func(s UpdateState) bool {
		return s.Phase == "offered" && s.Error != ""
	})
	if !strings.Contains(st.Error, "контрольная сумма") {
		t.Fatalf("error = %q, want checksum failure", st.Error)
	}
	_, downloads, extracts, _, starts, quits := f.counts()
	if downloads != 1 || extracts != 0 {
		t.Fatalf("downloads = %d, extracts = %d, want 1/0", downloads, extracts)
	}
	if starts != 0 || quits != 0 {
		t.Fatalf("starts = %d, quits = %d, want 0/0", starts, quits)
	}
	waitWorkRemoved(t, f)
	assertInstallUntouched(t, f)
}

func TestUpdateCopyFailureKeepsFiles(t *testing.T) {
	a, f := offeredApp(t)
	f.copyErr = errors.New("нет места")

	if err := a.StartUpdateDownload(); err != nil {
		t.Fatal(err)
	}
	st := waitState(t, a, func(s UpdateState) bool {
		return s.Phase == "offered" && s.Error != ""
	})
	if !strings.Contains(st.Error, "подготовить обновление") {
		t.Fatalf("error = %q, want staging failure", st.Error)
	}
	waitWorkRemoved(t, f)
	assertInstallUntouched(t, f)
}

func TestUpdateExtractFailureKeepsOffer(t *testing.T) {
	a, f := offeredApp(t)
	f.extErr = errors.New("битый архив")

	if err := a.StartUpdateDownload(); err != nil {
		t.Fatal(err)
	}
	waitState(t, a, func(s UpdateState) bool {
		return s.Phase == "offered" && s.Error != ""
	})
	_, downloads, extracts, _, starts, quits := f.counts()
	if downloads != 1 || extracts != 1 || starts != 0 || quits != 0 {
		t.Fatalf("counts = downloads %d extracts %d starts %d quits %d, want 1/1/0/0",
			downloads, extracts, starts, quits)
	}
	waitWorkRemoved(t, f)
	assertInstallUntouched(t, f)
}

func TestCancelStagedUpdate(t *testing.T) {
	a, f := offeredApp(t)

	if err := a.StartUpdateDownload(); err != nil {
		t.Fatal(err)
	}
	waitState(t, a, func(s UpdateState) bool { return s.Phase == "ready" })

	a.CancelUpdateDownload()
	st := a.GetUpdateState()
	if st.Phase != "offered" || st.Version != "1.2.0" {
		t.Fatalf("state = %+v, want offered 1.2.0 after discarding the stage", st)
	}
	waitWorkRemoved(t, f)
	if err := a.InstallUpdate(); err == nil {
		t.Fatal("install after discarding the stage must fail")
	}
	assertInstallUntouched(t, f)
}

func TestUpdateStateAndProgressEvents(t *testing.T) {
	a, _ := offeredApp(t)

	var mu sync.Mutex
	var phases []string
	var progress [][2]int64
	a.eventSink = func(name string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		switch name {
		case "update-state":
			if st, ok := args[0].(UpdateState); ok {
				phases = append(phases, st.Phase)
			}
		case "update-progress":
			progress = append(progress, [2]int64{args[0].(int64), args[1].(int64)})
		}
	}

	if err := a.StartUpdateDownload(); err != nil {
		t.Fatal(err)
	}
	waitState(t, a, func(s UpdateState) bool { return s.Phase == "ready" })

	mu.Lock()
	defer mu.Unlock()
	if len(progress) == 0 || progress[len(progress)-1] != [2]int64{3, 3} {
		t.Fatalf("progress events = %v, want a final 3/3", progress)
	}
	seen := map[string]bool{}
	for _, p := range phases {
		seen[p] = true
	}
	for _, want := range []string{"downloading", "preparing", "ready"} {
		if !seen[want] {
			t.Fatalf("phase events %v miss %q", phases, want)
		}
	}
	if phases[len(phases)-1] != "ready" {
		t.Fatalf("last phase event = %q, want ready (%v)", phases[len(phases)-1], phases)
	}
}
