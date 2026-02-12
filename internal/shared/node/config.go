package node

type Config struct {
	ControlPlaneAddress     string `yaml:"controlPlaneAddress"`
	ControlPlaneFingerprint string `yaml:"controlPlaneFingerprint"`
}
