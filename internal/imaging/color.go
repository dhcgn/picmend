package imaging

import (
	"errors"
	"image"
	"math"
	"slices"
)

// ErrFraming means that the AI cropped or stretched the photo, so pixels cannot be compared.
var ErrFraming = errors.New("the AI changed the framing")

const (
	terms = 20 // of a third degree polynomial with three variables
	bins  = 20 // color steps per channel
)

func features(r, g, b float64) [terms]float64 {
	return [terms]float64{1, r, g, b, r * r, g * g, b * b, r * g, r * b, g * b,
		r * r * r, g * g * g, b * b * b, r * r * g, r * r * b, g * g * r, g * g * b, b * b * r, b * b * g, r * g * b}
}

type colorMap [terms][3]float64

// RestoredColors returns the original with only the colors of the AI result, see ref:pm:photos.original-details.
//
// It learns "which color becomes which color" and applies that to every pixel of the original.
// No pixels are copied from the AI result, so nothing can be added, removed or smoothed.
func RestoredColors(original, ai *image.RGBA) (*image.RGBA, error) {
	if !SameShape(original, ai) {
		return nil, ErrFraming
	}
	w := 608
	h := max(1, int(math.Round(float64(w)*float64(original.Rect.Dy())/float64(original.Rect.Dx()))))
	m, err := learn(Resize(original, w, h), Resize(ai, w, h))
	if err != nil {
		return nil, err
	}
	out := image.NewRGBA(original.Rect)
	ow, oh := original.Rect.Dx(), original.Rect.Dy()
	parallel(oh, func(y int) {
		for x := 0; x < ow; x++ {
			p := y*original.Stride + x*4
			f := features(float64(original.Pix[p])/255, float64(original.Pix[p+1])/255, float64(original.Pix[p+2])/255)
			var v [3]float64
			for i := range f {
				for c := range v {
					v[c] += f[i] * m[i][c]
				}
			}
			o := y*out.Stride + x*4
			out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = clamp(v[0]*255), clamp(v[1]*255), clamp(v[2]*255), 255
		}
	})
	return out, nil
}

// SameShape reports whether two pictures have the same proportions, with 3 % tolerance.
func SameShape(a, b *image.RGBA) bool {
	ra := float64(a.Rect.Dx()) / float64(a.Rect.Dy())
	rb := float64(b.Rect.Dx()) / float64(b.Rect.Dy())
	return math.Abs(rb/ra-1) <= 0.03
}

func learn(original, ai *image.RGBA) (colorMap, error) {
	groups := make([][]int32, bins*bins*bins)
	n := original.Rect.Dx() * original.Rect.Dy()
	for i := 0; i < n; i++ {
		p := original.Pix[i*4:]
		k := int(p[0])*bins/256*bins*bins + int(p[1])*bins/256*bins + int(p[2])*bins/256
		groups[k] = append(groups[k], int32(i))
	}
	var total float64
	for _, g := range groups {
		if len(g) >= 4 {
			total += math.Sqrt(float64(len(g)))
		}
	}
	if total == 0 {
		return colorMap{}, errors.New("not enough colors to compare")
	}
	// Weighted least squares for the difference to "change nothing".
	var m [terms][terms + 3]float64
	for _, g := range groups {
		if len(g) < 4 {
			continue
		}
		var mean, target [3]float64
		values := make([]uint8, len(g))
		for c := range 3 {
			var sum float64
			for j, i := range g {
				sum += float64(original.Pix[int(i)*4+c])
				values[j] = ai.Pix[int(i)*4+c]
			}
			slices.Sort(values)
			mid := len(values) / 2
			med := float64(values[mid])
			if len(values)%2 == 0 {
				med = (med + float64(values[mid-1])) / 2
			}
			mean[c] = sum / float64(len(g)) / 255
			target[c] = med / 255
		}
		f := features(mean[0], mean[1], mean[2])
		w := math.Sqrt(float64(len(g))) / total // rare colors count as well
		for i := range f {
			for j := range f {
				m[i][j] += w * f[i] * f[j]
			}
			for c := range 3 {
				m[i][terms+c] += w * f[i] * (target[c] - mean[c])
			}
		}
	}
	for i := range terms {
		m[i][i] += 1e-4
	}
	for k := range terms {
		pivot := k
		for i := k + 1; i < terms; i++ {
			if math.Abs(m[i][k]) > math.Abs(m[pivot][k]) {
				pivot = i
			}
		}
		m[k], m[pivot] = m[pivot], m[k]
		for i := range terms {
			if i == k {
				continue
			}
			q := m[i][k] / m[k][k]
			for j := k; j < terms+3; j++ {
				m[i][j] -= q * m[k][j]
			}
		}
	}
	var out colorMap
	for i := range terms {
		for c := range 3 {
			out[i][c] = m[i][terms+c] / m[i][i]
			if i == c+1 {
				out[i][c]++
			}
		}
	}
	return out, nil
}

// ColorizedDetails returns the brightness of the original with the color of the AI result, see ref:pm:photos.original-details.
// All faces, details, scratches and grain therefore come from the original.
func ColorizedDetails(original, ai *image.RGBA) (*image.RGBA, error) {
	if !SameShape(original, ai) {
		return nil, ErrFraming
	}
	w, h := original.Rect.Dx(), original.Rect.Dy()
	ai = Resize(ai, w, h)
	cb, cr := make([]float32, w*h), make([]float32, w*h)
	for i := range cb {
		p := ai.Pix[i*4:]
		l := luma(p)
		cb[i], cr[i] = float32(float64(p[2])-l), float32(float64(p[0])-l)
	}
	radius := max(1, max(w, h)/700)
	blur(cb, w, h, radius)
	blur(cr, w, h, radius)

	out := image.NewRGBA(image.Rect(0, 0, w, h))
	parallel(h, func(y int) {
		for x := 0; x < w; x++ {
			l := luma(original.Pix[y*original.Stride+x*4:])
			db, dr := float64(cb[y*w+x]), float64(cr[y*w+x])
			dg := -(0.299*dr + 0.114*db) / 0.587
			// Where the color does not fit, reduce the color, not the brightness.
			t := limit(l, dg, limit(l, dr, limit(l, db, 1)))
			o := out.Pix[y*out.Stride+x*4:]
			o[0], o[1], o[2], o[3] = clamp(l+t*dr), clamp(l+t*dg), clamp(l+t*db), 255
		}
	})
	return out, nil
}

func luma(p []uint8) float64 {
	return 0.299*float64(p[0]) + 0.587*float64(p[1]) + 0.114*float64(p[2])
}

func limit(l, d, t float64) float64 {
	if l+t*d > 255 {
		t = (255 - l) / d
	}
	if l+t*d < 0 {
		t = -l / d
	}
	return t
}

// blur is a box blur in both directions.
func blur(v []float32, w, h, r int) {
	line := func(n, start, step int, tmp []float32) {
		var s float64
		c := 0
		for i := 0; i < min(r, n); i++ {
			s += float64(v[start+i*step])
			c++
		}
		for i := range n {
			if i+r < n {
				s += float64(v[start+(i+r)*step])
				c++
			}
			if i-r-1 >= 0 {
				s -= float64(v[start+(i-r-1)*step])
				c--
			}
			tmp[i] = float32(s / float64(c))
		}
		for i := range n {
			v[start+i*step] = tmp[i]
		}
	}
	parallel(h, func(y int) { line(w, y*w, 1, make([]float32, w)) })
	parallel(w, func(x int) { line(h, x, w, make([]float32, h)) })
}

// Colorfulness is near 0 for black and white and evenly toned (sepia) photos.
// Measured on real scans: black and white up to 2.3, faded color photos from 4.8.
func Colorfulness(img *image.RGBA) float64 {
	img = Fit(img, 400)
	const levels = 16
	var n, sb, sr, sbb, srr [levels]float64
	for i := 0; i < len(img.Pix); i += 4 {
		p := img.Pix[i:]
		l := luma(p)
		cb, cr := 0.564*(float64(p[2])-l), 0.713*(float64(p[0])-l)
		k := min(levels-1, int(l/256*levels))
		n[k]++
		sb[k] += cb
		sr[k] += cr
		sbb[k] += cb * cb
		srr[k] += cr * cr
	}
	var sum, count float64
	for k := range n {
		if n[k] > 0 {
			sum += sbb[k] - sb[k]*sb[k]/n[k] + srr[k] - sr[k]*sr[k]/n[k]
			count += n[k]
		}
	}
	return math.Sqrt(math.Max(0, sum) / count)
}

// BlackAndWhiteLimit separates black and white from color photos.
const BlackAndWhiteLimit = 3.5
