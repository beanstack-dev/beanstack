package config

import (
	"beanstack/internal/qemumanager/args"
	"beanstack/internal/shared/confighelper"
	"beanstack/internal/utils/files"
	"fmt"
	"net"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	TerminalServerAgentApi       string
	QemuServerAgentApi           string
	TerminalServerExecutablePath string
	QemuPath                     string
	SocketPath                   string
	ImageStorageDirectory        string
	InstanceStorageDirectory     string
	InstanceRuntimeDirectory     string
	OvmfFirmwarePath             string
	OvmfVarsPath                 string
	VxlanSourceAddress           string
	VxlanPort                    int
}

var C Config

var k = koanf.New(".")

func Init() error {
	return confighelper.InitHelper(
		k,
		"BEANSTACK_QEMUMANAGER_",
		args.ConfigFilePath(),
		&C,
		setDefaults,
	)
}

func setDefaults() error {
	if C.QemuPath == "" {
		return fmt.Errorf("QemuPath must be set")
	}

	if C.OvmfFirmwarePath == "" {
		return fmt.Errorf("OvmfFirmwarePath must be set")
	}

	if C.OvmfVarsPath == "" {
		return fmt.Errorf("OvmfVarsPath must be set")
	}

	if C.InstanceStorageDirectory == "" {
		return fmt.Errorf("InstanceStorageDirectory must be set")
	}

	if C.InstanceRuntimeDirectory == "" {
		return fmt.Errorf("InstanceRuntimeDirectory must be set")
	}

	if C.ImageStorageDirectory == "" {
		return fmt.Errorf("ImageStorageDirectory must be set")
	}

	if C.SocketPath == "" {
		return fmt.Errorf("SocketPath must be set")
	}

	exists, err := files.Exists(C.SocketPath)
	if err != nil {
		return fmt.Errorf("checking socket path: %w", err)
	}

	if exists {
		return fmt.Errorf("socket path %s exists already", C.SocketPath)
	}

	if C.VxlanPort == 0 {
		return fmt.Errorf("VxlanPort must be set")
	}

	if C.VxlanSourceAddress == "" {
		return fmt.Errorf("VxlanSourceAddress must be set")
	}

	ip := net.ParseIP(C.VxlanSourceAddress)
	if ip == nil {
		return fmt.Errorf("VxlanSourceAddress must be a valid IP address")
	}

	if C.TerminalServerExecutablePath == "" {
		return fmt.Errorf("TerminalServerExecutablePath must be set")
	}

	if C.TerminalServerAgentApi == "" {
		return fmt.Errorf("TerminalServerAgentApi must be set")
	}

	if C.QemuServerAgentApi == "" {
		return fmt.Errorf("QemuServerAgentApi must be set")
	}

	return nil
}
