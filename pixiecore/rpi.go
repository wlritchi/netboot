package pixiecore

import (
	"net"
	"strings"
)

// raspberryPiMACPrefixes are the MAC address blocks that the IEEE
// assigned to Raspberry Pi Ltd and to the Raspberry Pi Foundation, in
// the form that net.HardwareAddr.String returns. A prefix that ends in
// one hex digit is a 28-bit (MA-M) block.
var raspberryPiMACPrefixes = []string{
	"28:cd:c1",
	"2c:cf:67",
	"88:a2:9e",
	"98:fe:54",
	"b8:27:eb",
	"d8:3a:dd",
	"dc:a6:32",
	"e4:5f:01",
	"f0:40:af:9",
}

// isRaspberryPi reports whether mac belongs to a Raspberry Pi board.
//
// The Raspberry Pi bootrom sends PXE client architecture 0 and the
// vendor class "PXEClient:Arch:00000:UNDI:002001". These are the same
// values that x86 BIOS PXE ROMs send, so the MAC address is the only
// reliable way to tell the two apart.
func isRaspberryPi(mac net.HardwareAddr) bool {
	if len(mac) != 6 {
		return false
	}
	s := mac.String()
	for _, prefix := range raspberryPiMACPrefixes {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}
