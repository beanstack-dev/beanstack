package args

import (
	"beanstack/internal/shared/args"
	"flag"
	"fmt"
	"strings"
	"time"
)

type terminalServerArgs struct {
	args.Environment
	instanceID         string
	agentTerminalAPI   string
	terminalSocketPath string
	socketPassing      bool
	idleTimeout        int
}

func (c *terminalServerArgs) Register(fs *flag.FlagSet) {
	c.Environment.Register(fs)
	fs.StringVar(&c.instanceID, "instance-id", "", "The id of the instance.")
	fs.StringVar(&c.agentTerminalAPI, "agent-terminal-api", "", "The url of the agent terminal api.")
	fs.StringVar(&c.terminalSocketPath, "terminal-socket-path", "", "The path to the unix socket for the terminal.")
	fs.IntVar(&c.idleTimeout, "idle-timeout", 5, "Timeout in seconds after which the program is closed, if no connection was accepted and after the connection was closed. Set to 0 to disable.")
	fs.BoolVar(&c.socketPassing, "socket-passing", false, "If enabled, the terminal server will read the a fd from the socket path instead of using the socket path as the pty socket.")
}

var flags terminalServerArgs

var IsProduction = flags.IsProduction

func GetInstanceID() string {
	return flags.instanceID
}

func GetAgentTerminalAPI() string {
	return flags.agentTerminalAPI
}

func GetTerminalSocketPath() string {
	return flags.terminalSocketPath
}

func IsSocketPassing() bool {
	return flags.socketPassing
}

func GetIdleTimeout() time.Duration {
	return time.Second * time.Duration(flags.idleTimeout)
}

func Parse() error {
	flags.Register(flag.CommandLine)
	flag.Parse()

	return validate()
}

func validate() error {
	if flags.instanceID == "" {
		return fmt.Errorf("instanceId must be set")
	}

	if flags.agentTerminalAPI == "" {
		return fmt.Errorf("agentTerminalApi must be set")
	}

	if flags.terminalSocketPath == "" {
		return fmt.Errorf("terminalSocketPath must be set")
	}

	if strings.HasPrefix(flags.terminalSocketPath, "unix://") {
		return fmt.Errorf("must be an absolute path to a unix socket, not a unix url: %s", flags.terminalSocketPath)
	}

	return nil
}
