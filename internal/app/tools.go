package app

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"picmend/internal/imaging"
)

// Screenshot saves a picture of the window in the app data folder and returns its path.
func (a *App) Screenshot() (string, error) {
	if a.Capture == nil {
		return "", errors.New("Screenshots work only in the desktop app.")
	}
	img, err := a.Capture()
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", err
	}
	dir := filepath.Join(a.store.Dir, "screenshots")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, time.Now().Format("2006-01-02_15-04-05.000")+".png")
	return path, imaging.WriteNew(path, buf.Bytes())
}

// cleanKey removes spaces and refuses keys of another provider, so that a key pasted
// into the wrong field is never sent to the wrong company. An empty key is allowed.
func cleanKey(name, key string) (string, error) {
	key = strings.TrimSpace(key)
	switch {
	case key == "":
	case name == "replicate" && !strings.HasPrefix(key, "r8_"):
		return "", errors.New("A Replicate token starts with r8_.")
	case name == "openai" && !strings.HasPrefix(key, "sk-"):
		return "", errors.New("An OpenAI key starts with sk-.")
	}
	return key, nil
}

// CheckKey asks the provider whether it accepts a key. It is free and saves nothing.
// Without a key it tests the saved one.
func (a *App) CheckKey(name, key string) error {
	key, err := cleanKey(name, key)
	if err != nil {
		return err
	}
	c := a.store.Config()
	if key != "" {
		switch name {
		case "replicate":
			c.ReplicateKey = key
		case "openai":
			c.OpenAIKey = key
		}
	}
	p, err := a.NewProvider(name, c)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, m := range a.models(c) {
		if m.Provider == name {
			err = p.Check(ctx, m.Model)
			if errors.Is(err, context.DeadlineExceeded) {
				return errors.New("No answer after 20 seconds. Try again later.")
			}
			return err
		}
	}
	return errors.New("This provider is unknown.")
}
