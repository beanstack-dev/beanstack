package args

import (
	"flag"
)

var configFilePath string
var environment string

func IsProduction() bool {
	return environment == "PRODUCTION"
}

func ConfigFilePath() string {
	return configFilePath
}

func Parse() {
	flag.StringVar(&configFilePath, "config", "/etc/beanstack/metadata.yaml", "The path for the config file.")
	flag.StringVar(&environment, "environment", "PRODUCTION", "The environment that this application is running in (can be PRODUCTION or DEVELOPMENT).")
	flag.Parse()
}
