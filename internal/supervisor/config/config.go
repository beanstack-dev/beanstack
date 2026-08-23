package config

import (
	"beanstack/internal/shared/confighelper"
	"beanstack/internal/supervisor/args"
	"fmt"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	HealthApi     string
	SupervisorApi string

	HealthEndpointPort int
	MgmtEndpointPort   int

	RootCertificatePath string
	PrivateKeyPath      string
	LeafCertificatePath string
	NoPeerVerification  bool

	NodeConfigPath string

	AgentHealth                  string
	ContainerManagerHealth       string
	MicroVmManagerHealth         string
	CloudHypervisorManagerHealth string
	QemuManagerHealth            string
	ImageManagerHealth           string
	NetworkManagerHealth         string
	MetadataServiceHealth        string
}

var C Config

var k = koanf.New(".")

func Init() error {
	return confighelper.InitHelper(
		k,
		"BEANSTACK_SUPERVISOR_",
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

	if C.HealthApi == "" {
		return fmt.Errorf("HealthApi must be set")
	}

	if C.SupervisorApi == "" {
		return fmt.Errorf("SupervisorApi must be set")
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

	if C.AgentHealth == "" {
		return fmt.Errorf("AgentHealth must be set")
	}

	if C.ContainerManagerHealth == "" {
		return fmt.Errorf("ContainerManagerHealth must be set")
	}

	if C.MicroVmManagerHealth == "" {
		return fmt.Errorf("MicroVmManagerHealth must be set")
	}

	if C.CloudHypervisorManagerHealth == "" {
		return fmt.Errorf("CloudHypervisorManagerHealth must be set")
	}

	if C.QemuManagerHealth == "" {
		return fmt.Errorf("QemuManagerHealth must be set")
	}

	if C.ImageManagerHealth == "" {
		return fmt.Errorf("ImageManagerHealth must be set")
	}

	if C.NetworkManagerHealth == "" {
		return fmt.Errorf("NetworkManagerHealth must be set")
	}

	if C.MetadataServiceHealth == "" {
		return fmt.Errorf("MetadataServiceHealth must be set")
	}

	return nil
}
