package pixiecore

import (
	"fmt"
	"net"
	"testing"

	"github.com/wlritchi/netboot/dhcp4"
)

// pxeVendorClass is the vendor class that both x86 BIOS PXE ROMs and
// the Raspberry Pi bootrom send.
const pxeVendorClass = "PXEClient:Arch:00000:UNDI:002001"

func pxeDiscover(t *testing.T, mac string, arch uint16, vendorClass, userClass string) *dhcp4.Packet {
	t.Helper()
	hw, err := net.ParseMAC(mac)
	if err != nil {
		t.Fatal(err)
	}
	opts := dhcp4.Options{
		93: []byte{byte(arch >> 8), byte(arch)},
	}
	if vendorClass != "" {
		opts[60] = []byte(vendorClass)
	}
	if userClass != "" {
		opts[77] = []byte(userClass)
	}
	return &dhcp4.Packet{
		Type:          dhcp4.MsgDiscover,
		TransactionID: []byte{1, 2, 3, 4},
		HardwareAddr:  hw,
		Options:       opts,
	}
}

func TestValidateDHCP(t *testing.T) {
	tests := []struct {
		name        string
		mac         string
		arch        uint16
		vendorClass string
		userClass   string
		wantArch    Architecture
		wantFw      Firmware
	}{
		{"x86 BIOS PXE ROM", "00:1b:21:01:02:03", 0, pxeVendorClass, "", ArchIA32, FirmwareX86PC},
		{"x86 BIOS iPXE ROM", "52:54:00:01:02:03", 0, pxeVendorClass, "iPXE", ArchIA32, FirmwareX86Ipxe},
		{"x86 BIOS pixiecore iPXE", "00:1b:21:01:02:03", 0, pxeVendorClass, "pixiecore", ArchIA32, FirmwarePixiecoreIpxe},
		{"IA32 EFI", "00:1b:21:01:02:03", 6, "PXEClient:Arch:00006:UNDI:003016", "", ArchIA32, FirmwareEFI32},
		{"x64 EFI type 7", "00:1b:21:01:02:03", 7, "PXEClient:Arch:00007:UNDI:003016", "", ArchX64, FirmwareEFI64},
		{"x64 EFI type 9", "00:1b:21:01:02:03", 9, "PXEClient:Arch:00009:UNDI:003016", "", ArchX64, FirmwareEFI64},
		{"x64 EFI pixiecore iPXE", "00:1b:21:01:02:03", 7, "PXEClient:Arch:00007:UNDI:003016", "pixiecore", ArchX64, FirmwarePixiecoreIpxe},
		{"ARM64 EFI", "00:1b:21:01:02:03", 11, "PXEClient:Arch:00011:UNDI:003016", "", ArchARM64, FirmwareARM64EFI},
		{"ARM64 EFI HTTP", "00:1b:21:01:02:03", 19, "HTTPClient:Arch:00019:UNDI:003016", "", ArchARM64, FirmwareARM64EFI},
		{"Pi 4 bootrom", "dc:a6:32:01:02:03", 0, pxeVendorClass, "", ArchARM64, FirmwareRaspberryPi},
		{"Pi bootrom, 28-bit block", "f0:40:af:91:02:03", 0, pxeVendorClass, "", ArchARM64, FirmwareRaspberryPi},
		{"Pi UEFI", "dc:a6:32:01:02:03", 11, "PXEClient:Arch:00011:UNDI:003016", "", ArchARM64, FirmwareARM64EFI},
		{"Pi pixiecore iPXE", "dc:a6:32:01:02:03", 11, "PXEClient:Arch:00011:UNDI:003016", "pixiecore", ArchARM64, FirmwarePixiecoreIpxe},
		{"x86 next to Pi 28-bit block", "f0:40:af:a1:02:03", 0, pxeVendorClass, "", ArchIA32, FirmwareX86PC},
	}

	s := &Server{}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pkt := pxeDiscover(t, test.mac, test.arch, test.vendorClass, test.userClass)
			mach, fw, err := s.validateDHCP(pkt)
			if err != nil {
				t.Fatalf("validateDHCP: %s", err)
			}
			if mach.Arch != test.wantArch {
				t.Errorf("arch = %s, want %s", mach.Arch, test.wantArch)
			}
			if fw != test.wantFw {
				t.Errorf("firmware = %s, want %s", fw, test.wantFw)
			}
		})
	}
}

func TestOfferDHCP(t *testing.T) {
	serverIP := net.IPv4(192, 168, 1, 2).To4()
	s := &Server{HTTPPort: 80}

	t.Run("x86 BIOS PXE ROM", func(t *testing.T) {
		pkt := pxeDiscover(t, "00:1b:21:01:02:03", 0, pxeVendorClass, "")
		mach, fw, err := s.validateDHCP(pkt)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := s.offerDHCP(pkt, mach, serverIP, fw)
		if err != nil {
			t.Fatal(err)
		}
		if want := fmt.Sprintf("00:1b:21:01:02:03/%d", FirmwareX86PC); resp.BootFilename != want {
			t.Errorf("boot filename = %q, want %q", resp.BootFilename, want)
		}
		if resp.Options[dhcp4.OptTFTPServer] != nil || resp.Options[dhcp4.OptBootFile] != nil {
			t.Errorf("offer has options 66/67, which only the Raspberry Pi needs")
		}
	})

	t.Run("Pi bootrom", func(t *testing.T) {
		pkt := pxeDiscover(t, "dc:a6:32:01:02:03", 0, pxeVendorClass, "")
		mach, fw, err := s.validateDHCP(pkt)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := s.offerDHCP(pkt, mach, serverIP, fw)
		if err != nil {
			t.Fatal(err)
		}
		if got := string(resp.Options[dhcp4.OptTFTPServer]); got != "192.168.1.2" {
			t.Errorf("option 66 = %q, want %q", got, "192.168.1.2")
		}
		if got := string(resp.Options[dhcp4.OptBootFile]); got != "config.txt" {
			t.Errorf("option 67 = %q, want %q", got, "config.txt")
		}
	})

	t.Run("x86 pixiecore iPXE", func(t *testing.T) {
		pkt := pxeDiscover(t, "00:1b:21:01:02:03", 0, pxeVendorClass, "pixiecore")
		mach, fw, err := s.validateDHCP(pkt)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := s.offerDHCP(pkt, mach, serverIP, fw)
		if err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf("http://192.168.1.2:80/_/ipxe?arch=%d&mac=00:1b:21:01:02:03", ArchIA32)
		if resp.BootFilename != want {
			t.Errorf("boot filename = %q, want %q", resp.BootFilename, want)
		}
	})
}

func TestIsRaspberryPi(t *testing.T) {
	tests := []struct {
		mac  string
		want bool
	}{
		{"b8:27:eb:00:00:01", true},
		{"dc:a6:32:00:00:01", true},
		{"e4:5f:01:00:00:01", true},
		{"2c:cf:67:00:00:01", true},
		{"f0:40:af:9f:ff:ff", true},
		{"f0:40:af:8f:ff:ff", false},
		{"00:1b:21:00:00:01", false},
		{"52:54:00:00:00:01", false},
	}
	for _, test := range tests {
		mac, err := net.ParseMAC(test.mac)
		if err != nil {
			t.Fatal(err)
		}
		if got := isRaspberryPi(mac); got != test.want {
			t.Errorf("isRaspberryPi(%s) = %v, want %v", test.mac, got, test.want)
		}
	}
}
