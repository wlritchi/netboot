package pixiecore

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// Headers that Pixiecore sends to the API server to identify itself.
const (
	HeaderPixiecoreIP       = "X-Pixiecore-IP"
	HeaderPixiecoreHostname = "X-Pixiecore-Hostname"
)

// APIClientConfig configures the HTTP client for a Pixiecore API
// server.
type APIClientConfig struct {
	// Timeout for requests to the API server. Zero means no timeout.
	Timeout time.Duration

	// Header holds headers to send with each request to the API
	// server, such as HeaderPixiecoreHostname. They are sent only to
	// the API server (the same scheme, host and port as the API URL),
	// not to other servers that boot files come from. Headers that a
	// request sets itself take precedence.
	Header http.Header

	// DetectIP, if true, sends the local IP address that the system
	// uses to reach the API server as HeaderPixiecoreIP, unless Header
	// sets it. The client finds the address at its first request, so
	// an API server that is not reachable at startup does not stop
	// Pixiecore.
	DetectIP bool
}

// NewAPIClient returns an HTTP client that adds the headers of cfg only
// to requests for the origin of apiURL.
func NewAPIClient(apiURL string, cfg APIClientConfig) (*http.Client, error) {
	u, err := url.Parse(apiURL)
	if err != nil {
		return nil, fmt.Errorf("invalid API URL %q: %s", apiURL, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("invalid API URL %q: scheme must be http or https", apiURL)
	}

	var rt http.RoundTripper = http.DefaultTransport
	if len(cfg.Header) > 0 || cfg.DetectIP {
		rt = &apiOriginTransport{
			next:     rt,
			scheme:   u.Scheme,
			host:     canonicalHost(u),
			header:   cfg.Header.Clone(),
			detectIP: cfg.DetectIP && cfg.Header.Get(HeaderPixiecoreIP) == "",
		}
	}
	return &http.Client{Transport: rt, Timeout: cfg.Timeout}, nil
}

// apiOriginTransport adds headers to the requests for one origin.
type apiOriginTransport struct {
	next         http.RoundTripper
	scheme, host string
	header       http.Header
	detectIP     bool

	mu sync.Mutex
	ip string // The detected IP address, after the first success.
}

func (t *apiOriginTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != t.scheme || canonicalHost(req.URL) != t.host {
		return t.next.RoundTrip(req)
	}
	req = req.Clone(req.Context())
	for k, v := range t.header {
		if _, ok := req.Header[k]; !ok {
			req.Header[k] = slices.Clone(v)
		}
	}
	if t.detectIP && req.Header.Get(HeaderPixiecoreIP) == "" {
		ip, err := t.localIP(req)
		if err != nil {
			// A RoundTripper must close the request body, also on
			// errors.
			if req.Body != nil {
				req.Body.Close()
			}
			return nil, err
		}
		req.Header.Set(HeaderPixiecoreIP, ip)
	}
	return t.next.RoundTrip(req)
}

// localIP returns the local IP address that the system uses to reach
// the API server. It sends no packets, but it resolves the host name
// of the API server.
func (t *apiOriginTransport) localIP(req *http.Request) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ip != "" {
		return t.ip, nil
	}
	var d net.Dialer
	conn, err := d.DialContext(req.Context(), "udp", t.host)
	if err != nil {
		return "", fmt.Errorf("couldn't detect the local IP address for %s (set it with --api-pixiecore-ip): %w", HeaderPixiecoreIP, err)
	}
	defer conn.Close()
	addr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		return "", fmt.Errorf("unexpected local address type %T", conn.LocalAddr())
	}
	t.ip = addr.IP.String()
	return t.ip, nil
}

// canonicalHost returns the host:port of u, with the default port of
// the scheme if u has no port.
func canonicalHost(u *url.URL) string {
	port := u.Port()
	if port == "" {
		switch u.Scheme {
		case "http":
			port = "80"
		case "https":
			port = "443"
		}
	}
	return net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}
