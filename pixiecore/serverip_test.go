package pixiecore

import (
	"net"
	"testing"
)

func ipNet(s string) *net.IPNet {
	ip, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	n.IP = ip
	return n
}

func TestBoundIPv4(t *testing.T) {
	tests := []struct {
		addr net.Addr
		want net.IP
	}{
		{&net.UDPAddr{IP: net.ParseIP("192.168.1.20"), Port: 4011}, net.ParseIP("192.168.1.20")},
		{&net.UDPAddr{IP: net.IPv4zero, Port: 4011}, nil},
		{&net.UDPAddr{IP: net.IPv6unspecified, Port: 4011}, nil},
		{&net.UDPAddr{Port: 4011}, nil},
		{&net.UDPAddr{IP: net.ParseIP("2001:db8::1"), Port: 4011}, nil},
		{&net.TCPAddr{IP: net.ParseIP("192.168.1.20"), Port: 80}, nil},
	}
	for _, test := range tests {
		got := boundIPv4(test.addr)
		if !got.Equal(test.want) {
			t.Errorf("boundIPv4(%s) = %s, want %s", test.addr, got, test.want)
		}
	}
}

func TestServerIPUsesListenIP(t *testing.T) {
	// A nil interface makes sure that serverIP does not look at the
	// interface addresses when a listen address is set.
	s := &Server{listenIP: net.ParseIP("192.168.1.20").To4()}
	got, err := s.serverIP(nil)
	if err != nil {
		t.Fatalf("serverIP: %s", err)
	}
	if !got.Equal(net.ParseIP("192.168.1.20")) {
		t.Errorf("serverIP = %s, want 192.168.1.20", got)
	}
}

func TestFirstUsableIP(t *testing.T) {
	tests := []struct {
		addrs []net.Addr
		want  net.IP
	}{
		{
			[]net.Addr{ipNet("192.168.1.10/24"), ipNet("192.168.1.20/24")},
			net.ParseIP("192.168.1.10"),
		},
		{
			[]net.Addr{ipNet("2001:db8::1/64"), ipNet("169.254.1.1/16"), ipNet("10.0.0.1/8")},
			net.ParseIP("10.0.0.1"),
		},
		{
			[]net.Addr{ipNet("127.0.0.1/8"), ipNet("169.254.1.1/16")},
			net.ParseIP("169.254.1.1"),
		},
		{
			[]net.Addr{ipNet("127.0.0.1/8")},
			net.ParseIP("127.0.0.1"),
		},
	}
	for _, test := range tests {
		got, err := firstUsableIP(test.addrs)
		if err != nil {
			t.Errorf("firstUsableIP(%v): %s", test.addrs, err)
			continue
		}
		if !got.Equal(test.want) {
			t.Errorf("firstUsableIP(%v) = %s, want %s", test.addrs, got, test.want)
		}
	}

	if _, err := firstUsableIP([]net.Addr{ipNet("2001:db8::1/64")}); err == nil {
		t.Error("firstUsableIP with only IPv6 addresses did not return an error")
	}
}
