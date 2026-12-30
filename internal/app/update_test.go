package app

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

type fakeUpdater struct {
	version   string
	err       error
	downloads int
	restarted chan bool
	during    func()
}

func (f *fakeUpdater) Check(context.Context) (string, string, error) {
	return f.version, "Notes", f.err
}
func (f *fakeUpdater) Download(context.Context) error {
	f.downloads++
	if f.during != nil {
		f.during()
	}
	return f.err
}
func (f *fakeUpdater) Restart() error { f.restarted <- true; return nil }

func waitUpdate(t *testing.T, a *App, state string) Update {
	t.Helper()
	for range 2000 {
		if u := a.State().Update; u.State == state {
			return u
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("update is %+v, not %q", a.State().Update, state)
	return Update{}
}

func TestUpdateNeverInterruptsARun(t *testing.T) {
	f := &fakeProvider{block: true}
	a, dir := setup(t, f)
	if a.CheckUpdate(false) == nil || a.InstallUpdate() == nil {
		t.Fatal("a build without updates tried to update")
	}
	savePhoto(t, filepath.Join(dir, "x.jpg"), false)
	a.AddPaths([]string{filepath.Join(dir, "x.jpg")})
	order := Order{PhotoIDs: []string{a.State().Photos[0].ID}, ModelIDs: []string{nano}}
	start := func() {
		if err := a.Start(order); err != nil {
			t.Error(err)
		}
	}

	u := &fakeUpdater{version: "1.1.0", restarted: make(chan bool, 1)}
	a.SetUpdater(u)
	if up := waitUpdate(t, a, "available"); up.Version != "1.1.0" || up.Notes != "Notes" {
		t.Fatalf("%+v", up)
	}
	start()
	if a.InstallUpdate() == nil {
		t.Fatal("update started during a run")
	}
	a.Stop()
	a.Wait()

	// A run that starts during the download wins. The restart waits for the user.
	u.during = start
	if err := a.InstallUpdate(); err != nil {
		t.Fatal(err)
	}
	waitUpdate(t, a, "ready")
	a.Stop()
	a.Wait()
	if err := a.InstallUpdate(); err != nil {
		t.Fatal(err)
	}
	<-u.restarted
	if u.downloads != 1 {
		t.Fatalf("%d downloads", u.downloads)
	}
	if a.Start(order) == nil {
		t.Fatal("run started during the restart")
	}
}

func TestUpdateCheck(t *testing.T) {
	a, _ := setup(t, &fakeProvider{})
	off := false
	if err := a.ChangeSettings(SettingsChange{CheckUpdates: &off}); err != nil {
		t.Fatal(err)
	}
	a.SetUpdater(&fakeUpdater{err: errors.New("offline")})
	if up := a.State().Update; up.State != "idle" {
		t.Fatalf("looked for an update although it is turned off: %+v", up)
	}
	_ = a.CheckUpdate(true)
	waitUpdate(t, a, "idle") // no error for a check that nobody asked for
	_ = a.CheckUpdate(false)
	if up := waitUpdate(t, a, "failed"); up.Error == "" {
		t.Fatal("no reason")
	}
}
