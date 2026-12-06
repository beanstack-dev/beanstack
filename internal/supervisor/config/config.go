package config

import (
	"beanstack/internal/shared/confighelper"
	"beanstack/internal/supervisor/args"
	"fmt"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	HealthAPI     string
	SupervisorAPI string

	HealthEndpointPort int
	MgmtEndpointPort   int

	RootCertificatePath string
	PrivateKeyPath      string
	LeafCertificatePath string
	NoPeerVerification  bool

	NodeConfigPath string

	AgentHealth            string
	ContainerManagerHealth string
	MicroVMManagerHealth   string
	QemuManagerHealth      string
	NetworkManagerHealth   string
	StorageManagerHealth   string
	VolumeServiceHealth    string
	MetadataServiceHealth  string
	MetadataRelayHealth    string
	DhcpHealth             string
	Dhcp6Health            string
	DNSHealth              string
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

	if C.HealthAPI == "" {
		return fmt.Errorf("HealthApi must be set")
	}

	if C.HealthEndpointPort < 1 || C.HealthEndpointPort > 65535 {
		return fmt.Errorf("HealthEndpointPort must be between 1 and 65535")
	}

	if C.MgmtEndpointPort < 1 || C.MgmtEndpointPort > 65535 {
		return fmt.Errorf("MgmtEndpointPort must be between 1 and 65535")
	}

	if C.SupervisorAPI == "" {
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

	if C.MicroVMManagerHealth == "" {
		return fmt.Errorf("MicroVMManagerHealth must be set")
	}

	if C.QemuManagerHealth == "" {
		return fmt.Errorf("QemuManagerHealth must be set")
	}

	if C.NetworkManagerHealth == "" {
		return fmt.Errorf("NetworkManagerHealth must be set")
	}

	if C.StorageManagerHealth == "" {
		return fmt.Errorf("StorageManagerHealth must be set")
	}

	if C.VolumeServiceHealth == "" {
		return fmt.Errorf("VolumeServiceHealth must be set")
	}

	if C.MetadataServiceHealth == "" {
		return fmt.Errorf("MetadataServiceHealth must be set")
	}

	if C.MetadataRelayHealth == "" {
		return fmt.Errorf("MetadataRelayHealth must be set")
	}

	if C.DhcpHealth == "" {
		return fmt.Errorf("DhcpHealth must be set")
	}

	if C.Dhcp6Health == "" {
		return fmt.Errorf("Dhcp6Health must be set")
	}

	if C.DNSHealth == "" {
		return fmt.Errorf("DNSHealth must be set")
	}

	return nil
}
