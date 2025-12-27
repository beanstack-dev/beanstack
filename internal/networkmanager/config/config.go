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
	SocketPath                 string
	BridgeAgentUnitNamePrefix  string
	BridgeAgentUserNamePrefix  string
	BridgeAgentVethPrefix      string
	BridgeAgentNetnsPathPrefix string
	BridgePrefix               string
	VxlanPrefix                string
	NetnsHelperPath            string
	BridgeAgentPath            string
	VxlanSource                net.IP
	VxlanPort                  int
	AgentAddresses             []net.IP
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

	exists, err := files.Exists(C.SocketPath)
	if err != nil {
		return fmt.Errorf("checking socket path: %w", err)
	}

	if exists {
		return fmt.Errorf("socket path %s exists already", C.SocketPath)
	}

	return nil
}
