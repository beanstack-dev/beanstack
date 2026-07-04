package config

import (
	"beanstack/internal/controlplane/args"
	"beanstack/internal/shared/confighelper"
	"fmt"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	Server         ServerConfig
	SouthboundTls  SouthboundTlsConfig
	Cluster        ClusterConfig
	Nats           NatsConfig
	Db             DbConfig
	Images         ImagesConfig
	CephConfigPath string
	Metrics        struct {
		Address string
	}
}

type SouthboundTlsConfig struct {
	CertificatePath    string
	PrivateKeyPath     string
	NoPeerVerification bool
}

type ServerConfig struct {
	Northbound string
	Southbound string
	Cluster    string
}

type ClusterConfig struct {
	SouthboundAddress string
}

type NatsConfig struct {
	Address string
}

type DbMode string

const (
	DbModeRqlite DbMode = "rqlite"
)

type DbConfig struct {
	Mode   DbMode
	Rqlite RqliteConfig
}

type ImagesConfig struct {
	StoragePath string
	TempPath    string
}

type RqliteConfig struct {
	Address string
}

var C Config

var k = koanf.New(".")

func Init() error {
	return confighelper.InitHelper(
		k,
		"BEANSTACK_CONTROLPLANE_",
		args.ConfigFilePath(),
		&C,
		setDefaults,
	)
}

func setDefaults() error {
	err := setServerDefaults()
	if err != nil {
		return fmt.Errorf("setting cluster defaults: %w", err)
	}

	err = setClusterDefaults()
	if err != nil {
		return fmt.Errorf("setting cluster defaults: %w", err)
	}

	err = setDatabaseDefaults()
	if err != nil {
		return fmt.Errorf("setting database defaults: %w", err)
	}

	err = setSouthboundTlsDefaults()
	if err != nil {
		return fmt.Errorf("setting southbound tls defaults: %w", err)
	}

	err = setNatsDefaults()
	if err != nil {
		return fmt.Errorf("setting nats defaults: %w", err)
	}

	err = setImagesDefaults()
	if err != nil {
		return fmt.Errorf("setting images defaults: %w", err)
	}

	return nil
}

func setImagesDefaults() error {

	if C.Images.TempPath == "" {
		if args.IsProduction() {
			return fmt.Errorf("Images.TempPath must be set")
		}

		C.Images.TempPath = "/var/lib/beanstack/images-temp"
	}

	if C.Images.StoragePath == "" {
		if args.IsProduction() {
			return fmt.Errorf("Images.StoragePath must be set")
		}
		C.Images.StoragePath = "/var/lib/beanstack/images"
	}

	return nil
}

func setNatsDefaults() error {
	if C.Nats.Address == "" {
		if args.IsProduction() {
			return fmt.Errorf("Nats.Address must be set in production")
		}

		C.Nats.Address = "nats://localhost:4222"
	}

	return nil
}

func setServerDefaults() error {
	if C.Server.Southbound == "" {
		if args.IsProduction() {
			return fmt.Errorf("Cluster.SouthboundAddress must be set in production")
		}

		C.Server.Southbound = "tcp://localhost:4547"
	}

	if C.Server.Northbound == "" {
		if args.IsProduction() {
			return fmt.Errorf("Cluster.NorthboundAddress must be set in production")
		}

		C.Server.Northbound = "tcp://localhost:4546"
	}

	return nil
}

func setClusterDefaults() error {
	if C.Cluster.SouthboundAddress == "" {
		if args.IsProduction() {
			return fmt.Errorf("Cluster.SouthboundAddress must be set in production")
		}

		C.Cluster.SouthboundAddress = C.Server.Southbound
	}

	return nil
}

func setDatabaseDefaults() error {
	switch C.Db.Mode {
	case DbModeRqlite:
		err := setRqliteDefaults()
		if err != nil {
			return fmt.Errorf("failed to set rqlite defaults: %w", err)
		}

	default:
		return fmt.Errorf("unsupported db mode: %s", C.Db.Mode)
	}

	return nil
}

func setRqliteDefaults() error {
	if C.Db.Rqlite.Address == "" {
		if args.IsProduction() {
			return fmt.Errorf("Db.Rqlite.Address must be set in production")
		}

		C.Db.Rqlite.Address = "http://:4001"
	}

	return nil
}

func setSouthboundTlsDefaults() error {
	if C.SouthboundTls.PrivateKeyPath == "" {
		if args.IsProduction() {
			return fmt.Errorf("SouthboundTls.PrivateKeyPath must be set in production")
		}

		C.SouthboundTls.PrivateKeyPath = "/etc/beanstack/controlplane-southbound.crt.key"
	}

	if C.SouthboundTls.CertificatePath == "" {
		if args.IsProduction() {
			return fmt.Errorf("SouthboundTls.CertificatePath must be set in production")
		}

		C.SouthboundTls.CertificatePath = "/etc/beanstack/controlplane-southbound.crt"
	}

	if C.SouthboundTls.NoPeerVerification && args.IsProduction() {
		return fmt.Errorf("SouthboundTls.NoPeerVerification must not be set in production")
	}

	return nil
}
