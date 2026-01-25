package args

import (
	"flag"
	"fmt"
	"strings"
	"time"
)

var environment string
var instanceId string
var agentTerminalApi string
var terminalSocketPath string
var socketPassing bool
var idleTimeout int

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

func IsSocketPassing() bool {
	return socketPassing
}

func GetIdleTimeout() time.Duration {
	return time.Second * time.Duration(idleTimeout)
}

func Parse() error {
	flag.StringVar(&environment, "environment", "PRODUCTION", "The environment that this application is running in (can be PRODUCTION or DEVELOPMENT).")
	flag.StringVar(&instanceId, "instance-id", "", "The id of the instance.")
	flag.StringVar(&agentTerminalApi, "agent-terminal-api", "", "The url of the agent terminal api.")
	flag.StringVar(&terminalSocketPath, "terminal-socket-path", "", "The path to the unix socket for the terminal.")
	flag.IntVar(&idleTimeout, "idle-timeout", 5, "Timeout in seconds after which the program is closed, if no connection was accepted and after the connection was closed. Set to 0 to disable.")
	flag.BoolVar(&socketPassing, "socket-passing", false, "If enabled, the terminal server will read the a fd from the socket path instead of using the socket path as the pty socket.")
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
