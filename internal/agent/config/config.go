package config

import (
	"beanstack/internal/agent/args"
	"beanstack/internal/shared/confighelper"
	"fmt"
	"os"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	NodeConfigPath string

	ImageStorageDirectory      string
	KernelStorageDirectory     string
	ConvertedOciImageDirectory string
	OciStorageDirectory        string

	ContainerManagerApi string
	QemuManagerApi      string
	MicroVmManagerApi   string
	NetworkManagerApi   string
	ImageManagerApi     string
	VolumeServiceApi    string
	StorageManagerApi   string

	Server ServerConfig
	Tls    TlsConfig

	Db         DbConfig
	Monitoring struct {
		Metrics          string
		HealthSocketPath string
	}
}

type ServerConfig struct {
	ManagementApi string
	MicroVmApi    string
	ContainerApi  string
	QemuApi       string
	MetadataApi   string
	DhcpApi       string
	DnsApi        string
	TerminalApi   string
}

type TlsConfig struct {
	CertificatePath    string
	PrivateKeyPath     string
	NoPeerVerification bool
}

type DbMode string

const (
	DbModeSqlite DbMode = "sqlite"
)

type DbConfig struct {
	Mode   DbMode
	Sqlite SqliteConfig
}

type SqliteConfig struct {
	File string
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
	if C.NodeConfigPath == "" {
		if args.IsProduction() {
			return fmt.Errorf("NodeConfigPath must be set in production")
		}

		C.NodeConfigPath = "/etc/beanstack/node.yaml"
	}

	if C.ImageStorageDirectory == "" {
		return fmt.Errorf("ImageStorageDirectory must be set")
	}

	if C.KernelStorageDirectory == "" {
		return fmt.Errorf("KernelStorageDirectory must be set")
	}

	if C.ConvertedOciImageDirectory == "" {
		return fmt.Errorf("ConvertedOciImageDirectory must be set")
	}

	if C.OciStorageDirectory == "" {
		return fmt.Errorf("OciStorageDirectory must be set")
	}

	if args.IsDevelopment() {
		err := os.MkdirAll(C.KernelStorageDirectory, 0755)
		if err != nil {
			return fmt.Errorf("failed to create kernel storage directory: %w", err)
		}

		err = os.MkdirAll(C.ImageStorageDirectory, 0755)
		if err != nil {
			return fmt.Errorf("failed to create image storage directory: %w", err)
		}

		err = os.MkdirAll(C.OciStorageDirectory, 0755)
		if err != nil {
			return fmt.Errorf("failed to create oci storage directory: %w", err)
		}
	}

	if C.NetworkManagerApi == "" {
		return fmt.Errorf("NetworkManagerApi must be set")
	}

	if C.QemuManagerApi == "" {
		return fmt.Errorf("QemuManagerApi must be set")
	}

	if C.MicroVmManagerApi == "" {
		return fmt.Errorf("MicroVmManagerApi must be set")
	}

	if C.ContainerManagerApi == "" {
		return fmt.Errorf("ContainerManagerApi must be set")
	}

	if C.VolumeServiceApi == "" {
		return fmt.Errorf("VolumeServiceApi must be set")
	}

	if C.StorageManagerApi == "" {
		return fmt.Errorf("StorageManagerApi must be set")
	}

	err := setServerDefaults()
	if err != nil {
		return fmt.Errorf("failed to set server defaults: %w", err)
	}

	err = setDbDefaults()
	if err != nil {
		return fmt.Errorf("failed to set db defaults: %w", err)
	}

	err = setTlsDefaults()
	if err != nil {
		return fmt.Errorf("failed to set tls defaults: %w", err)
	}

	return nil
}

func setServerDefaults() error {
	if C.Server.ManagementApi == "" {
		return fmt.Errorf("ManagementApi must be set")
	}

	if C.Server.MicroVmApi == "" {
		return fmt.Errorf("MicroVmApi must be set")
	}

	if C.Server.ContainerApi == "" {
		return fmt.Errorf("ContainerApi must be set")
	}

	if C.Server.QemuApi == "" {
		return fmt.Errorf("QemuApi must be set")
	}

	if C.Server.DhcpApi == "" {
		return fmt.Errorf("DhcpApi must be set")
	}

	if C.Server.DnsApi == "" {
		return fmt.Errorf("DnsApi must be set")
	}

	if C.Server.MetadataApi == "" {
		return fmt.Errorf("MetadataApi must be set")
	}

	if C.Server.TerminalApi == "" {
		return fmt.Errorf("TerminalApi must be set")
	}

	return nil
}

func setDbDefaults() error {
	switch C.Db.Mode {
	case DbModeSqlite:
		return setSqliteDefaults()

	default:
		return fmt.Errorf("unsupported db mode: %s", C.Db.Mode)
	}
}

func setSqliteDefaults() error {
	if C.Db.Sqlite.File == "" {
		C.Db.Sqlite.File = "beanstack.db"
	}

	return nil
}

func setTlsDefaults() error {
	if C.Tls.PrivateKeyPath == "" {
		if args.IsProduction() {
			return fmt.Errorf("Tls.PrivateKeyPath must be set in production")
		}

		C.Tls.PrivateKeyPath = "/etc/beanstack/agent.crt.key"
	}

	if C.Tls.CertificatePath == "" {
		if args.IsProduction() {
			return fmt.Errorf("Tls.CertificatePath must be set in production")
		}

		C.Tls.CertificatePath = "/etc/beanstack/agent.crt"
	}

	if C.Tls.NoPeerVerification && args.IsProduction() {
		return fmt.Errorf("Tls.NoPeerVerification must not be set in production")
	}

	return nil
}
