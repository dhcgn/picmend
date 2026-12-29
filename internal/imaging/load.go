// Package imaging opens, resizes and saves photos and holds the two methods that
// take only colors from an AI result and keep everything else from the original.
package imaging

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
)

// Info describes a photo as people see it, so after rotation.
type Info struct {
	Width, Height int
	Format        string
}

// ReadInfo reads the size without decoding the whole picture.
func ReadInfo(path string) (Info, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Info{}, err
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Info{}, fmt.Errorf("%s is not a readable JPEG or PNG: %w", filepath.Base(path), err)
	}
	info := Info{cfg.Width, cfg.Height, format}
	if Orientation(ExifSegment(data)) >= 5 {
		info.Width, info.Height = info.Height, info.Width
	}
	return info, nil
}

// Load opens a photo upright.
func Load(path string) (*image.RGBA, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Decode(data)
}

// Decode decodes a picture and turns it upright.
func Decode(data []byte) (*image.RGBA, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	// White below transparent areas.
	draw.Draw(rgba, rgba.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Over)
	return upright(rgba, Orientation(ExifSegment(data))), nil
}

func upright(src *image.RGBA, orientation int) *image.RGBA {
	if orientation < 2 || orientation > 8 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dw, dh := w, h
	if orientation >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch orientation {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			copy(dst.Pix[dy*dst.Stride+dx*4:][:4], src.Pix[y*src.Stride+x*4:][:4])
		}
	}
	return dst
}

// EncodeJPEG returns a JPEG without metadata.
func EncodeJPEG(img image.Image, quality int) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// UploadCopy returns an upright JPEG without metadata whose longest side is at most maxSide.
func UploadCopy(path string, maxSide int) (data []byte, width, height int, err error) {
	img, err := Load(path)
	if err != nil {
		return nil, 0, 0, err
	}
	img = Fit(img, maxSide)
	data, err = EncodeJPEG(img, 95)
	return data, img.Rect.Dx(), img.Rect.Dy(), err
}

// ErrExists is returned when a file would be overwritten.
var ErrExists = errors.New("file already exists")

// WriteNew writes a file completely or not at all, and never overwrites one.
func WriteNew(path string, data []byte) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), ErrExists)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".picmend-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
