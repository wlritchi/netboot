package pixiecore

import (
	"testing"

	"github.com/wlritchi/netboot/dhcp4"
)

func TestValidatePXE(t *testing.T) {
	s := &Server{
		Ipxe: map[Firmware][]byte{
			FirmwareX86PC:   []byte("undionly"),
			FirmwareX86Ipxe: []byte("ipxe"),
			FirmwareEFI64:   []byte("ipxe-efi64"),
		},
	}

	tests := []struct {
		name      string
		arch      uint16
		userClass string
		want      Firmware
		wantErr   bool
	}{
		{name: "BIOS", arch: 0, want: FirmwareX86PC},
		{name: "BIOS with iPXE ROM", arch: 0, userClass: "iPXE", want: FirmwareX86Ipxe},
		{name: "x64 UEFI", arch: 7, want: FirmwareEFI64},
		// The server has no binary for 32-bit UEFI.
		{name: "IA32 UEFI", arch: 6, wantErr: true},
		{name: "unknown", arch: 0x99, wantErr: true},
	}
	for _, test := range tests {
		pkt := &dhcp4.Packet{
			Options: dhcp4.Options{
				93: []byte{byte(test.arch >> 8), byte(test.arch)},
			},
		}
		if test.userClass != "" {
			pkt.Options[77] = []byte(test.userClass)
		}
		got, err := s.validatePXE(pkt)
		if test.wantErr {
			if err == nil {
				t.Errorf("%s: validatePXE() = %d, want error", test.name, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: validatePXE() error: %s", test.name, err)
			continue
		}
		if got != test.want {
			t.Errorf("%s: validatePXE() = %d, want %d", test.name, got, test.want)
		}
	}
}
