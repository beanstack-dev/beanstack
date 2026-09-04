package stamp

import (
	"bytes"
	"encoding/binary"
	"net"
)

const (
	prefixLength = 6
	macOffset    = 6
	indexOffset  = 12
)

func Encode(base net.IP, mac net.HardwareAddr, interfaceIndex uint32) net.IP {
	address := make(net.IP, net.IPv6len)
	copy(address, base.To16()[:prefixLength])
	copy(address[macOffset:], mac)
	binary.BigEndian.PutUint32(address[indexOffset:], interfaceIndex)

	return address
}

func Decode(base net.IP, address net.IP) (net.HardwareAddr, uint32, bool) {
	address16 := address.To16()
	if address16 == nil {
		return nil, 0, false
	}

	if !bytes.Equal(address16[:prefixLength], base.To16()[:prefixLength]) {
		return nil, 0, false
	}

	mac := net.HardwareAddr(address16[macOffset:indexOffset])
	interfaceIndex := binary.BigEndian.Uint32(address16[indexOffset:])

	return mac, interfaceIndex, true
}
