package main

import (
	"context"
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/endpoint"

	"picmend/internal/app"
)

// Set by build.ps1. Only the release workflow sets the last two, so only released versions update themselves.
var (
	version   = "0.0.0-dev"
	buildDate string
	updateURL string // manifest.json of the newest release
	// pm:operation.update-key=The public key inside a released PicMend. It accepts a ref:pm:operation.update only if the file was signed with the
	// pm:+=private key, which is a secret of the GitHub repository. Not the same as ref:pm:operation.api-key.
	updateKey string // public key in base64. Only files signed with the private key are installed
)

// addUpdates connects the updater of Wails with the core, which shows the update in the interface.
func addUpdates(wails *application.App, core *app.App) error {
	if updateURL == "" || updateKey == "" {
		return nil
	}
	// Windows cannot delete a running program, so an update leaves the old file here.
	if exe, err := os.Executable(); err == nil {
		old, _ := filepath.Glob(exe + ".old.*")
		for _, f := range old {
			_ = os.Remove(f)
		}
	}
	key, err := base64.StdEncoding.DecodeString(updateKey)
	if err != nil {
		return err
	}
	// Without a client, Wails would stop every download after 30 seconds. The core sets the time limits.
	source, err := endpoint.New(endpoint.Config{URL: updateURL, HTTPClient: &http.Client{}})
	if err != nil {
		return err
	}
	if err := wails.Updater.Init(updater.Config{
		CurrentVersion: version,
		Providers:      []updater.Provider{source},
		PublicKey:      key,
		Window:         updater.WindowNone,
	}); err != nil {
		return err
	}
	wails.Event.On(updater.EventDownloadProgress, func(e *application.CustomEvent) {
		if p, ok := e.Data.(updater.Progress); ok && p.Total > 0 {
			core.SetUpdateProgress(float64(p.Written) / float64(p.Total))
		}
	})
	core.SetUpdater(wailsUpdater{wails.Updater})
	return nil
}

type wailsUpdater struct{ *updater.Updater }

func (w wailsUpdater) Check(ctx context.Context) (string, string, error) {
	release, err := w.Updater.Check(ctx)
	if err != nil || release == nil {
		return "", "", err
	}
	return release.Version, release.Notes, nil
}
func (w wailsUpdater) Download(ctx context.Context) error { return w.DownloadAndInstall(ctx) }
func (w wailsUpdater) Restart() error                     { return w.Updater.Restart(context.Background()) }

// title shows in the title bar which PicMend this is.
func title(b app.Build) string {
	t := "PicMend " + b.Version
	if len(b.Commit) >= 7 {
		t += " · commit " + b.Commit[:7]
		if b.Changed {
			t += " with changes"
		}
	}
	if at, err := time.Parse(time.RFC3339, b.Date); err == nil {
		t += " · built " + at.Local().Format("2 Jan 2006, 15:04")
	}
	return t
}
