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

	ContainerManagerAPI string
	QemuManagerAPI      string
	MicroVMManagerAPI   string
	NetworkManagerAPI   string
	VolumeServiceAPI    string
	StorageManagerAPI   string

	Server ServerConfig
	TLS    TLSConfig

	Db         DbConfig
	Monitoring struct {
		HealthSocketPath string
	}
}

type ServerConfig struct {
	ManagementAPI string
	MicroVMAPI    string
	ContainerAPI  string
	QemuAPI       string
	MetadataAPI   string
	DhcpAPI       string
	DNSAPI        string
	TerminalAPI   string
}

type TLSConfig struct {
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
		err := os.MkdirAll(C.KernelStorageDirectory, 0o755)
		if err != nil {
			return fmt.Errorf("failed to create kernel storage directory: %w", err)
		}

		err = os.MkdirAll(C.ImageStorageDirectory, 0o755)
		if err != nil {
			return fmt.Errorf("failed to create image storage directory: %w", err)
		}

		err = os.MkdirAll(C.OciStorageDirectory, 0o755)
		if err != nil {
			return fmt.Errorf("failed to create oci storage directory: %w", err)
		}
	}

	if C.NetworkManagerAPI == "" {
		return fmt.Errorf("NetworkManagerApi must be set")
	}

	if C.QemuManagerAPI == "" {
		return fmt.Errorf("QemuManagerApi must be set")
	}

	if C.MicroVMManagerAPI == "" {
		return fmt.Errorf("MicroVmManagerApi must be set")
	}

	if C.ContainerManagerAPI == "" {
		return fmt.Errorf("ContainerManagerApi must be set")
	}

	if C.VolumeServiceAPI == "" {
		return fmt.Errorf("VolumeServiceApi must be set")
	}

	if C.StorageManagerAPI == "" {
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

	err = setTLSDefaults()
	if err != nil {
		return fmt.Errorf("failed to set tls defaults: %w", err)
	}

	return nil
}

func setServerDefaults() error {
	if C.Server.ManagementAPI == "" {
		return fmt.Errorf("ManagementApi must be set")
	}

	if C.Server.MicroVMAPI == "" {
		return fmt.Errorf("MicroVmApi must be set")
	}

	if C.Server.ContainerAPI == "" {
		return fmt.Errorf("ContainerApi must be set")
	}

	if C.Server.QemuAPI == "" {
		return fmt.Errorf("QemuApi must be set")
	}

	if C.Server.DhcpAPI == "" {
		return fmt.Errorf("DhcpApi must be set")
	}

	if C.Server.DNSAPI == "" {
		return fmt.Errorf("DnsApi must be set")
	}

	if C.Server.MetadataAPI == "" {
		return fmt.Errorf("MetadataApi must be set")
	}

	if C.Server.TerminalAPI == "" {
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

func setTLSDefaults() error {
	if C.TLS.PrivateKeyPath == "" {
		if args.IsProduction() {
			return fmt.Errorf("Tls.PrivateKeyPath must be set in production")
		}

		C.TLS.PrivateKeyPath = "/etc/beanstack/agent.crt.key"
	}

	if C.TLS.CertificatePath == "" {
		if args.IsProduction() {
			return fmt.Errorf("Tls.CertificatePath must be set in production")
		}

		C.TLS.CertificatePath = "/etc/beanstack/agent.crt"
	}

	if C.TLS.NoPeerVerification && args.IsProduction() {
		return fmt.Errorf("Tls.NoPeerVerification must not be set in production")
	}

	return nil
}
