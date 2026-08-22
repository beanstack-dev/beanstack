package args

import (
	"beanstack/internal/shared/args"
	"flag"
)

var flags = args.WithConfig{DefaultConfigPath: "/etc/beanstack/firecrackermanager.yaml"}

var (
	ConfigFilePath = flags.ConfigFilePath
	IsProduction   = flags.IsProduction
	IsDevelopment  = flags.IsDevelopment
)

func Parse() {
	flags.Register(flag.CommandLine)
	flag.Parse()
}
