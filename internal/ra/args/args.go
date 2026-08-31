package args

import (
	"beanstack/internal/shared/args"
	"flag"
	"fmt"
	"net/netip"
)

type raArgs struct {
	args.Environment
	device string
	prefix string
}

func (c *raArgs) Register(fs *flag.FlagSet) {
	c.Environment.Register(fs)
	fs.StringVar(&c.device, "device", "", "The gateway device to advertise on.")
	fs.StringVar(&c.prefix, "prefix", "", "The on-link prefix to advertise, in CIDR form.")
}

var flags raArgs

var IsProduction = flags.IsProduction

func Parse() error {
	flags.Register(flag.CommandLine)
	flag.Parse()

	return validate()
}

func validate() error {
	if flags.device == "" {
		return fmt.Errorf("device must not be empty")
	}

	_, err := netip.ParsePrefix(flags.prefix)
	if err != nil {
		return fmt.Errorf("parsing prefix %q: %w", flags.prefix, err)
	}

	return nil
}

func GetDevice() string {
	return flags.device
}

func GetPrefix() netip.Prefix {
	prefix, _ := netip.ParsePrefix(flags.prefix)

	return prefix
}
