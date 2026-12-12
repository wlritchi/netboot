package cli

import (
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/wlritchi/netboot/pixiecore"
)

// apiTestCmd returns a command with the flags of the api command, set
// from args.
func apiTestCmd(t *testing.T, args ...string) *cobra.Command {
	t.Helper()
	cmd := &cobra.Command{}
	cmd.Flags().String("listen-addr", "0.0.0.0", "")
	apiClientFlags(cmd)
	if err := cmd.Flags().Parse(args); err != nil {
		t.Fatalf("parsing %q: %s", args, err)
	}
	return cmd
}

func TestAPIClientFromFlags(t *testing.T) {
	var got http.Header
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
	}))
	defer api.Close()

	hostname, err := os.Hostname()
	if err != nil {
		t.Fatalf("os.Hostname: %s", err)
	}

	cases := []struct {
		name string
		args []string
		want map[string][]string
	}{
		{
			name: "defaults",
			want: map[string][]string{
				pixiecore.HeaderPixiecoreIP:       {"127.0.0.1"},
				pixiecore.HeaderPixiecoreHostname: {hostname},
			},
		},
		{
			name: "specific listen address",
			args: []string{"--listen-addr", "192.0.2.5"},
			want: map[string][]string{pixiecore.HeaderPixiecoreIP: {"192.0.2.5"}},
		},
		{
			name: "flags",
			args: []string{
				"--listen-addr", "192.0.2.5",
				"--api-pixiecore-ip", "2001:db8::1",
				"--api-pixiecore-hostname", "pxe1",
				"--api-header", "Authorization: Bearer abc",
				"--api-header", "x-extra:  one ",
				"--api-header", "X-Extra: two",
			},
			want: map[string][]string{
				pixiecore.HeaderPixiecoreIP:       {"2001:db8::1"},
				pixiecore.HeaderPixiecoreHostname: {"pxe1"},
				"Authorization":                   {"Bearer abc"},
				"X-Extra":                         {"one", "two"},
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client, err := apiClientFromFlags(apiTestCmd(t, c.args...), api.URL, time.Second)
			if err != nil {
				t.Fatalf("apiClientFromFlags: %s", err)
			}
			got = nil
			resp, err := client.Get(api.URL)
			if err != nil {
				t.Fatalf("GET: %s", err)
			}
			resp.Body.Close()
			for k, v := range c.want {
				if !slices.Equal(got.Values(k), v) {
					t.Errorf("%s = %q, want %q", k, got.Values(k), v)
				}
			}
		})
	}
}

func TestAPIClientFromFlagsErrors(t *testing.T) {
	cases := []struct {
		args    []string
		wantErr string
	}{
		{[]string{"--api-pixiecore-ip", "pxe1"}, "not an IP address"},
		{[]string{"--api-header", "NoColon"}, "not of the form"},
		{[]string{"--api-header", "Bad Name: x"}, "not of the form"},
		{[]string{"--api-header", "X-Foo: a\x01b"}, "control characters"},
		{[]string{"--api-header", "X-Pixiecore-IP: 192.0.2.1"}, "Pixiecore sets"},
		{[]string{"--api-header", "host: example.com"}, "Pixiecore sets"},
	}
	for _, c := range cases {
		_, err := apiClientFromFlags(apiTestCmd(t, c.args...), "http://127.0.0.1/", time.Second)
		if err == nil || !strings.Contains(err.Error(), c.wantErr) {
			t.Errorf("apiClientFromFlags(%q) error = %v, want one that contains %q", c.args, err, c.wantErr)
		}
	}
}
