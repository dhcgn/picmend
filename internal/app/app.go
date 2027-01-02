package app

import (
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"picmend/internal/catalog"
	"picmend/internal/provider"
	"picmend/internal/store"
)

// Notice is a short message for the user.
type Notice struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
}

// App is the whole program without a window.
type App struct {
	store *store.Store

	// Pick opens a file or folder dialog. It is set by the window.
	Pick func(folder bool) ([]string, error)
	// Open shows a web page in the user's browser. It is set by the window.
	Open func(url string) error
	// Capture takes a picture of the window. It is set by the window.
	Capture func() (image.Image, error)
	// NewProvider can be replaced for tests and the demo mode.
	NewProvider func(name string, c store.Config) (provider.Provider, error)

	// Build is shown in the settings.
	Build Build

	mu      sync.Mutex
	photos  []*Photo
	loading bool
	run     *run
	notice  Notice
	thumbs  thumbCache
	updater Updater
	update  Update
}

// New returns an app that uses the given storage.
func New(s *store.Store) *App {
	return &App{store: s, NewProvider: realProvider}
}

func realProvider(name string, c store.Config) (provider.Provider, error) {
	switch {
	case name == "replicate" && c.ReplicateKey != "":
		return provider.NewReplicate(c.ReplicateKey), nil
	case name == "openai" && c.OpenAIKey != "":
		return provider.NewOpenAI(c.OpenAIKey), nil
	case name == "openai":
		return nil, errors.New("The OpenAI key is missing. Add it in the settings.")
	}
	return nil, errors.New("The Replicate token is missing. Add it in the settings.")
}

// ModelState is a model with current price and time.
type ModelState struct {
	catalog.Model
	HasKey bool `json:"hasKey"`
}

// Settings are the settings without the keys themselves.
type Settings struct {
	HasReplicateKey bool    `json:"hasReplicateKey"`
	HasOpenAIKey    bool    `json:"hasOpenAiKey"`
	RunLimitUSD     float64 `json:"runLimitUsd"`
	MonthLimitUSD   float64 `json:"monthLimitUsd"`
	Parallel        int     `json:"parallel"`
	CheckUpdates    bool    `json:"checkUpdates"`
	Folder          string  `json:"folder"`
}

// State is everything the interface shows.
type State struct {
	Photos   []*Photo        `json:"photos"`
	Loading  bool            `json:"loading"` // the saved list is still being opened
	Models   []ModelState    `json:"models"`
	Scenes   []catalog.Scene `json:"scenes"`
	Rules    []catalog.Scene `json:"rules"` // the complete prompts around the scenes
	Settings Settings        `json:"settings"`
	SpentUSD float64         `json:"spentUsd"`
	Run      *RunState       `json:"run"`
	Notice   Notice          `json:"notice"`
	Build    Build           `json:"build"`
	Update   Update          `json:"update"`
}

// State returns a copy of the current state.
func (a *App) State() State {
	c := a.store.Config()
	st := State{
		Models: a.models(c), Scenes: scenes(c), Rules: withChanges(catalog.Rules(), c), SpentUSD: a.store.SpentThisMonth(time.Now()),
		Settings: Settings{
			HasReplicateKey: c.ReplicateKey != "", HasOpenAIKey: c.OpenAIKey != "",
			RunLimitUSD: c.RunLimitUSD, MonthLimitUSD: c.MonthLimitUSD, Parallel: c.Parallel, CheckUpdates: !c.NoUpdateCheck, Folder: a.store.Dir,
		},
		Build: a.Build,
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	st.Photos = make([]*Photo, len(a.photos))
	for i, p := range a.photos {
		cp := *p
		st.Photos[i] = &cp
	}
	st.Notice, st.Loading, st.Update = a.notice, a.loading, a.update
	if a.run != nil {
		st.Run = a.run.state(time.Now())
	}
	return st
}

func (a *App) models(c store.Config) []ModelState {
	var out []ModelState
	for _, m := range catalog.Models() {
		if price, ok := c.Prices[m.ID]; ok {
			m.PriceUSD = price
		}
		m.Seconds = a.store.Seconds(m.ID, m.Seconds)
		out = append(out, ModelState{m, m.Provider == "replicate" && c.ReplicateKey != "" || m.Provider == "openai" && c.OpenAIKey != ""})
	}
	return out
}

func scenes(c store.Config) []catalog.Scene {
	out := withChanges(catalog.Scenes(), c)
	for _, s := range c.Scenes {
		s.Custom = true
		out = append(out, s)
	}
	return out
}

// withChanges puts the user's texts in place of the built-in ones and keeps the originals for a reset.
func withChanges(list []catalog.Scene, c store.Config) []catalog.Scene {
	for i := range list {
		list[i].Original = list[i].Text
		if text := c.Prompts[list[i].ID]; text != "" {
			list[i].Text = text
		}
	}
	return list
}

// SettingsChange has only the values that should change.
type SettingsChange struct {
	ReplicateKey  *string            `json:"replicateKey"`
	OpenAIKey     *string            `json:"openAiKey"`
	RunLimitUSD   *float64           `json:"runLimitUsd"`
	MonthLimitUSD *float64           `json:"monthLimitUsd"`
	Parallel      *int               `json:"parallel"`
	CheckUpdates  *bool              `json:"checkUpdates"`
	Prices        map[string]float64 `json:"prices"`
	Scenes        *[]catalog.Scene   `json:"scenes"`
	Prompts       map[string]string  `json:"prompts"` // built-in prompts by ID, the original text resets one
}

// ChangeSettings checks and saves settings.
func (a *App) ChangeSettings(ch SettingsChange) error {
	return a.store.Update(func(c *store.Config) error {
		if ch.ReplicateKey != nil {
			k, err := cleanKey("replicate", *ch.ReplicateKey)
			if err != nil {
				return err
			}
			c.ReplicateKey = k
		}
		if ch.OpenAIKey != nil {
			k, err := cleanKey("openai", *ch.OpenAIKey)
			if err != nil {
				return err
			}
			c.OpenAIKey = k
		}
		for _, x := range []struct {
			from *float64
			to   *float64
		}{{ch.RunLimitUSD, &c.RunLimitUSD}, {ch.MonthLimitUSD, &c.MonthLimitUSD}} {
			if x.from != nil {
				if !(*x.from >= 0) || math.IsInf(*x.from, 0) {
					return errors.New("A budget must be 0 or more.")
				}
				*x.to = *x.from
			}
		}
		if ch.Parallel != nil {
			c.Parallel = min(8, max(1, *ch.Parallel))
		}
		if ch.CheckUpdates != nil {
			c.NoUpdateCheck = !*ch.CheckUpdates
		}
		for id, price := range ch.Prices {
			if _, ok := modelByID(id); !ok || !(price >= 0) || math.IsInf(price, 0) {
				return errors.New("A price must be 0 or more.")
			}
			c.Prices[id] = price
		}
		if ch.Scenes != nil {
			c.Scenes = nil
			for i, s := range *ch.Scenes {
				s.Label, s.Text, s.Original = strings.TrimSpace(s.Label), strings.TrimSpace(s.Text), ""
				if s.Label == "" || s.Text == "" {
					return errors.New("Your own kind of photo needs a name and a text.")
				}
				if !strings.HasPrefix(s.ID, "custom-") {
					s.ID = fmt.Sprintf("custom-%d-%d", time.Now().UnixMilli(), i)
				}
				c.Scenes = append(c.Scenes, s)
			}
		}
		builtIn := append(catalog.Rules(), catalog.Scenes()...)
		for id, text := range ch.Prompts {
			i := slices.IndexFunc(builtIn, func(s catalog.Scene) bool { return s.ID == id })
			text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
			switch {
			case i < 0:
				return errors.New("This prompt does not exist.")
			case text == "":
				return fmt.Errorf("The prompt \"%s\" is empty.", builtIn[i].Label)
			case id == "restore" && !strings.Contains(text, catalog.KindMark):
				return fmt.Errorf("The prompt \"%s\" needs %s. The text of the chosen kind of photo goes there.", builtIn[i].Label, catalog.KindMark)
			case text == builtIn[i].Text:
				delete(c.Prompts, id)
			default:
				if c.Prompts == nil {
					c.Prompts = map[string]string{}
				}
				c.Prompts[id] = text
			}
		}
		return nil
	})
}

// RemovePhotos takes photos off the list. Files are not touched.
func (a *App) RemovePhotos(ids []string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	var kept []*Photo
	var gone []string
	for _, p := range a.photos {
		if slices.Contains(ids, p.ID) {
			gone = append(gone, p.path)
		} else {
			kept = append(kept, p)
		}
	}
	a.photos = kept
	if gone == nil {
		return nil
	}
	return a.store.Unlist(gone...)
}

// ClearPhotos empties the list, including photos that cannot be opened right now.
func (a *App) ClearPhotos() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.photos = nil
	return a.store.Unlist()
}

// PickVersion marks the best version of a photo. An empty version removes the mark.
// pm:photos.best-version=The one ref:pm:photos.version of a photo that the user marked as best, directly or with the blind test.
// pm:+=The code calls it picked version or pick.
func (a *App) PickVersion(photoID, versionID string) error {
	a.mu.Lock()
	p := a.photo(photoID)
	path := ""
	if p != nil {
		for _, v := range p.Versions {
			if v.ID == versionID {
				path = v.path
			}
		}
	}
	a.mu.Unlock()
	if p == nil || versionID != "" && path == "" {
		return errors.New("This version no longer exists.")
	}
	if err := a.store.SetPick(p.path, path); err != nil {
		return err
	}
	a.refresh(photoID)
	return nil
}

// MakeDetails creates the free original-details version of an existing result.
func (a *App) MakeDetails(photoID, versionID string) error {
	a.mu.Lock()
	p := a.photo(photoID)
	var v Version
	if p != nil {
		for _, x := range p.Versions {
			if x.ID == versionID {
				v = x
			}
		}
	}
	a.mu.Unlock()
	if v.path == "" {
		return errors.New("This version no longer exists.")
	}
	mode, source := catalog.Restore, p.path
	if v.Kind == "colorized" {
		mode = catalog.Colorize
		// The photo that was colorized can itself be a restored version.
		if before, _, ok := strings.Cut(v.path, "_colorized_"); ok {
			for _, ext := range []string{".jpg", ".jpeg", ".png", ".JPG", ".PNG"} {
				if _, err := os.Stat(before + ext); err == nil {
					source = before + ext
					break
				}
			}
		}
	}
	if _, err := makeDetails(source, v.path, mode); err != nil {
		return fmt.Errorf("Original details are not possible: %w.", err)
	}
	a.refresh(photoID)
	return nil
}

// file returns the path of a photo or version by its ID.
func (a *App) file(id string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.photos {
		if p.ID == id {
			return p.path
		}
		for _, v := range p.Versions {
			if v.ID == id {
				return v.path
			}
		}
	}
	return ""
}
