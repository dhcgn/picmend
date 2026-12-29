package imaging

import "encoding/binary"

// segments walks over the header segments of a JPEG. visit returns false to stop.
// The returned offset is where the walk ended.
func segments(jpg []byte, visit func(marker byte, segment []byte) bool) int {
	if len(jpg) < 4 || jpg[0] != 0xFF || jpg[1] != 0xD8 {
		return 0
	}
	pos := 2
	for pos+4 <= len(jpg) && jpg[pos] == 0xFF && jpg[pos+1] != 0xDA {
		size := 2 + int(binary.BigEndian.Uint16(jpg[pos+2:]))
		if pos+size > len(jpg) {
			break
		}
		if !visit(jpg[pos+1], jpg[pos:pos+size]) {
			break
		}
		pos += size
	}
	return pos
}

func isExif(marker byte, seg []byte) bool {
	return marker == 0xE1 && len(seg) >= 18 && string(seg[4:10]) == "Exif\x00\x00"
}

// ExifSegment returns a copy of the EXIF block of a JPEG, or nil.
func ExifSegment(jpg []byte) []byte {
	var out []byte
	segments(jpg, func(marker byte, seg []byte) bool {
		if isExif(marker, seg) {
			out = append([]byte(nil), seg...)
			return false
		}
		return true
	})
	return out
}

// orientationOffset returns the position of the orientation value, or -1.
func orientationOffset(seg []byte) (int, binary.ByteOrder) {
	if len(seg) < 18 {
		return -1, nil
	}
	tiff := seg[10:]
	var order binary.ByteOrder = binary.BigEndian
	if tiff[0] == 'I' {
		order = binary.LittleEndian
	}
	ifd := int(order.Uint32(tiff[4:]))
	if ifd < 8 || ifd+2 > len(tiff) {
		return -1, nil
	}
	count := int(order.Uint16(tiff[ifd:]))
	for i := 0; i < count; i++ {
		e := ifd + 2 + 12*i
		if e+12 > len(tiff) {
			break
		}
		if order.Uint16(tiff[e:]) == 0x0112 {
			return 10 + e + 8, order
		}
	}
	return -1, nil
}

// Orientation returns the EXIF orientation 1 to 8. 1 means upright.
func Orientation(seg []byte) int {
	at, order := orientationOffset(seg)
	if at < 0 {
		return 1
	}
	if v := int(order.Uint16(seg[at:])); v >= 1 && v <= 8 {
		return v
	}
	return 1
}

// WithExif puts the EXIF block of the original (date, title, camera) into a JPEG result.
// Results are always upright, so the orientation is set to 1. Pixels are not touched.
func WithExif(jpg, seg []byte) []byte {
	if len(seg) == 0 || len(jpg) < 4 || jpg[0] != 0xFF || jpg[1] != 0xD8 {
		return jpg
	}
	seg = append([]byte(nil), seg...)
	if at, order := orientationOffset(seg); at >= 0 {
		order.PutUint16(seg[at:], 1)
	}
	out := make([]byte, 0, len(jpg)+len(seg))
	out = append(out, jpg[:2]...)
	written := false
	end := segments(jpg, func(marker byte, s []byte) bool {
		if !written && marker != 0xE0 { // after the JFIF header
			out = append(out, seg...)
			written = true
		}
		if !isExif(marker, s) {
			out = append(out, s...)
		}
		return true
	})
	if !written {
		out = append(out, seg...)
	}
	return append(out, jpg[end:]...)
}
