package main

import (
	"errors"
	"image"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

var printWindow = syscall.NewLazyDLL("user32.dll").NewProc("PrintWindow")

// capture returns the content of the window. It also works when other windows are in front of it.
func capture(window *application.WebviewWindow) (image.Image, error) {
	hwnd := w32.HWND(window.NativeWindow())
	if hwnd == 0 {
		return nil, errors.New("The window is not ready yet.")
	}
	if w32.IsWindowMinimised(uintptr(hwnd)) {
		return nil, errors.New("The window is minimized. Restore it first.")
	}
	rect := w32.GetClientRect(hwnd)
	width, height := int(rect.Right), int(rect.Bottom)
	if width <= 0 || height <= 0 {
		return nil, errors.New("The window has no size.")
	}

	screen := w32.GetDC(0)
	defer w32.ReleaseDC(0, screen)
	dc := w32.CreateCompatibleDC(screen)
	defer w32.DeleteDC(dc)
	info := w32.BITMAPINFO{BmiHeader: w32.BITMAPINFOHEADER{
		BiWidth: int32(width), BiHeight: -int32(height), BiPlanes: 1, BiBitCount: 32, // negative: top row first
	}}
	info.BmiHeader.BiSize = uint32(unsafe.Sizeof(info.BmiHeader))
	var bits unsafe.Pointer
	bitmap := w32.CreateDIBSection(dc, &info, 0, &bits, 0, 0)
	if bitmap == 0 || bits == nil {
		return nil, errors.New("Windows could not make the screenshot.")
	}
	defer w32.DeleteObject(w32.HGDIOBJ(bitmap))
	before := w32.SelectObject(dc, w32.HGDIOBJ(bitmap))
	defer w32.SelectObject(dc, before)

	// PW_CLIENTONLY | PW_RENDERFULLCONTENT. Without the second flag WebView2 is black.
	if ok, _, _ := printWindow.Call(uintptr(hwnd), uintptr(dc), 1|2); ok == 0 {
		return nil, errors.New("Windows could not make the screenshot.")
	}

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	copy(img.Pix, unsafe.Slice((*byte)(bits), len(img.Pix)))
	for i := 0; i < len(img.Pix); i += 4 { // BGRx to RGBA
		img.Pix[i], img.Pix[i+2], img.Pix[i+3] = img.Pix[i+2], img.Pix[i], 255
	}
	return img, nil
}
