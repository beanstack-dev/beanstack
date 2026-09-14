package config

import (
	"beanstack/internal/metadata/args"
	"beanstack/internal/shared/confighelper"
	"fmt"
	"net"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	MetadataBaseAddress  net.IP
	AgentMetadataSocket  string
	ExtensionRelaySocket string
	HealthSocketPath     string
}

var C Config

var k = koanf.New(".")

func Init() error {
	return confighelper.InitHelper(
		k,
		"BEANSTACK_METADATA_",
		args.ConfigFilePath(),
		&C,
		setDefaults,
	)
}

func setDefaults() error {
	if C.MetadataBaseAddress == nil {
		return fmt.Errorf("MetadataBaseAddress must be set in production")
	}

	if C.AgentMetadataSocket == "" {
		return fmt.Errorf("AgentMetadataSocket must be set")
	}

	if C.HealthSocketPath == "" {
		return fmt.Errorf("HealthSocketPath must be set")
	}

	return nil
}
