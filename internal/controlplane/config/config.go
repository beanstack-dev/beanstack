package config

import (
	"beanstack/internal/controlplane/args"
	"fmt"
	"os"
	"strings"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/env/v2"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

type Config struct {
	Cluster        ClusterConfig
	Db             DbConfig
	CephConfigPath string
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
	if args.ConfigFilePath() != "" {
		_, err := os.Stat(args.ConfigFilePath())
		if err != nil {
			return fmt.Errorf("config file not found: %w", err)
		}

		err = k.Load(file.Provider(args.ConfigFilePath()), yaml.Parser())
		if err != nil {
			return fmt.Errorf("failed to load config file: %w", err)
		}
	}

	err := k.Load(env.Provider(".", env.Opt{
		Prefix: "BEANSTACK_CONTROLPLANE_",
		TransformFunc: func(k, v string) (string, any) {
			// Transform the key.
			k = strings.ReplaceAll(strings.ToLower(strings.TrimPrefix(k, "BEANSTACK_CONTROLPLANE_")), "_", ".")

			if strings.Contains(v, " ") {
				return k, strings.Split(v, " ")
			}

			return k, v
		},
	}), nil)
	if err != nil {
		return fmt.Errorf("failed to load env config: %w", err)
	}

	err = k.Unmarshal("", &C)
	if err != nil {
		return fmt.Errorf("failed to unmarshal config: %w", err)
	}

	err = setDefaults()
	if err != nil {
		return fmt.Errorf("failed to set defaults: %w", err)
	}

	return nil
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
