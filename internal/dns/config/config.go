package config

import (
	"beanstack/internal/dns/args"
	"beanstack/internal/shared/confighelper"
	"fmt"
	"net"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	AgentDNSSocket      string
	MetadataBaseAddress net.IP
	HealthSocketPath    string
}

var C Config

var k = koanf.New(".")

func Init() error {
	return confighelper.InitHelper(
		k,
		"BEANSTACK_DNS_",
		args.ConfigFilePath(),
		&C,
		setDefaults,
	)
}

func setDefaults() error {
	if C.AgentDNSSocket == "" {
		return fmt.Errorf("AgentDnsSocket must be set")
	}

	if C.MetadataBaseAddress == nil {
		return fmt.Errorf("MetadataBaseAddress must be set")
	}

	if C.HealthSocketPath == "" {
		return fmt.Errorf("HealthSocketPath must be set")
	}

	return nil
}
