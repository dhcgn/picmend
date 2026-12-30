// Command picmend-dev shows the interface in a browser, without the desktop window.
// With -demo no provider is contacted: results are simulated and cost nothing.
package main

import (
	"context"
	"flag"
	"image"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"path/filepath"
	"time"

	"picmend/frontend"
	"picmend/internal/app"
	"picmend/internal/catalog"
	"picmend/internal/imaging"
	"picmend/internal/provider"
	"picmend/internal/store"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:5174", "address, only this computer is allowed")
	dir := flag.String("data", "", "folder for settings and history (default: app data)")
	demo := flag.Bool("demo", false, "simulate the providers, costs nothing")
	speed := flag.Float64("speed", 5, "speed of the demo")
	flag.Parse()

	host, _, err := net.SplitHostPort(*addr)
	if err != nil || host != "127.0.0.1" {
		log.Fatal("the address must start with 127.0.0.1")
	}
	if *dir == "" {
		if *dir, err = store.DefaultDir(); err != nil {
			log.Fatal(err)
		}
		if *demo {
			*dir = filepath.Join(*dir, "demo")
		}
	}
	s, err := store.Open(*dir)
	if err != nil {
		log.Fatal(err)
	}
	a := app.New(s)
	a.Build = app.BuildInfo("0.0.0-dev", "")
	if *demo {
		a.NewProvider = func(string, store.Config) (provider.Provider, error) { return simulated{*speed}, nil }
	}
	a.Restore()
	if flag.NArg() > 0 {
		a.AddPaths(flag.Args())
	}

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(frontend.Files()))
	mux.Handle("/api/", a.Handler())
	log.Printf("PicMend: http://%s", *addr)
	// Other web pages must not reach the API.
	guard := http.NewCrossOriginProtection()
	log.Fatal(http.ListenAndServe(*addr, guard.Handler(sameHost(*addr, mux))))
}

func sameHost(addr string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr {
			http.Error(w, "wrong host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// simulated returns the photo with different colors after a realistic time.
type simulated struct{ speed float64 }

func (simulated) Check(context.Context, catalog.Model) error { return nil }

func (s simulated) Run(ctx context.Context, r provider.Request) (provider.Result, error) {
	wait := r.Model.Seconds * (0.8 + rand.Float64()*0.5) / s.speed
	select {
	case <-ctx.Done():
		return provider.Result{}, ctx.Err()
	case <-time.After(time.Duration(wait * float64(time.Second))):
	}
	img, err := imaging.Decode(r.JPEG)
	if err != nil {
		return provider.Result{}, err
	}
	tint(img, len(r.Model.ID)%5)
	data, err := imaging.EncodeJPEG(img, 92)
	return provider.Result{Image: data, RemoteID: "demo"}, err
}

func tint(img *image.RGBA, kind int) {
	gain := [][3]float64{{0.95, 1.12, 0.9}, {1.05, 1.05, 0.85}, {0.9, 1.1, 1}, {1, 1.15, 0.95}, {1.08, 1.02, 0.95}}[kind]
	for i := 0; i < len(img.Pix); i += 4 {
		for c := range 3 {
			img.Pix[i+c] = uint8(min(255, float64(img.Pix[i+c])*gain[c]))
		}
	}
}
