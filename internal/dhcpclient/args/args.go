package args

import (
	"beanstack/internal/shared/args"
	"flag"
	"fmt"
	"strings"
	"time"
)

type interfaceNames []string

func (n *interfaceNames) String() string {
	return strings.Join(*n, ",")
}

func (n *interfaceNames) Set(value string) error {
	if value == "" {
		return fmt.Errorf("interface name must not be empty")
	}

	*n = append(*n, value)

	return nil
}

type dhcpClientArgs struct {
	args.Environment
	interfaces     interfaceNames
	requestTimeout int
}

func (c *dhcpClientArgs) Register(fs *flag.FlagSet) {
	c.Environment.Register(fs)
	fs.Var(&c.interfaces, "interface", "The name of an interface to configure. Repeat once per interface.")
	fs.IntVar(&c.requestTimeout, "request-timeout", 10, "Timeout in seconds for a single dhcp exchange.")
}

var flags dhcpClientArgs

var IsProduction = flags.IsProduction

func GetInterfaceNames() []string {
	return flags.interfaces
}

func GetRequestTimeout() time.Duration {
	return time.Second * time.Duration(flags.requestTimeout)
}

func Parse() error {
	flags.Register(flag.CommandLine)
	flag.Parse()

	return validate()
}

func validate() error {
	if len(flags.interfaces) == 0 {
		return fmt.Errorf("at least one interface must be set")
	}

	if flags.requestTimeout <= 0 {
		return fmt.Errorf("requestTimeout must be positive")
	}

	return nil
}
