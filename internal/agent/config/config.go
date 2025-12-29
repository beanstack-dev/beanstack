package config

import (
	"beanstack/internal/agent/args"
	"beanstack/internal/shared/confighelper"
	"fmt"
	"os"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	ImageStorageDirectory     string
	ImageTempStorageDirectory string
	QemuManagerSocketPath     string
	NetworkManagerSocketPath  string
	Db                        DbConfig
	Metrics                   struct {
		Address string
	}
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

	if C.NetworkManagerSocketPath == "" {
		return fmt.Errorf("NetworkManagerSocketPath must be set")
	}

	if C.QemuManagerSocketPath == "" {
		return fmt.Errorf("QemuManagerSocketPath must be set")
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
