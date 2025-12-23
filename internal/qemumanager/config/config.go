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
	SocketPath               string
	ImageStorageDirectory    string
	InstanceStorageDirectory string
	OvmfFirmwarePath         string
	OvmfVarsPath             string
	VxlanSourceAddress       string
	VxlanPort                int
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

	if C.OvmfFirmwarePath == "" {
		if args.IsProduction() {
			return fmt.Errorf("OvmfFirmwarePath must be set in production")
		}

		C.OvmfFirmwarePath = "/usr/share/edk2/ovmf/OVMF_CODE.fd"
	}

	if C.OvmfVarsPath == "" {
		if args.IsProduction() {
			return fmt.Errorf("OvmfVarsPath must be set in production")
		}

		C.OvmfVarsPath = "/usr/share/edk2/ovmf/OVMF_VARS.fd"
	}

	if C.InstanceStorageDirectory == "" {
		return fmt.Errorf("InstanceStorageDirectory must be set")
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

	return nil
}
