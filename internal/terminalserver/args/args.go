package args

import (
	"flag"
	"fmt"
)

var environment string
var instanceId string
var agentTerminalApi string

func IsProduction() bool {
	return environment == "PRODUCTION"
}

func GetInstanceId() string {
	return instanceId
}

func GetAgentTerminalApi() string {
	return agentTerminalApi
}

func Parse() error {
	flag.StringVar(&environment, "environment", "PRODUCTION", "The environment that this application is running in (can be PRODUCTION or DEVELOPMENT).")
	flag.StringVar(&instanceId, "instanceId", "", "The id of the instance.")
	flag.StringVar(&agentTerminalApi, "agentTerminalApi", "", "The url of the agent terminal api.")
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

	return nil
}
