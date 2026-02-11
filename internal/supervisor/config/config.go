package config

import (
	"beanstack/internal/qemumanager/args"
	"beanstack/internal/shared/confighelper"
	"fmt"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	SupervisorApi       string
	RootCertificatePath string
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
	if C.SupervisorApi == "" {
		return fmt.Errorf("SupervisorApi must be set")
	}

	return nil
}
