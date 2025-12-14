package config

import (
	"beanstack/internal/agent/args"
	"fmt"
	"os"
	"strings"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/env/v2"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

type Config struct {
	RootDiskStoragePath string
	Db                  DbConfig
	Orchestrator        OrchestratorConfig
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

type OrchestratorConfig struct {
	OvmfFirmwarePath         string
	OvmfVarsPath             string
	InstanceStorageDirectory string
	ImageStorageDirectory    string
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
		Prefix: "BEANSTACK_AGENT_",
		TransformFunc: func(k, v string) (string, any) {
			// Transform the key.
			k = strings.ReplaceAll(strings.ToLower(strings.TrimPrefix(k, "BEANSTACK_AGENT_")), "_", ".")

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
	if C.RootDiskStoragePath == "" {
		return fmt.Errorf("RootDiskStoragePath must be set")
	}

	err := setDbDefaults()
	if err != nil {
		return fmt.Errorf("failed to set db defaults: %w", err)
	}

	err = setOrchestratorConfig()
	if err != nil {
		return fmt.Errorf("failed to set orchestrator config: %w", err)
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

func setOrchestratorConfig() error {
	if C.Orchestrator.InstanceStorageDirectory == "" {
		return fmt.Errorf("Orchestrator.InstanceStorageDirectory must be set")
	}

	if C.Orchestrator.ImageStorageDirectory == "" {
		return fmt.Errorf("Orchestrator.ImageStorageDirectory must be set")
	}

	if args.IsDevelopment() {
		err := os.MkdirAll(C.Orchestrator.InstanceStorageDirectory, 0755)
		if err != nil {
			return err
		}

		err = os.MkdirAll(C.Orchestrator.ImageStorageDirectory, 0755)
		if err != nil {
			return err
		}
	}

	if C.Orchestrator.OvmfFirmwarePath == "" {
		if args.IsProduction() {
			return fmt.Errorf("Orchestrator.OvmfFirmwarePath must be set in production")
		}

		C.Orchestrator.OvmfFirmwarePath = "/usr/share/edk2/ovmf/OVMF_CODE.fd"
	}

	if C.Orchestrator.OvmfVarsPath == "" {
		if args.IsProduction() {
			return fmt.Errorf("Orchestrator.OvmfVarsPath must be set in production")
		}

		C.Orchestrator.OvmfVarsPath = "/usr/share/edk2/ovmf/OVMF_VARS.fd"
	}

	return nil
}
