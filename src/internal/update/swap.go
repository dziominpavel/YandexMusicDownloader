package update

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Swap replaces app.exe and ffmpeg.exe in install with the staged copies.
// If the second file does not land or the new build does not start, both
// files are restored from .bak and the previous build is started.
// The stage directory and any .bak files are removed on every path.
func Swap(install, stage string, start func(string) error) error {
	defer os.RemoveAll(stage)

	appDst := filepath.Join(install, AppExeName)
	ffmpegDst := filepath.Join(install, FFmpegExeName)

	err := swapFile(appDst, filepath.Join(stage, AppExeName))
	if err == nil {
		err = swapFile(ffmpegDst, filepath.Join(stage, FFmpegExeName))
	}
	if err == nil {
		err = start(appDst)
	}
	if err != nil {
		// One recovery block for both steps: restore the pair, then bring the
		// previous build back. The caller wraps the reason for the user.
		_ = restoreBak(appDst)
		_ = restoreBak(ffmpegDst)
		_ = start(appDst)
		return err
	}
	_ = os.Remove(bakPath(appDst))
	_ = os.Remove(bakPath(ffmpegDst))
	return nil
}

func bakPath(dst string) string {
	return dst + ".bak"
}

// swapFile moves dst aside and puts src in its place; Swap owns the rollback.
func swapFile(dst, src string) error {
	if err := renameForSwap(dst); err != nil {
		return err
	}
	return CopyFile(src, dst)
}

// restoreBak returns the previous build to dst.
// The .bak check comes first on purpose: when the rename never happened there
// is nothing to restore, and removing dst would delete a working app.exe.
func restoreBak(dst string) error {
	bak := bakPath(dst)
	if _, err := os.Stat(bak); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := os.Remove(dst); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(bak, dst); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

var (
	swapRetryPause = 50 * time.Millisecond
	// A closed window is not the only holder: the queue may still be finishing
	// a conversion, and Defender scans the freshly written exe. Waiting is free
	// here because the window is already gone.
	swapRetryLimit = 15 * time.Second
)

// renameForSwap moves dst aside. A running executable cannot be renamed until
// the process releases it, so a sharing violation is retried until the limit.
func renameForSwap(dst string) error {
	bak := bakPath(dst)
	deadline := time.Now().Add(swapRetryLimit)
	for {
		err := os.Rename(dst, bak)
		if err == nil || !renameBusy(err) || !time.Now().Before(deadline) {
			return err
		}
		time.Sleep(swapRetryPause)
	}
}

func renameBusy(err error) bool {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	// ERROR_SHARING_VIOLATION (32) and ERROR_LOCK_VIOLATION (33).
	// The stdlib syscall package does not export these names.
	return errno == 32 || errno == 33
}

// writeStream copies src into dst with the given mode and removes a partial
// dst when anything fails. It returns the number of bytes written.
func writeStream(dst string, src io.Reader, mode os.FileMode) (int64, error) {
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return 0, err
	}
	n, copyErr := io.Copy(out, src)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		os.Remove(dst)
		if copyErr != nil {
			return 0, copyErr
		}
		return 0, closeErr
	}
	return n, nil
}

// CopyFile streams src into dst and removes a partial dst on failure.
func CopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	_, err = writeStream(dst, in, 0o755)
	return err
}
