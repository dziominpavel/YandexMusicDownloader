package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"yamdl/internal/applog"
	"yamdl/internal/update"
)

// TestStartupLogsUpdateFailure covers the marker the updater leaves behind:
// the window is the only place the user can learn that the swap failed.
func TestStartupLogsUpdateFailure(t *testing.T) {
	dir := t.TempDir()
	if err := update.WriteFailure(dir, "нет права на запись"); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var lines []string
	a := &App{logSink: func(text, kind string) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, kind+": "+text)
	}}
	a.exeDirHook = func() (string, error) { return dir, nil }
	logPath := filepath.Join(t.TempDir(), "app.log")
	logger, logErr := applog.Open(logPath, applog.MaxBytes)
	if logErr != nil {
		t.Fatal(logErr)
	}
	defer logger.Close()
	a.SetLogFile(logger)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.Startup(ctx)

	want := "error: обновление не удалось: нет права на запись"
	deadline := time.After(2 * time.Second)
	for {
		mu.Lock()
		found := false
		for _, line := range lines {
			if line == want {
				found = true
			}
		}
		mu.Unlock()
		if found {
			break
		}
		select {
		case <-deadline:
			mu.Lock()
			t.Fatalf("no update failure line, got %v", lines)
			mu.Unlock()
		case <-time.After(10 * time.Millisecond):
		}
	}

	if _, err := update.ReadFailure(dir); err != nil {
		t.Fatal(err)
	}
	// The reason also lands in the diagnostic log next to the application.
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "обновление не удалось: нет права на запись") {
		t.Fatalf("app.log = %q, want the failure reason", raw)
	}
}
