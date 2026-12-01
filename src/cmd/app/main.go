// Command app is the YandexMusicDownloader desktop entry point.
package main

import (
	"log"
	"os"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"yamdl/frontend"
	"yamdl/internal/applog"
	"yamdl/internal/ui"
	"yamdl/internal/update"
)

func main() {
	// Swap mode runs before the log and the window, so the journal stays
	// closed and a second window does not appear.
	if handled, err := update.RunSwapMode(os.Args, startUpdatedExe); handled {
		if err != nil {
			log.Fatal(err)
		}
		return
	}
	// The updater cannot delete its own copy, so the leftovers of the last
	// update are removed here, once the window is about to open.
	update.SweepTemp(os.TempDir(), time.Hour)

	// Open the diagnostic log before anything else, so startup errors
	// found before the window exists still reach the file.
	appLog, logErr := applog.OpenDefault(applog.MaxBytes)
	app := ui.NewApp()
	if logErr != nil {
		app.SetLogFileError(logErr)
	} else {
		defer appLog.Close()
		app.SetLogFile(appLog)
	}

	assets, err := frontend.Assets()
	if err != nil {
		fatal(appLog, "assets: "+err.Error(), err)
	}
	width, height := app.InitialSize()
	if err := wails.Run(&options.App{
		Title:            "YandexMusicDownloader",
		Width:            width,
		Height:           height,
		MinWidth:         ui.MinWindowWidth,
		MinHeight:        ui.MinWindowHeight,
		StartHidden:      true,
		BackgroundColour: &options.RGBA{R: 18, G: 16, B: 15, A: 255},
		Windows:          &windows.Options{Theme: windows.Dark},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup:     app.Startup,
		OnDomReady:    app.DomReady,
		OnBeforeClose: app.BeforeClose,
		Bind:          []any{app},
	}); err != nil {
		fatal(appLog, "wails: "+err.Error(), err)
	}
}

func startUpdatedExe(exe string) error {
	return update.Launch(exe)
}

// fatal writes the last error to the diagnostic log (when open) and then
// exits; the window may not exist yet.
func fatal(l *applog.Logger, msg string, err error) {
	if l != nil {
		_ = l.Write(msg, "error")
	}
	log.Fatal(err)
}
