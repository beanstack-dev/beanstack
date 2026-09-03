package config

import (
	"beanstack/internal/networkmanager/args"
	"beanstack/internal/shared/confighelper"
	"beanstack/internal/utils/files"
	"fmt"
	"net"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	SocketPath                     string
	ParentInterface                string
	CreateParentInterface          bool
	MetadataInterface              string
	MetadataSourceAddressBase      net.IP
	MetadataDestinationAddressBase net.IP
	MetadataMacAddress             HardwareAddr
	MetadataIpv4Address            net.IP
	MetadataIpv6Address            net.IP
	DhcpServiceIpv4Address         net.IP
	DhcpRelayIpv4Address           net.IP
	DhcpClientExecutablePath       string
	RouterAdvertiserExecutablePath string
	HealthSocketPath               string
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
		"BEANSTACK_NETWORKMANAGER_",
		args.ConfigFilePath(),
		&C,
		setDefaults,
	)
}

func setDefaults() error {
	if C.SocketPath == "" {
		return fmt.Errorf("SocketPath must be set")
	}

	if C.DhcpClientExecutablePath == "" {
		return fmt.Errorf("DhcpClientExecutablePath must be set")
	}

	if C.RouterAdvertiserExecutablePath == "" {
		return fmt.Errorf("RouterAdvertiserExecutablePath must be set")
	}

	exists, err := files.Exists(C.SocketPath)
	if err != nil {
		return fmt.Errorf("checking socket path: %w", err)
	}

	if exists {
		return fmt.Errorf("socket path %s exists already", C.SocketPath)
	}

	if C.MetadataSourceAddressBase == nil {
		return fmt.Errorf("MetadataSourceAddressBase must be set")
	}

	if C.MetadataDestinationAddressBase == nil {
		return fmt.Errorf("MetadataDestinationAddressBase must be set")
	}

	if C.MetadataMacAddress == nil {
		return fmt.Errorf("MetadataMacAddress must be set")
	}

	if C.MetadataIpv4Address == nil {
		return fmt.Errorf("MetadataIpv4Address must be set")
	}

	if C.MetadataIpv6Address == nil {
		return fmt.Errorf("MetadataIpv6Address must be set")
	}

	return nil
}
