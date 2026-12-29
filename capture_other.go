//go:build !windows

package main

import (
	"errors"
	"image"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func capture(*application.WebviewWindow) (image.Image, error) {
	return nil, errors.New("Screenshots work only on Windows.")
}
