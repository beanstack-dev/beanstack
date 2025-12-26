package args

import (
	"errors"
	"flag"
)

var environment string
var vni int
var agentSocketPath string

func IsProduction() bool {
	return environment == "PRODUCTION"
}

func Vni() int {
	return vni
}

func AgentSocketPath() string {
	return agentSocketPath
}

func Parse() error {
	flag.StringVar(&environment, "environment", "PRODUCTION", "The environment that this application is running in (can be PRODUCTION or DEVELOPMENT).")
	flag.IntVar(&vni, "vni", -1, "The virtual network id to pass to the agent socket when querying it")
	flag.StringVar(&agentSocketPath, "agent-sock", "", "Path to the beanstack agent socket (for querying metadata, DHCP and DNS information)")
	flag.Parse()

	return validate()
}

func validate() error {
	if Vni() == -1 {
		return errors.New("missing vni")
	}

	if AgentSocketPath() == "" {
		return errors.New("missing agent-sock")
	}

	return nil
}
