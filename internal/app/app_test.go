package app

import (
	"context"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"picmend/internal/catalog"
	"picmend/internal/imaging"
	"picmend/internal/provider"
	"picmend/internal/store"
)

type fakeProvider struct {
	runs  atomic.Int32
	block bool
	err   error
	cost  float64
	mu    sync.Mutex
	last  provider.Request
}

func (f *fakeProvider) Check(context.Context, catalog.Model) error { return f.err }
func (f *fakeProvider) Run(ctx context.Context, r provider.Request) (provider.Result, error) {
	f.runs.Add(1)
	f.mu.Lock()
	f.last = r
	f.mu.Unlock()
	if f.block {
		<-ctx.Done()
		return provider.Result{}, ctx.Err()
	}
	if f.err != nil {
		return provider.Result{}, f.err
	}
	return provider.Result{Image: r.JPEG, CostUSD: f.cost, RemoteID: "x"}, nil
}

func savePhoto(t *testing.T, path string, gray bool) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 300, 200))
	for y := range 200 {
		for x := range 300 {
			c := color.RGBA{uint8(x * 255 / 300), uint8(y * 255 / 200), uint8((x + y) / 2), 255}
			if gray {
				c = color.RGBA{uint8(x / 2), uint8(x / 2), uint8(x / 2), 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	data, err := imaging.EncodeJPEG(img, 92)
	if err == nil {
		err = os.WriteFile(path, data, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T, f *fakeProvider) (*App, string) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	a := New(s)
	a.NewProvider = func(string, store.Config) (provider.Provider, error) { return f, nil }
	rk, ok := "r8_x", "sk-x"
	if err := a.ChangeSettings(SettingsChange{ReplicateKey: &rk, OpenAIKey: &ok}); err != nil {
		t.Fatal(err)
	}
	return a, t.TempDir()
}

const nano, flux, sun = "google/nano-banana-2.1", "black-forest-labs/flux-3.1-image", "openai/gpt-image-2.6-sunburst"

func exists(t *testing.T, parts ...string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(parts...)); err != nil {
		t.Errorf("missing file: %v", err)
	}
}

func TestRunNamesDetailsAndNeverPayTwice(t *testing.T) {
	f := &fakeProvider{}
	a, dir := setup(t, f)
	savePhoto(t, filepath.Join(dir, "a b.jpg"), false)
	savePhoto(t, filepath.Join(dir, "a b_google_nano-banana-2.1_v1.jpg"), false) // from an earlier script
	if r := a.AddPaths([]string{dir}); r.Added != 1 || r.Results != 1 {
		t.Fatalf("%+v", r)
	}
	id := a.State().Photos[0].ID
	o := Order{PhotoIDs: []string{id}, ModelIDs: []string{nano, flux}, SceneID: "purple", Details: true}
	if p := a.Plan(o); p.Jobs != 2 || p.CostUSD != 0.13 || p.Blocked != "" {
		t.Fatalf("%+v", p)
	}
	if err := a.Start(o); err != nil {
		t.Fatal(err)
	}
	a.Wait()
	exists(t, dir, "a b_google_nano-banana-2.1_v2.jpg")
	exists(t, dir, "a b_google_nano-banana-2.1_v2_original-details.jpg")
	exists(t, dir, "a b_black-forest-labs_flux-3.1-image_v1_original-details.jpg")
	st := a.State()
	if n := len(st.Photos[0].Versions); n != 5 {
		t.Fatalf("%d versions", n)
	}
	if st.SpentUSD != 0.13 {
		t.Fatalf("spent %v", st.SpentUSD)
	}
	if p := a.Plan(o); p.Jobs != 0 || p.Skipped != 2 {
		t.Fatalf("would pay twice: %+v", p)
	}
	o.Note = "new hint"
	if p := a.Plan(o); p.Jobs != 2 {
		t.Fatalf("a new prompt must run again: %+v", p)
	}
	o.Note, o.Again = "", true
	if p := a.Plan(o); p.Jobs != 2 {
		t.Fatalf("again: %+v", p)
	}
	// After a restart everything is still known.
	s, err := store.Open(a.store.Dir)
	if err != nil {
		t.Fatal(err)
	}
	b := New(s)
	b.AddPaths([]string{dir})
	o.Again = false
	if p := b.Plan(o); p.Skipped != 2 {
		t.Fatalf("after restart: %+v", p)
	}
}

func TestBudget(t *testing.T) {
	f := &fakeProvider{cost: 0.5} // much more expensive than the forecast
	a, dir := setup(t, f)
	for _, n := range []string{"1", "2", "3", "4"} {
		savePhoto(t, filepath.Join(dir, n+".jpg"), false)
	}
	a.AddPaths([]string{dir})
	var ids []string
	for _, p := range a.State().Photos {
		ids = append(ids, p.ID)
	}
	o := Order{PhotoIDs: ids, ModelIDs: []string{sun}, SceneID: "good"}
	low := 0.1
	a.ChangeSettings(SettingsChange{RunLimitUSD: &low})
	if err := a.Start(o); err == nil || f.runs.Load() != 0 {
		t.Fatal("started above the limit")
	}
	limit, one := 1.0, 1
	a.ChangeSettings(SettingsChange{RunLimitUSD: &limit, Parallel: &one})
	if err := a.Start(o); err != nil {
		t.Fatal(err)
	}
	a.Wait()
	if n := f.runs.Load(); n > 2 {
		t.Fatalf("%d jobs ran, the real costs allow only 2", n)
	}
	last := a.State().Run.Jobs[3]
	if last.Status != "skipped" || !strings.Contains(last.Error, "budget") {
		t.Fatalf("%+v", last)
	}
	month := 0.6
	a.ChangeSettings(SettingsChange{MonthLimitUSD: &month})
	if p := a.Plan(o); !strings.Contains(p.Blocked, "this month") {
		t.Fatalf("%+v", p)
	}
}

func TestStop(t *testing.T) {
	f := &fakeProvider{block: true}
	a, dir := setup(t, f)
	savePhoto(t, filepath.Join(dir, "x.jpg"), false)
	a.AddPaths([]string{filepath.Join(dir, "x.jpg")})
	one := 1
	a.ChangeSettings(SettingsChange{Parallel: &one})
	o := Order{PhotoIDs: []string{a.State().Photos[0].ID}, ModelIDs: []string{nano, flux}}
	if err := a.Start(o); err != nil {
		t.Fatal(err)
	}
	for f.runs.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	if err := a.Start(o); err == nil {
		t.Fatal("second run started")
	}
	st := a.State().Run
	if !st.Active || st.Left <= 0 || st.Progress >= 1 {
		t.Fatalf("%+v", st)
	}
	a.Stop()
	a.Wait()
	for _, j := range a.State().Run.Jobs {
		if j.Status != "stopped" || j.CostUSD != 0 {
			t.Fatalf("%+v", j)
		}
	}
}

func TestWrongKeySkipsTheRest(t *testing.T) {
	f := &fakeProvider{err: errors.New("Replicate rejected the key. Check it in the settings.")}
	a, dir := setup(t, f)
	for _, n := range []string{"1", "2", "3"} {
		savePhoto(t, filepath.Join(dir, n+".jpg"), false)
	}
	a.AddPaths([]string{dir})
	var ids []string
	for _, p := range a.State().Photos {
		ids = append(ids, p.ID)
	}
	one := 1
	a.ChangeSettings(SettingsChange{Parallel: &one})
	if err := a.Start(Order{PhotoIDs: ids, ModelIDs: []string{nano, flux}}); err != nil {
		t.Fatal(err)
	}
	a.Wait()
	if n := f.runs.Load(); n > 2 {
		t.Fatalf("%d tries with a wrong key", n)
	}
}

func TestColorizePickedVersion(t *testing.T) {
	f := &fakeProvider{}
	a, dir := setup(t, f)
	savePhoto(t, filepath.Join(dir, "w.jpg"), true)
	savePhoto(t, filepath.Join(dir, "w_google_nano-banana-pro_v2.jpg"), true)
	a.AddPaths([]string{dir})
	p := a.State().Photos[0]
	if !p.BlackAndWhite {
		t.Fatal("not recognized as black and white")
	}
	if err := a.PickVersion(p.ID, p.Versions[0].ID); err != nil {
		t.Fatal(err)
	}
	o := Order{PhotoIDs: []string{p.ID}, ModelIDs: []string{"piddnad/ddcolor", "sczhou/codeformer"}, Mode: catalog.Colorize, UsePicked: true, Details: true}
	if err := a.Start(o); err != nil {
		t.Fatal(err)
	}
	a.Wait()
	exists(t, dir, "w_google_nano-banana-pro_v2_colorized_piddnad_ddcolor_c1_original-details.jpg")
	if f.runs.Load() != 1 {
		t.Fatal("a model that cannot colorize was used")
	}
	for _, v := range a.State().Photos[0].Versions {
		if v.Kind == "colorized" && v.Label != "DDColor c1 from Nano Banana Pro v2" {
			t.Errorf("label %q", v.Label)
		}
	}
}

func TestCheckKey(t *testing.T) {
	f := &fakeProvider{}
	a, _ := setup(t, f)
	var used []string
	a.NewProvider = func(_ string, c store.Config) (provider.Provider, error) {
		used = append(used, c.ReplicateKey+" "+c.OpenAIKey)
		return f, nil
	}
	if err := errors.Join(a.CheckKey("replicate", " r8_new "), a.CheckKey("openai", "")); err != nil {
		t.Fatal(err)
	}
	if a.CheckKey("replicate", "sk-wrong-field") == nil || len(used) != 2 {
		t.Fatal("a key of another provider was used")
	}
	if used[0] != "r8_new sk-x" || used[1] != "r8_x sk-x" {
		t.Fatalf("tested %q", used)
	}
	if a.CheckKey("other", "") == nil {
		t.Fatal("an unknown provider was accepted")
	}
	if a.store.Config().ReplicateKey != "r8_x" {
		t.Fatal("a test must not save the key")
	}
	f.err = errors.New("rejected")
	if a.CheckKey("openai", "") == nil {
		t.Fatal("a rejected key was accepted")
	}
}

func TestScreenshot(t *testing.T) {
	a, _ := setup(t, &fakeProvider{})
	if _, err := a.Screenshot(); err == nil {
		t.Fatal("a screenshot without a window")
	}
	a.Capture = func() (image.Image, error) { return image.NewGray(image.Rect(0, 0, 30, 20)), nil }
	path, err := a.Screenshot()
	if err != nil {
		t.Fatal(err)
	}
	exists(t, path)
	if filepath.Dir(path) != filepath.Join(a.store.Dir, "screenshots") {
		t.Fatal(path)
	}
}

func TestGeneralSceneFitsBlackAndWhite(t *testing.T) {
	a, dir := setup(t, &fakeProvider{})
	savePhoto(t, filepath.Join(dir, "g.jpg"), true)
	a.AddPaths([]string{dir})
	o := Order{PhotoIDs: []string{a.State().Photos[0].ID}, ModelIDs: []string{flux}}
	for scene, warns := range map[string]bool{"general": false, "purple": true} {
		o.SceneID = scene
		if p := a.Plan(o); strings.Contains(strings.Join(p.Warnings, " "), "Black and white") != warns {
			t.Errorf("%s: %q", scene, p.Warnings)
		}
	}
}

func TestPhotoListIsSaved(t *testing.T) {
	a, dir := setup(t, &fakeProvider{})
	usb := filepath.Join(dir, "usb")
	_ = os.Mkdir(usb, 0o755)
	one, two, three := filepath.Join(dir, "1.jpg"), filepath.Join(dir, "2.jpg"), filepath.Join(usb, "3.jpg")
	for _, p := range []string{one, two, three} {
		savePhoto(t, p, false)
	}
	a.AddPaths([]string{one, two, three})
	restart := func(want ...string) *App {
		t.Helper()
		s, err := store.Open(a.store.Dir)
		if err != nil {
			t.Fatal(err)
		}
		b := New(s)
		b.Restore()
		var got []string
		for _, p := range b.State().Photos {
			got = append(got, p.Name)
			if !p.Restored {
				t.Errorf("%s would be selected like a new photo", p.Name)
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%v, want %v", got, want)
		}
		return b
	}
	b := restart("1.jpg", "2.jpg", "3.jpg")
	if err := b.RemovePhotos([]string{b.State().Photos[0].ID}); err != nil {
		t.Fatal(err)
	}
	exists(t, one)
	restart("2.jpg", "3.jpg")
	// A deleted photo is forgotten, one on a missing drive comes back.
	_ = os.Remove(two)
	if err := os.Rename(usb, usb+"-away"); err != nil {
		t.Fatal(err)
	}
	restart()
	_ = os.Rename(usb+"-away", usb)
	savePhoto(t, two, false)
	b = restart("3.jpg")
	if err := b.ClearPhotos(); err != nil {
		t.Fatal(err)
	}
	restart()
	// Without a saved list, it starts with the photos that were processed before.
	_ = a.store.Add(store.Entry{Photo: two, Status: "done"})
	_ = a.store.Add(store.Entry{Photo: one, Status: "failed"})
	restart()
	_ = os.Remove(filepath.Join(a.store.Dir, "photos.json"))
	restart("2.jpg")
}

func TestChangePrompts(t *testing.T) {
	a, _ := setup(t, &fakeProvider{})
	change := func(id, text string) error {
		return a.ChangeSettings(SettingsChange{Prompts: map[string]string{id: text}})
	}
	prompt := func(mode catalog.Mode) string { return a.Plan(Order{Mode: mode, SceneID: "bw", Note: "N"}).Prompt }
	restore, colorize := prompt(catalog.Restore), prompt(catalog.Colorize)
	if !strings.Contains(restore, "in its original tone") || strings.Contains(restore, catalog.KindMark) {
		t.Fatal(restore)
	}
	for id, bad := range map[string]string{"restore": "no mark", "bw": "  ", "unknown": "x"} {
		if change(id, bad) == nil {
			t.Errorf("%s accepted %q", id, bad)
		}
	}
	for _, c := range [][2]string{{"restore", "R: {kind}"}, {"bw", "K"}, {"colorize", "C"}} {
		if err := change(c[0], c[1]); err != nil {
			t.Fatal(err)
		}
	}
	if r, c := prompt(catalog.Restore), prompt(catalog.Colorize); r != "R: K\n\nAbout this photo: N" || !strings.HasPrefix(c, "C\n\n") {
		t.Fatalf("%q %q", r, c)
	}
	// The original text resets a prompt, so results that were already paid for are found again.
	st := a.State()
	for _, s := range append(st.Rules, st.Scenes...) {
		if err := change(s.ID, s.Original); err != nil {
			t.Fatal(err)
		}
	}
	if prompt(catalog.Restore) != restore || prompt(catalog.Colorize) != colorize || len(a.store.Config().Prompts) != 0 {
		t.Fatal("reset failed")
	}
}

func TestStateHasNoKeys(t *testing.T) {
	a, _ := setup(t, &fakeProvider{})
	w := &strings.Builder{}
	reply(recorder{w}, a.State(), nil)
	if s := w.String(); strings.Contains(s, "r8_x") || strings.Contains(s, "sk-x") {
		t.Fatal("the state contains a key")
	}
}

func TestParseVersion(t *testing.T) {
	for in, want := range map[string]string{
		"google_nano-banana-pro_v2":                            "restored|Nano Banana Pro v2|false",
		"google_nano-banana-pro":                               "restored|Nano Banana Pro|false",
		"openai_gpt-image-2.6-sunburst_v2_original-details":    "restored|GPT Image Sunburst v2|true",
		"openai_gpt-image-2.6-sunburst_v2_faces-corrected":     "restored|GPT Image Sunburst v2 faces-corrected|false",
		"colorized_piddnad_ddcolor_c1":                         "colorized|DDColor c1|false",
		"black-forest-labs_flux-3.1-image_v2_original-details": "restored|FLUX 3.1 v2|true",
	} {
		v, ok := parseVersion(in)
		got := v.Kind + "|" + v.Label + "|" + map[bool]string{true: "true", false: "false"}[v.Details]
		if !ok || got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
	if _, ok := parseVersion("copy"); ok {
		t.Error("an ordinary copy was taken for a result")
	}
}

func TestProgressNeverFinishesEarly(t *testing.T) {
	last := 0.0
	for s := 0.0; s < 600; s++ {
		p := progress(s, 30)
		if p < last || p >= 0.99 {
			t.Fatalf("%v s: %v after %v", s, p, last)
		}
		last = p
	}
}

func TestOnlyProviderPagesOpen(t *testing.T) {
	for _, s := range []string{"https://replicate.com/account/api-tokens", "https://platform.openai.com/api-keys", "https://openai.com/policies/usage-policies/"} {
		if !isProviderPage(s) {
			t.Errorf("%s must open", s)
		}
	}
	for _, s := range []string{"", "calc.exe", `C:\Windows\notepad.exe`, "file:///C:/x.exe", "http://replicate.com", "https://replicate.com.evil.example", "https://replicate.com@example.org/", "https://evil.example/replicate.com"} {
		if isProviderPage(s) {
			t.Errorf("%s must not open", s)
		}
	}
}
