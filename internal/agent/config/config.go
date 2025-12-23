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
	ImageStorageDirectory     string
	ImageTempStorageDirectory string
	QemuManagerSocketPath     string
	Db                        DbConfig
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
	if C.ImageStorageDirectory == "" {
		return fmt.Errorf("ImageStorageDirectory must be set")
	}

	if C.ImageTempStorageDirectory == "" {
		return fmt.Errorf("ImageTempStorageDirectory must be set")
	}

	if args.IsDevelopment() {
		err := os.MkdirAll(C.ImageStorageDirectory, 0755)
		if err != nil {
			return err
		}

		err = os.MkdirAll(C.ImageTempStorageDirectory, 0755)
		if err != nil {
			return err
		}
	}

	err := setDbDefaults()
	if err != nil {
		return fmt.Errorf("failed to set db defaults: %w", err)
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
