package args

import (
	"flag"
)

var configFilePath string
var environment string

func ConfigFilePath() string {
	return configFilePath
}

func IsProduction() bool {
	return environment == "PRODUCTION"
}

//goland:noinspection GoUnusedExportedFunction
func IsDevelopment() bool {
	return !IsProduction()
}

func Parse() {
	flag.StringVar(&configFilePath, "config", "/etc/beanstack/firecrackermanager.yaml", "The path for the config file.")
	flag.StringVar(&environment, "environment", "PRODUCTION", "The environment that this application is running in (can be PRODUCTION or DEVELOPMENT).")
	flag.Parse()
}
