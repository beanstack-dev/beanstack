package args

import (
	"flag"
	"fmt"
	"strings"
)

var environment string
var instanceId string
var agentTerminalApi string
var terminalSocketPath string

func IsProduction() bool {
	return environment == "PRODUCTION"
}

func GetInstanceId() string {
	return instanceId
}

func GetAgentTerminalApi() string {
	return agentTerminalApi
}

func GetTerminalSocketPath() string {
	return terminalSocketPath
}

func Parse() error {
	flag.StringVar(&environment, "environment", "PRODUCTION", "The environment that this application is running in (can be PRODUCTION or DEVELOPMENT).")
	flag.StringVar(&instanceId, "instanceId", "", "The id of the instance.")
	flag.StringVar(&agentTerminalApi, "agentTerminalApi", "", "The url of the agent terminal api.")
	flag.StringVar(&terminalSocketPath, "terminalSocketPath", "", "The path to the unix socket for the terminal.")
	flag.Parse()

	return validate()
}

func validate() error {
	if instanceId == "" {
		return fmt.Errorf("instanceId must be set")
	}

	if agentTerminalApi == "" {
		return fmt.Errorf("agentTerminalApi must be set")
	}

	if terminalSocketPath == "" {
		return fmt.Errorf("terminalSocketPath must be set")
	}

	if strings.HasPrefix(terminalSocketPath, "unix://") {
		return fmt.Errorf("must be an absolute path to a unix socket, not a unix url: %s", terminalSocketPath)
	}

	return nil
}
