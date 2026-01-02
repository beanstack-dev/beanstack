package config

import (
	"beanstack/internal/metadata/args"
	"beanstack/internal/shared/confighelper"
	"fmt"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	MetadataEndpoint    string
	AgentMetadataSocket string
}

var C Config

var k = koanf.New(".")

func Init() error {
	return confighelper.InitHelper(
		k,
		"BEANSTACK_AGENT_",
		args.ConfigFilePath(),
		&C,
		setDefaults,
	)
}

func setDefaults() error {
	if C.MetadataEndpoint == "" {
		if args.IsProduction() {
			return fmt.Errorf("MetadataEndpoint must be set in production")
		}

		C.MetadataEndpoint = "http://localhost:4547"
	}

	if C.AgentMetadataSocket == "" {
		return fmt.Errorf("AgentMetadataSocket must be set")
	}

	return nil
}
