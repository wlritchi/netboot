package cli

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/wlritchi/netboot/pixiecore"
)

// apiClientFlags adds the flags that configure the HTTP client for
// the API server.
func apiClientFlags(cmd *cobra.Command) {
	cmd.Flags().String("api-pixiecore-ip", "", "IP address to send to the API server in the "+pixiecore.HeaderPixiecoreIP+" header (default: --listen-addr if it is a specific address, else the local address that reaches the API server)")
	cmd.Flags().String("api-pixiecore-hostname", "", "Host name to send to the API server in the "+pixiecore.HeaderPixiecoreHostname+" header (default: the system host name)")
	cmd.Flags().StringArray("api-header", nil, "Extra header to send to the API server, as \"Name: value\". Can be repeated")
}

// apiClientFromFlags returns the HTTP client for the API server at
// apiURL. cmd must have the apiClientFlags flags and --listen-addr.
func apiClientFromFlags(cmd *cobra.Command, apiURL string, timeout time.Duration) (*http.Client, error) {
	cfg := pixiecore.APIClientConfig{
		Timeout: timeout,
		Header:  http.Header{},
	}
	if err := apiHeaders(cmd, cfg.Header); err != nil {
		return nil, err
	}

	ip, err := cmd.Flags().GetString("api-pixiecore-ip")
	if err != nil {
		return nil, err
	}
	if ip == "" {
		// Prefer the address that Pixiecore serves on, because
		// machines boot from that address.
		if addr := net.ParseIP(cmd.Flags().Lookup("listen-addr").Value.String()); addr != nil && !addr.IsUnspecified() {
			ip = addr.String()
		}
	} else if net.ParseIP(ip) == nil {
		return nil, fmt.Errorf("--api-pixiecore-ip %q is not an IP address", ip)
	}
	if ip != "" {
		cfg.Header.Set(pixiecore.HeaderPixiecoreIP, ip)
	} else {
		cfg.DetectIP = true
	}

	hostname, err := cmd.Flags().GetString("api-pixiecore-hostname")
	if err != nil {
		return nil, err
	}
	if hostname == "" {
		if hostname, err = os.Hostname(); err != nil {
			return nil, fmt.Errorf("couldn't get the host name, set --api-pixiecore-hostname: %w", err)
		}
	}
	cfg.Header.Set(pixiecore.HeaderPixiecoreHostname, hostname)

	if u, err := url.Parse(apiURL); err == nil && u.Scheme == "http" && cfg.Header.Get("Authorization") != "" {
		fmt.Fprintf(os.Stderr, "WARNING: API URL %q is not https, so the Authorization header is sent in the clear\n", apiURL)
	}

	return pixiecore.NewAPIClient(apiURL, cfg)
}

// apiHeaders adds the --api-header headers to h.
func apiHeaders(cmd *cobra.Command, h http.Header) error {
	headers, err := cmd.Flags().GetStringArray("api-header")
	if err != nil {
		return err
	}
	for _, header := range headers {
		name, value, ok := strings.Cut(header, ":")
		if !ok || !validHeaderName(name) {
			return fmt.Errorf("--api-header %q is not of the form \"Name: value\"", header)
		}
		value = strings.TrimSpace(value)
		if !validHeaderValue(value) {
			return fmt.Errorf("--api-header %q: the value cannot contain line breaks or control characters", header)
		}
		name = http.CanonicalHeaderKey(name)
		if strings.HasPrefix(name, "X-Pixiecore-") || name == "Host" {
			return fmt.Errorf("--api-header %q: Pixiecore sets %s", header, name)
		}
		h.Add(name, value)
	}
	return nil
}

// validHeaderName reports whether name is an HTTP token (RFC 9110).
func validHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for _, c := range []byte(name) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0:
		default:
			return false
		}
	}
	return true
}

// validHeaderValue reports whether value can be an HTTP header value:
// it has no control characters other than tab.
func validHeaderValue(value string) bool {
	for _, c := range []byte(value) {
		if (c < 0x20 && c != '\t') || c == 0x7f {
			return false
		}
	}
	return true
}
