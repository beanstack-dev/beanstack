package config

import (
	"beanstack/internal/osmanager/args"
	"beanstack/internal/shared/confighelper"
	"fmt"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	OsApi      string
	MetricsApi string

	RootCertificatePath string
	PrivateKeyPath      string
	LeafCertificatePath string
	NoPeerVerification  bool

	NodeConfigPath string
}

var C Config

var k = koanf.New(".")

func Init() error {
	return confighelper.InitHelper(
		k,
		"BEANSTACK_OSMANAGER_",
		args.ConfigFilePath(),
		&C,
		setDefaults,
	)
}

func setDefaults() error {
	if C.NodeConfigPath == "" {
		if args.IsProduction() {
			return fmt.Errorf("NodeConfigPath must be set")
		}

		C.NodeConfigPath = "/etc/beanstack/node.yaml"
	}

	if C.OsApi == "" {
		return fmt.Errorf("OsApi must be set")
	}

	if C.LeafCertificatePath == "" {
		return fmt.Errorf("LeafCertificatePath must be set")
	}

	if C.RootCertificatePath == "" {
		return fmt.Errorf("RootCertificatePath must be set")
	}

	if C.PrivateKeyPath == "" {
		return fmt.Errorf("PrivateKeyPath must be set")
	}

	return nil
}
