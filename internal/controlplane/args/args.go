package args

import "flag"

var configFilePath string
var environment string
var singleNode bool

func ConfigFilePath() string {
	return configFilePath
}

func IsProduction() bool {
	return environment == "PRODUCTION"
}

func IsSingleNode() bool {
	return singleNode
}

func Parse() {
	flag.StringVar(&configFilePath, "config", "/etc/beanstack/controlplane.yaml", "The path for the config file.")
	flag.StringVar(&environment, "environment", "PRODUCTION", "The environment that this application is running in (can be PRODUCTION or DEVELOPMENT).")
	flag.BoolVar(&singleNode, "single-node", false, "Whether to run in single-node mode.")
	flag.Parse()
}
