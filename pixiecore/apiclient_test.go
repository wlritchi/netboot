package pixiecore

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// headerLog records the request headers that a server gets, by path.
type headerLog struct {
	mu sync.Mutex
	m  map[string]http.Header
}

func (l *headerLog) record(r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		l.m = map[string]http.Header{}
	}
	l.m[r.URL.Path] = r.Header.Clone()
}

func (l *headerLog) get(path string) (http.Header, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	h, ok := l.m[path]
	return h, ok
}

func TestAPIBooterHeaders(t *testing.T) {
	// The initrd comes from a second origin, which must not get the
	// headers for the API server.
	var otherLog headerLog
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		otherLog.record(r)
		_, _ = w.Write([]byte("initrd file"))
	}))
	defer other.Close()

	var apiLog headerLog
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiLog.record(r)
		switch r.URL.Path {
		case "/v1/boot/01:02:03:04:05:06":
			fmt.Fprintf(w, `{"kernel": "/kernel", "initrd": ["%s/initrd"]}`, other.URL)
		case "/kernel":
			_, _ = w.Write([]byte("kernel file"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer api.Close()

	header := http.Header{}
	header.Set(HeaderPixiecoreHostname, "pxe1")
	header.Set("Authorization", "Bearer token")
	client, err := NewAPIClient(api.URL, APIClientConfig{
		Timeout:  time.Second,
		Header:   header,
		DetectIP: true,
	})
	if err != nil {
		t.Fatalf("NewAPIClient: %s", err)
	}
	b, err := APIBooterWithClient(api.URL, client, nil)
	if err != nil {
		t.Fatalf("APIBooterWithClient: %s", err)
	}

	spec, err := b.BootSpec(Machine{MAC: mustMAC("01:02:03:04:05:06"), Arch: ArchX64})
	if err != nil {
		t.Fatalf("BootSpec: %s", err)
	}
	if got := mustRead(b.ReadBootFile(spec.Kernel)); got != "kernel file" {
		t.Errorf("kernel = %q, want %q", got, "kernel file")
	}
	if got := mustRead(b.ReadBootFile(spec.Initrd[0])); got != "initrd file" {
		t.Errorf("initrd = %q, want %q", got, "initrd file")
	}

	want := map[string]string{
		HeaderPixiecoreIP:       "127.0.0.1",
		HeaderPixiecoreHostname: "pxe1",
		"Authorization":         "Bearer token",
	}
	for _, path := range []string{"/v1/boot/01:02:03:04:05:06", "/kernel"} {
		h, ok := apiLog.get(path)
		if !ok {
			t.Fatalf("API server got no request for %s", path)
		}
		for k, v := range want {
			if got := h.Get(k); got != v {
				t.Errorf("API request for %s: %s = %q, want %q", path, k, got, v)
			}
		}
	}
	h, ok := otherLog.get("/initrd")
	if !ok {
		t.Fatalf("other server got no request for /initrd")
	}
	for k := range want {
		if got := h.Get(k); got != "" {
			t.Errorf("other server got %s = %q, want no header", k, got)
		}
	}
}

func TestAPIClientRequestHeaderWins(t *testing.T) {
	var apiLog headerLog
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiLog.record(r)
	}))
	defer api.Close()

	header := http.Header{}
	header.Set(HeaderPixiecoreIP, "192.0.2.1")
	header.Set("Content-Type", "text/plain")
	client, err := NewAPIClient(api.URL, APIClientConfig{Header: header, DetectIP: true})
	if err != nil {
		t.Fatalf("NewAPIClient: %s", err)
	}
	resp, err := client.Post(api.URL+"/post", "application/octet-stream", nil)
	if err != nil {
		t.Fatalf("POST: %s", err)
	}
	resp.Body.Close()

	h, _ := apiLog.get("/post")
	if got := h.Get("Content-Type"); got != "application/octet-stream" {
		t.Errorf("Content-Type = %q, want the request's own value", got)
	}
	// A fixed IP in Header turns off detection.
	if got := h.Get(HeaderPixiecoreIP); got != "192.0.2.1" {
		t.Errorf("%s = %q, want %q", HeaderPixiecoreIP, got, "192.0.2.1")
	}
}

func TestNewAPIClientBadURL(t *testing.T) {
	for _, u := range []string{"ftp://example.com/", "://"} {
		if _, err := NewAPIClient(u, APIClientConfig{}); err == nil {
			t.Errorf("NewAPIClient(%q) succeeded, want an error", u)
		}
	}
}
