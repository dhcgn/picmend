package imaging

import (
	"encoding/binary"
	"image"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
)

// picture is a colorful test photo with gradients and noise.
func picture(w, h int) *image.RGBA {
	rnd := rand.New(rand.NewPCG(1, 2))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			n := rnd.Float64()*20 - 10
			p := img.Pix[y*img.Stride+x*4:]
			p[0] = clamp(200*float64(x)/float64(w) + 20 + n)
			p[1] = clamp(180*float64(y)/float64(h) + 30 + n)
			p[2] = clamp(120 + 80*math.Sin(float64(x+y)/40) + n)
			p[3] = 255
		}
	}
	return img
}

func diff(a, b *image.RGBA) float64 {
	var sum float64
	for i := range a.Pix {
		sum += math.Abs(float64(a.Pix[i]) - float64(b.Pix[i]))
	}
	return sum / float64(len(a.Pix)) * 4 / 3
}

func exifWith(orientation uint16, order binary.ByteOrder) []byte {
	tiff := make([]byte, 8+2+12+4)
	copy(tiff, "MM")
	if order == binary.LittleEndian {
		copy(tiff, "II")
	}
	order.PutUint16(tiff[2:], 42)
	order.PutUint32(tiff[4:], 8)
	order.PutUint16(tiff[8:], 1)
	order.PutUint16(tiff[10:], 0x0112)
	order.PutUint16(tiff[12:], 3)
	order.PutUint32(tiff[14:], 1)
	order.PutUint16(tiff[18:], orientation)
	seg := append([]byte{0xFF, 0xE1, 0, 0}, "Exif\x00\x00"...)
	seg = append(seg, tiff...)
	binary.BigEndian.PutUint16(seg[2:], uint16(len(seg)-2))
	return seg
}

func withRawExif(jpg, seg []byte) []byte {
	return append(append(append([]byte{}, jpg[:2]...), seg...), jpg[2:]...)
}

func TestRestoredColorsUndoesATint(t *testing.T) {
	clean := picture(900, 600)
	faded := image.NewRGBA(clean.Rect)
	for i := 0; i < len(clean.Pix); i += 4 {
		faded.Pix[i] = clamp(float64(clean.Pix[i])*0.8 + 40)
		faded.Pix[i+1] = clamp(float64(clean.Pix[i+1])*0.6 + 20)
		faded.Pix[i+2] = clamp(float64(clean.Pix[i+2])*0.8 + 45)
		faded.Pix[i+3] = 255
	}
	got, err := RestoredColors(faded, Resize(clean, 1200, 800))
	if err != nil {
		t.Fatal(err)
	}
	if before, after := diff(faded, clean), diff(got, clean); after > 2.5 || after > before/8 {
		t.Fatalf("tint not removed: before %.1f, after %.1f", before, after)
	}
}

func TestRestoredColorsCannotAddObjects(t *testing.T) {
	photo := picture(800, 600)
	ai := image.NewRGBA(photo.Rect)
	copy(ai.Pix, photo.Pix)
	for y := 200; y < 260; y++ { // the AI invents a red object
		for x := 300; x < 380; x++ {
			copy(ai.Pix[y*ai.Stride+x*4:], []uint8{255, 0, 0, 255})
		}
	}
	got, err := RestoredColors(photo, ai)
	if err != nil {
		t.Fatal(err)
	}
	if d := diff(got, photo); d > 2 {
		t.Fatalf("the invented object changed the photo by %.2f", d)
	}
}

func TestColorizedDetailsKeepsBrightness(t *testing.T) {
	color := picture(640, 480)
	gray := image.NewRGBA(color.Rect)
	for i := 0; i < len(color.Pix); i += 4 {
		l := clamp(luma(color.Pix[i:]))
		copy(gray.Pix[i:], []uint8{l, l, l, 255})
	}
	got, err := ColorizedDetails(gray, color)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(got.Pix); i += 4 {
		if d := math.Abs(luma(got.Pix[i:]) - float64(gray.Pix[i])); d > 1.01 {
			t.Fatalf("brightness changed by %.2f", d)
		}
	}
	if c := Colorfulness(got); c < BlackAndWhiteLimit {
		t.Fatalf("still gray: %.1f", c)
	}
	if c := Colorfulness(gray); c > 0.5 {
		t.Fatalf("gray photo counted as color: %.1f", c)
	}
}

func TestChangedFramingIsRefused(t *testing.T) {
	if _, err := RestoredColors(picture(300, 200), picture(300, 220)); err != ErrFraming {
		t.Fatalf("got %v", err)
	}
}

func TestExif(t *testing.T) {
	jpg, err := EncodeJPEG(picture(60, 40), 90)
	if err != nil {
		t.Fatal(err)
	}
	for _, order := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		seg := exifWith(6, order)
		rotated := withRawExif(jpg, seg)
		if o := Orientation(ExifSegment(rotated)); o != 6 {
			t.Fatalf("orientation %d", o)
		}
		img, err := Decode(rotated)
		if err != nil {
			t.Fatal(err)
		}
		if img.Rect.Dx() != 40 || img.Rect.Dy() != 60 {
			t.Fatalf("not turned upright: %v", img.Rect)
		}
		// The result gets the block once, upright, and stays readable.
		out := WithExif(WithExif(jpg, seg), seg)
		if o := Orientation(ExifSegment(out)); o != 1 {
			t.Fatalf("result orientation %d", o)
		}
		if len(out) != len(jpg)+len(seg) {
			t.Fatalf("size %d, want %d", len(out), len(jpg)+len(seg))
		}
		if _, err := Decode(out); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDamagedHeadersDoNotCrash(t *testing.T) {
	jpg, _ := EncodeJPEG(picture(20, 20), 90)
	full := withRawExif(jpg, exifWith(3, binary.LittleEndian))
	for n := range full {
		cut := full[:n]
		Orientation(ExifSegment(cut))
		WithExif(cut, exifWith(1, binary.BigEndian))
	}
}

func TestUprightAllOrientations(t *testing.T) {
	src := picture(5, 3)
	at := func(m *image.RGBA, x, y int) [3]uint8 { return [3]uint8(m.Pix[y*m.Stride+x*4:][:3]) }
	// Where the first pixel (top left as stored) must appear.
	want := map[int]image.Point{2: {4, 0}, 3: {4, 2}, 4: {0, 2}, 5: {0, 0}, 6: {2, 0}, 7: {2, 4}, 8: {0, 4}}
	for o, p := range want {
		if got := upright(src, o); at(got, p.X, p.Y) != at(src, 0, 0) {
			t.Errorf("orientation %d is wrong", o)
		}
	}
}

func TestResizeKeepsFlatColor(t *testing.T) {
	flat := image.NewRGBA(image.Rect(0, 0, 101, 67))
	for i := 0; i < len(flat.Pix); i += 4 {
		copy(flat.Pix[i:], []uint8{10, 130, 250, 255})
	}
	for _, s := range [][2]int{{33, 20}, {400, 300}, {1, 1}} {
		out := Resize(flat, s[0], s[1])
		for i := 0; i < len(out.Pix); i += 4 {
			if [4]uint8(out.Pix[i:i+4]) != [4]uint8{10, 130, 250, 255} {
				t.Fatalf("size %v: %v", s, out.Pix[i:i+4])
			}
		}
	}
}

func TestWriteNewNeverOverwrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.jpg")
	if err := WriteNew(path, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := WriteNew(path, []byte("second")); err == nil {
		t.Fatal("overwrote a file")
	}
	if data, _ := os.ReadFile(path); string(data) != "first" {
		t.Fatalf("%q", data)
	}
}
