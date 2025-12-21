package args

import (
	"flag"
)

var configFilePath string
var environment string
var socketPath string

func ConfigFilePath() string {
	return configFilePath
}

func SocketPath() string { return socketPath }

func IsProduction() bool {
	return environment == "PRODUCTION"
}

func IsDevelopment() bool {
	return !IsProduction()
}

func Parse() {
	flag.StringVar(&configFilePath, "config", "", "The path for the config file.")
	flag.StringVar(&environment, "environment", "PRODUCTION", "The environment that this application is running in (can be PRODUCTION or DEVELOPMENT).")
	flag.StringVar(&socketPath, "socket", "/tmp/beanstack-qemumanager.sock", "Listen on a unix socket at this path.")
	flag.Parse()
}
