package imaging

import (
	"image"
	"math"
	"runtime"
	"sync"
)

// Fit makes the picture smaller if its longest side is larger than maxSide.
func Fit(src *image.RGBA, maxSide int) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	long := max(w, h)
	if maxSide <= 0 || long <= maxSide {
		return src
	}
	f := float64(maxSide) / float64(long)
	return Resize(src, max(1, int(math.Round(float64(w)*f))), max(1, int(math.Round(float64(h)*f))))
}

// Resize scales with a Catmull-Rom filter. When shrinking, all source pixels are averaged in.
func Resize(src *image.RGBA, width, height int) *image.RGBA {
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	if sw == width && sh == height {
		return src
	}
	// Horizontal pass into floats, then vertical pass.
	xw := weights(sw, width)
	tmp := make([]float32, width*sh*3)
	parallel(sh, func(y int) {
		row := src.Pix[y*src.Stride:]
		for x := 0; x < width; x++ {
			var r, g, b float32
			for i, k := range xw[x].k {
				p := (xw[x].first + i) * 4
				r += k * float32(row[p])
				g += k * float32(row[p+1])
				b += k * float32(row[p+2])
			}
			o := (y*width + x) * 3
			tmp[o], tmp[o+1], tmp[o+2] = r, g, b
		}
	})
	yw := weights(sh, height)
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	parallel(height, func(y int) {
		for x := 0; x < width; x++ {
			var r, g, b float32
			for i, k := range yw[y].k {
				p := ((yw[y].first+i)*width + x) * 3
				r += k * tmp[p]
				g += k * tmp[p+1]
				b += k * tmp[p+2]
			}
			o := y*dst.Stride + x*4
			dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2], dst.Pix[o+3] = clamp(float64(r)), clamp(float64(g)), clamp(float64(b)), 255
		}
	})
	return dst
}

type weight struct {
	first int
	k     []float32
}

func weights(from, to int) []weight {
	scale := float64(from) / float64(to)
	stretch := math.Max(1, scale)
	out := make([]weight, to)
	for i := range out {
		center := (float64(i)+0.5)*scale - 0.5
		lo := max(0, int(math.Ceil(center-2*stretch)))
		hi := min(from-1, int(math.Floor(center+2*stretch)))
		k := make([]float32, 0, hi-lo+1)
		var sum float64
		for j := lo; j <= hi; j++ {
			v := catmullRom((float64(j) - center) / stretch)
			sum += v
			k = append(k, float32(v))
		}
		for j := range k {
			k[j] /= float32(sum)
		}
		out[i] = weight{lo, k}
	}
	return out
}

func catmullRom(x float64) float64 {
	x = math.Abs(x)
	switch {
	case x < 1:
		return 1.5*x*x*x - 2.5*x*x + 1
	case x < 2:
		return -0.5*x*x*x + 2.5*x*x - 4*x + 2
	}
	return 0
}

func clamp(v float64) uint8 {
	v += 0.5
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}

// parallel runs f for 0..n-1 on all processor cores.
func parallel(n int, f func(i int)) {
	workers := min(runtime.GOMAXPROCS(0), n)
	if workers <= 1 {
		for i := 0; i < n; i++ {
			f(i)
		}
		return
	}
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		from, to := n*w/workers, n*(w+1)/workers
		wg.Go(func() {
			for i := from; i < to; i++ {
				f(i)
			}
		})
	}
	wg.Wait()
}
