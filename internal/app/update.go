package app

import (
	"context"
	"errors"
	"runtime/debug"
	"time"
)

// Build says which PicMend this is.
// pm:operation.app-version=The version of PicMend itself, such as 1.2.3, shown with commit and build date. Not the same as ref:pm:photos.version.
type Build struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`  // empty if it was not built from Git
	Changed bool   `json:"changed"` // built with changes that are not in the commit
	Date    string `json:"date"`    // RFC 3339, empty if unknown
}

// BuildInfo adds the commit, which Go itself writes into the program.
func BuildInfo(version, date string) Build {
	b := Build{Version: version, Date: date}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				b.Commit = s.Value
			case "vcs.modified":
				b.Changed = s.Value == "true"
			}
		}
	}
	return b
}

// Updater finds, checks and installs a new version. It is set by the window.
type Updater interface {
	// Check returns an empty version if there is nothing newer.
	Check(ctx context.Context) (version, notes string, err error)
	Download(ctx context.Context) error
	// Restart closes PicMend and starts the new version.
	Restart() error
}

// Update is the state of the search for a new version.
// pm:operation.update=A newer ref:pm:operation.app-version from the newest GitHub release. Only released versions look for it, and it is installed
// pm:+=only when the user wants it, never during a ref:pm:runs.run.
type Update struct {
	State    string  `json:"state"` // "" = no updates in this build, idle, checking, current, available, downloading, ready, restarting, failed
	Version  string  `json:"version"`
	Notes    string  `json:"notes"`
	Progress float64 `json:"progress"`
	Error    string  `json:"error"`
}

var errNoUpdates = errors.New("This PicMend was not built by a release, so it cannot update itself.")

// SetUpdater turns updates on and, if the user wants it, looks for one right away.
func (a *App) SetUpdater(u Updater) {
	a.mu.Lock()
	a.updater, a.update.State = u, "idle"
	a.mu.Unlock()
	if !a.store.Config().NoUpdateCheck {
		_ = a.CheckUpdate(true)
	}
}

// CheckUpdate looks for a new version in the background. A quiet check hides a failure, for example without internet.
func (a *App) CheckUpdate(quiet bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.updater == nil {
		return errNoUpdates
	}
	switch a.update.State {
	case "checking", "downloading", "ready", "restarting":
		return nil
	}
	a.update = Update{State: "checking"}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		version, notes, err := a.updater.Check(ctx)
		up := Update{State: "current"}
		switch {
		case err != nil && quiet:
			up.State = "idle"
		case err != nil:
			up = Update{State: "failed", Error: "GitHub did not answer as expected. Check the internet connection or try again later."}
		case version != "":
			up = Update{State: "available", Version: version, Notes: notes}
		}
		a.mu.Lock()
		a.update = up
		a.mu.Unlock()
	}()
	return nil
}

// InstallUpdate downloads the version that was found and restarts PicMend. It never interrupts a run, because runs cost money.
func (a *App) InstallUpdate() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case a.updater == nil:
		return errNoUpdates
	case a.update.State == "downloading" || a.update.State == "restarting":
		return nil
	case a.update.Version == "":
		return errors.New("There is no new version to install.")
	case a.run != nil && a.run.active:
		return errors.New("A run is still active. Update when it is finished.")
	}
	downloaded := a.update.State == "ready"
	a.update.State, a.update.Error = "downloading", ""
	go func() {
		if !downloaded {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
			defer cancel()
			if err := a.updater.Download(ctx); err != nil {
				a.updateFailed(err)
				return
			}
		}
		a.mu.Lock()
		if a.run != nil && a.run.active {
			// The user started a run during the download.
			a.update.State = "ready"
			a.mu.Unlock()
			return
		}
		a.update.State = "restarting" // from here on, Start refuses
		a.mu.Unlock()
		if err := a.updater.Restart(); err != nil {
			a.updateFailed(err)
		}
	}()
	return nil
}

func (a *App) updateFailed(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.update.State, a.update.Error = "failed", "The update was not installed: "+err.Error()
}

// SetUpdateProgress is called while the new version is downloaded.
func (a *App) SetUpdateProgress(progress float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.update.Progress = min(1, max(0, progress))
}
