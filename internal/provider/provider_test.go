package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"picmend/internal/catalog"
)

func model(t *testing.T, id string) catalog.Model {
	t.Helper()
	for _, m := range catalog.Models() {
		if m.ID == id {
			return m
		}
	}
	t.Fatal("unknown model " + id)
	return catalog.Model{}
}

type fake struct {
	mu     sync.Mutex
	calls  []string
	input  map[string]any
	status string // end status
	busy   int    // number of 429 answers before the prediction starts
	schema string
}

func (f *fake) log(s string) { f.mu.Lock(); f.calls = append(f.calls, s); f.mu.Unlock() }
func (f *fake) count(s string) (n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if c == s {
			n++
		}
	}
	return n
}

const schema = `{"latest_version":{"id":"ver1","openapi_schema":{"components":{"schemas":{
 "Input":{"required":["prompt"],"properties":{"prompt":{},"image_input":{},"image":{},"aspect_ratio":{"allOf":[{"$ref":"#/components/schemas/aspect_ratio"}]},
 "resolution":{"enum":["1K","2K"]},"output_format":{"enum":["png","jpeg"]}}},
 "aspect_ratio":{"enum":["match_input_image","1:1"]}}}}}}`

func (f *fake) server(t *testing.T) *Replicate {
	mux := http.NewServeMux()
	var base string
	polls := 0
	mux.HandleFunc("GET /models/{o}/{n}", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer r8_test" {
			w.WriteHeader(401)
			return
		}
		io.WriteString(w, f.schema)
	})
	mux.HandleFunc("POST /files", func(w http.ResponseWriter, r *http.Request) {
		file, h, err := r.FormFile("content")
		if err != nil {
			t.Error(err)
			return
		}
		data, _ := io.ReadAll(file)
		if string(data) != "JPEG" || h.Filename != "photo.jpg" {
			t.Errorf("upload %q %q", data, h.Filename)
		}
		f.log("upload")
		fmt.Fprintf(w, `{"id":"f1","urls":{"get":"%s/files/f1"}}`, base)
	})
	mux.HandleFunc("DELETE /files/f1", func(http.ResponseWriter, *http.Request) { f.log("delete") })
	start := func(w http.ResponseWriter, r *http.Request) {
		f.log("start " + r.URL.Path)
		f.mu.Lock()
		busy := f.busy > 0
		f.busy--
		f.mu.Unlock()
		if busy {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(429)
			return
		}
		var body struct {
			Version string
			Input   map[string]any
		}
		json.NewDecoder(r.Body).Decode(&body)
		f.input = body.Input
		f.input["_version"] = body.Version
		io.WriteString(w, `{"id":"p1","status":"starting"}`)
	}
	mux.HandleFunc("POST /models/{o}/{n}/predictions", start)
	mux.HandleFunc("POST /predictions", start)
	mux.HandleFunc("POST /predictions/p1/cancel", func(http.ResponseWriter, *http.Request) { f.log("cancel") })
	mux.HandleFunc("GET /predictions/p1", func(w http.ResponseWriter, _ *http.Request) {
		polls++
		if polls < 3 || f.status == "" {
			io.WriteString(w, `{"id":"p1","status":"processing"}`)
			return
		}
		fmt.Fprintf(w, `{"id":"p1","status":%q,"error":"flagged as sensitive","output":["%s/out.jpg"]}`, f.status, base)
	})
	mux.HandleFunc("GET /out.jpg", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "RESULT") })
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	base = s.URL
	r := NewReplicate("r8_test")
	r.Base, r.Poll = s.URL, time.Millisecond
	r.wait = func(ctx context.Context, d time.Duration) error { return sleep(ctx, min(d, time.Millisecond)) }
	return r
}

func TestReplicateRun(t *testing.T) {
	f := &fake{status: "succeeded", busy: 2, schema: schema}
	r := f.server(t)
	res, err := r.Run(context.Background(), Request{Model: model(t, "google/nano-banana-pro"), Prompt: "hello", JPEG: []byte("JPEG")})
	if err != nil {
		t.Fatal(err)
	}
	if string(res.Image) != "RESULT" || res.RemoteID != "p1" {
		t.Fatalf("%q %q", res.Image, res.RemoteID)
	}
	if f.input["prompt"] != "hello" || f.input["output_format"] != "jpeg" || f.input["resolution"] != "2K" || f.input["aspect_ratio"] != "match_input_image" {
		t.Fatalf("input %v", f.input)
	}
	if list, ok := f.input["image_input"].([]any); !ok || len(list) != 1 || !strings.HasSuffix(list[0].(string), "/files/f1") {
		t.Fatalf("image %v", f.input["image_input"])
	}
	if f.count("delete") != 1 {
		t.Fatal("the upload was not deleted")
	}
}

func TestReplicateRefusalIsPaidOnceOnly(t *testing.T) {
	f := &fake{status: "failed", schema: schema}
	r := f.server(t)
	_, err := r.Run(context.Background(), Request{Model: model(t, "google/nano-banana-pro"), JPEG: []byte("JPEG")})
	if err == nil || !strings.Contains(err.Error(), "sensitive") {
		t.Fatalf("got %v", err)
	}
	if n := f.count("start /models/google/nano-banana-pro/predictions"); n != 1 {
		t.Fatalf("started %d times", n)
	}
	if f.count("delete") != 1 {
		t.Fatal("the upload was not deleted")
	}
}

func TestReplicateStopCancels(t *testing.T) {
	f := &fake{schema: schema} // never finishes
	r := f.server(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	_, err := r.Run(ctx, Request{Model: model(t, "google/nano-banana-pro"), JPEG: []byte("JPEG")})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	if f.count("cancel") != 1 || f.count("delete") != 1 {
		t.Fatalf("calls %v", f.calls)
	}
}

func TestReplicateCommunityModelUsesVersion(t *testing.T) {
	f := &fake{status: "succeeded", schema: strings.Replace(schema, `"required":["prompt"],`, "", 1)}
	r := f.server(t)
	if _, err := r.Run(context.Background(), Request{Model: model(t, "piddnad/ddcolor"), JPEG: []byte("JPEG")}); err != nil {
		t.Fatal(err)
	}
	if f.input["_version"] != "ver1" || f.count("start /predictions") != 1 {
		t.Fatalf("%v %v", f.input, f.calls)
	}
	if _, isText := f.input["image"].(string); !isText {
		t.Fatalf("image %v", f.input["image"])
	}
}

func TestReplicateChangedModelStopsBeforePaying(t *testing.T) {
	f := &fake{status: "succeeded", schema: strings.Replace(schema, `"image_input":{},`, "", 1)}
	r := f.server(t)
	if _, err := r.Run(context.Background(), Request{Model: model(t, "google/nano-banana-pro"), JPEG: []byte("JPEG")}); err == nil {
		t.Fatal("no error")
	}
	if len(f.calls) != 0 {
		t.Fatalf("calls %v", f.calls)
	}
}

func TestWrongKey(t *testing.T) {
	f := &fake{schema: schema}
	r := f.server(t)
	r.key = "r8_wrong"
	err := r.Check(context.Background(), model(t, "google/nano-banana-pro"))
	if err == nil || !strings.Contains(err.Error(), "rejected the key") || strings.Contains(err.Error(), "r8_wrong") {
		t.Fatalf("got %v", err)
	}
}

func TestOpenAI(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/images/edits" || r.Header.Get("Authorization") != "Bearer sk-test" {
			t.Errorf("%s %s", r.URL.Path, r.Header.Get("Authorization"))
		}
		file, _, err := r.FormFile("image[]")
		if err != nil {
			t.Error(err)
			return
		}
		data, _ := io.ReadAll(file)
		if string(data) != "JPEG" || r.FormValue("size") != "2432x1648" || r.FormValue("prompt") != "hello" || r.FormValue("quality") != "high" {
			t.Errorf("%q %v", data, r.Form)
		}
		fmt.Fprintf(w, `{"data":[{"b64_json":%q}],"usage":{"output_tokens":2000,"input_tokens_details":{"image_tokens":1000,"text_tokens":400}}}`, base64.StdEncoding.EncodeToString([]byte("RESULT")))
	}))
	defer s.Close()
	o := NewOpenAI("sk-test")
	o.Base = s.URL
	res, err := o.Run(context.Background(), Request{Model: model(t, "openai/gpt-image-2.6-sunburst"), Prompt: "hello", JPEG: []byte("JPEG"), Width: 3038, Height: 2059})
	if err != nil {
		t.Fatal(err)
	}
	if string(res.Image) != "RESULT" || res.CostUSD != 0.07 || calls != 1 {
		t.Fatalf("%q %v %d", res.Image, res.CostUSD, calls)
	}
}

func TestSpendLimitIsNotRepeated(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(429)
		io.WriteString(w, `{"error":{"message":"You exceeded your current quota","code":"insufficient_quota"}}`)
	}))
	defer s.Close()
	o := NewOpenAI("sk-test")
	o.Base = s.URL
	_, err := o.Run(context.Background(), Request{Model: model(t, "openai/gpt-image-2.6-sunburst"), JPEG: []byte("x"), Width: 100, Height: 100})
	if err == nil || calls != 1 || !strings.Contains(err.Error(), "quota") {
		t.Fatalf("%v, %d calls", err, calls)
	}
}

func TestSize(t *testing.T) {
	for in, want := range map[[2]int]string{{3038, 2059}: "2432x1648", {950, 1417}: "1632x2432", {1000, 1000}: "2000x2000"} {
		if got, err := Size(in[0], in[1]); err != nil || got != want {
			t.Errorf("%v: %s %v, want %s", in, got, err, want)
		}
	}
	if _, err := Size(5000, 1000); err == nil {
		t.Error("panorama accepted")
	}
}
