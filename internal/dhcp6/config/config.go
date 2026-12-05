package config

import (
	"beanstack/internal/dhcp6/args"
	"beanstack/internal/shared/confighelper"
	"fmt"
	"net"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	AgentDhcpSocket     string
	MetadataBaseAddress net.IP
	MetadataIpv6Address net.IP
	Interface           string
	ServerMacAddress    HardwareAddr
	HealthSocketPath    string
}

type HardwareAddr net.HardwareAddr

func (h *HardwareAddr) UnmarshalText(text []byte) error {
	addr, err := net.ParseMAC(string(text))
	if err != nil {
		return err
	}

	*h = HardwareAddr(addr)

	return nil
}

var C Config

var k = koanf.New(".")

func Init() error {
	return confighelper.InitHelper(
		k,
		"BEANSTACK_DHCP6_",
		args.ConfigFilePath(),
		&C,
		setDefaults,
	)
}

func setDefaults() error {
	if C.AgentDhcpSocket == "" {
		return fmt.Errorf("AgentDhcpSocket must be set")
	}

	if C.MetadataBaseAddress == nil {
		return fmt.Errorf("MetadataBaseAddress must be set")
	}

	if C.MetadataIpv6Address == nil {
		return fmt.Errorf("MetadataIpv6Address must be set")
	}

	if C.Interface == "" {
		return fmt.Errorf("interface must be set")
	}

	if len(C.ServerMacAddress) != 6 {
		return fmt.Errorf("ServerMacAddress must be a 6 byte address")
	}

	if C.HealthSocketPath == "" {
		return fmt.Errorf("HealthSocketPath must be set")
	}

	return nil
}
