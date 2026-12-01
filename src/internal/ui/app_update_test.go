package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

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
		updateDownloadHook: func(ctx context.Context, url, dest string) (string, error) {
			f.mu.Lock()
			f.downloads++
			gate, started := f.downloadGate, f.downloadStarted
			f.mu.Unlock()
			if started != nil {
				select {
				case started <- struct{}{}:
				default:
				}
			}
			if gate != nil {
				<-gate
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

func TestApplyUpdateNeedsCheck(t *testing.T) {
	withBuildVersion(t, "1.0.0")
	f := newUpdateFake(t)
	a := f.app(t)

	if err := a.ApplyUpdate(); err == nil {
		t.Fatal("update without a check must fail")
	}
	if _, downloads, _, _, _, quits := f.counts(); downloads != 0 || quits != 0 {
		t.Fatalf("downloads = %d, quits = %d, want 0/0", downloads, quits)
	}
}

func TestApplyUpdateRepeatsIgnored(t *testing.T) {
	withBuildVersion(t, "1.0.0")
	f := newUpdateFake(t)
	f.rel = update.Release{
		Version: update.Version{Major: 1, Minor: 2, Patch: 0},
		ZipURL:  "https://example.test/rel.zip",
		Digest:  fakeDigest,
	}
	f.downloadGate = make(chan struct{})
	f.downloadStarted = make(chan struct{}, 1)
	a := f.app(t)
	if _, err := a.CheckUpdate(); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- a.ApplyUpdate() }()
	<-f.downloadStarted

	if err := a.ApplyUpdate(); err != nil {
		t.Fatalf("second call returned %v, want ignored", err)
	}
	if _, downloads, _, _, _, _ := f.counts(); downloads != 1 {
		t.Fatalf("downloads = %d, want 1", downloads)
	}

	close(f.downloadGate)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, starts, quits := f.counts(); starts != 1 || quits != 1 {
		t.Fatalf("starts = %d, quits = %d, want 1/1", starts, quits)
	}
}

func TestApplyUpdateCopyFailureKeepsWindow(t *testing.T) {
	withBuildVersion(t, "1.0.0")
	f := newUpdateFake(t)
	f.rel = update.Release{
		Version: update.Version{Major: 1, Minor: 2, Patch: 0},
		ZipURL:  "https://example.test/rel.zip",
		Digest:  fakeDigest,
	}
	f.copyErr = errors.New("нет места")
	a := f.app(t)
	if _, err := a.CheckUpdate(); err != nil {
		t.Fatal(err)
	}

	err := a.ApplyUpdate()
	if err == nil {
		t.Fatal("copy failure must be reported")
	}
	if _, _, _, _, starts, quits := f.counts(); starts != 0 || quits != 0 {
		t.Fatalf("starts = %d, quits = %d, want 0/0", starts, quits)
	}
	if _, statErr := os.Stat(f.workDir()); !os.IsNotExist(statErr) {
		t.Fatal("work dir must be removed")
	}
	if readText(t, filepath.Join(f.install, "app.exe")) != "old-app" ||
		readText(t, filepath.Join(f.install, "ffmpeg.exe")) != "old-ffmpeg" {
		t.Fatal("install dir must stay untouched")
	}
	if readText(t, filepath.Join(f.install, ".env")) != "YANDEX_TOKEN=t" {
		t.Fatal(".env must stay untouched")
	}
}

func TestApplyUpdateStartsUpdaterAndQuits(t *testing.T) {
	withBuildVersion(t, "1.0.0")
	f := newUpdateFake(t)
	f.rel = update.Release{
		Version: update.Version{Major: 1, Minor: 2, Patch: 0},
		ZipURL:  "https://example.test/rel.zip",
		Digest:  fakeDigest,
	}
	a := f.app(t)
	if _, err := a.CheckUpdate(); err != nil {
		t.Fatal(err)
	}

	if err := a.ApplyUpdate(); err != nil {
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
	if _, statErr := os.Stat(f.workDir()); statErr != nil {
		t.Fatalf("work dir must stay for the updater: %v", statErr)
	}
	if readText(t, filepath.Join(f.install, "app.exe")) != "old-app" {
		t.Fatal("parent must not replace files itself")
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

func TestApplyUpdateChecksumMismatch(t *testing.T) {
	withBuildVersion(t, "1.0.0")
	f := newUpdateFake(t)
	f.rel = update.Release{
		Version: update.Version{Major: 1, Minor: 2, Patch: 0},
		ZipURL:  "https://example.test/rel.zip",
		Digest:  fakeDigest,
	}
	f.digest = strings.Repeat("0", 64)
	a := f.app(t)
	if _, err := a.CheckUpdate(); err != nil {
		t.Fatal(err)
	}

	err := a.ApplyUpdate()
	if err == nil || !strings.Contains(err.Error(), "контрольная сумма") {
		t.Fatalf("err = %v, want checksum failure", err)
	}
	_, downloads, extracts, _, starts, quits := f.counts()
	if downloads != 1 || extracts != 0 {
		t.Fatalf("downloads = %d, extracts = %d, want 1/0", downloads, extracts)
	}
	if starts != 0 || quits != 0 {
		t.Fatalf("starts = %d, quits = %d, want 0/0", starts, quits)
	}
	if _, statErr := os.Stat(f.workDir()); !os.IsNotExist(statErr) {
		t.Fatal("work dir must be removed")
	}
	if readText(t, filepath.Join(f.install, "app.exe")) != "old-app" ||
		readText(t, filepath.Join(f.install, "ffmpeg.exe")) != "old-ffmpeg" {
		t.Fatal("install dir must stay untouched")
	}
}
