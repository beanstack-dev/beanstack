package config

import (
	"beanstack/internal/controlplane/args"
	"beanstack/internal/shared/confighelper"
	"fmt"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	Cluster        ClusterConfig
	Db             DbConfig
	CephConfigPath string
	Metrics        struct {
		Address string
	}
}

type ClusterConfig struct {
	SouthboundAddress string
}

type DbMode string

const (
	DbModeRqlite DbMode = "rqlite"
)

type DbConfig struct {
	Mode   DbMode
	Rqlite RqliteConfig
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
	err := setClusterDefaults()
	if err != nil {
		return fmt.Errorf("setting cluster defaults: %w", err)
	}

	err = setDatabaseDefaults()
	if err != nil {
		return fmt.Errorf("setting database defaults: %w", err)
	}

	return nil
}

func setClusterDefaults() error {
	if C.Cluster.SouthboundAddress == "" {
		if args.IsProduction() {
			return fmt.Errorf("Cluster.SouthboundAddress must be set in production")
		}

		C.Cluster.SouthboundAddress = "http://localhost:4547"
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
