package driver

import "net"

type NetworkAdapter struct {
	name       string
	macAddress net.HardwareAddr
}

func NewTapNetworkAdapter(name string, macAddress net.HardwareAddr) NetworkAdapter {
	return NetworkAdapter{
		name:       name,
		macAddress: macAddress,
	}
}
