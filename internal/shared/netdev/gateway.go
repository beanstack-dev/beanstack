package netdev

import "net"

func GatewayMacAddress(segmentID int) net.HardwareAddr {
	return net.HardwareAddr{0x02, 0xbe, 0xef, 0x00, byte(segmentID >> 8), byte(segmentID)} //nolint:gosec // The MAC carries the low 16 bits of the segment id.
}

func GatewayLinkLocalAddress(segmentID int) net.IP {
	return LinkLocalFromMac(GatewayMacAddress(segmentID))
}

func LinkLocalFromMac(mac net.HardwareAddr) net.IP {
	return net.IP{
		0xfe, 0x80, 0, 0, 0, 0, 0, 0,
		mac[0] ^ 0x02, mac[1], mac[2], 0xff, 0xfe, mac[3], mac[4], mac[5],
	}
}
