package args

import (
	"beanstack/internal/shared/args"
	"flag"
)

var flags = args.WithConfig{DefaultConfigPath: "/etc/beanstack/dhcp6.yaml"}

var (
	ConfigFilePath = flags.ConfigFilePath
	IsProduction   = flags.IsProduction
)

func Parse() {
	flags.Register(flag.CommandLine)
	flag.Parse()
}
