package config

import (
	"beanstack/internal/dhcp/args"
	"beanstack/internal/shared/confighelper"
	"fmt"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	AgentDhcpSocket  string
	HealthSocketPath string
}

var C Config

var k = koanf.New(".")

func Init() error {
	return confighelper.InitHelper(
		k,
		"BEANSTACK_DHCP_",
		args.ConfigFilePath(),
		&C,
		setDefaults,
	)
}

func setDefaults() error {
	if C.AgentDhcpSocket == "" {
		return fmt.Errorf("AgentDhcpSocket must be set")
	}

	if C.HealthSocketPath == "" {
		return fmt.Errorf("HealthSocketPath must be set")
	}

	return nil
}
