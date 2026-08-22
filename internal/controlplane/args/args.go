package args

import (
	"beanstack/internal/shared/args"
	"flag"
)

type controlPlaneArgs struct {
	args.WithConfig
	singleNode bool
}

func (c *controlPlaneArgs) Register(fs *flag.FlagSet) {
	c.WithConfig.Register(fs)
	fs.BoolVar(&c.singleNode, "single-node", false, "Whether to run in single-node mode.")
}

var flags = controlPlaneArgs{WithConfig: args.WithConfig{DefaultConfigPath: "/etc/beanstack/controlplane.yaml"}}

var (
	ConfigFilePath = flags.ConfigFilePath
	IsProduction   = flags.IsProduction
)

func IsSingleNode() bool {
	return flags.singleNode
}

func Parse() {
	flags.Register(flag.CommandLine)
	flag.Parse()
}
