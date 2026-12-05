package network

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/cliError"
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
)

var ModifyCommandOptions struct {
	Identifier     string
	Name           string
	DnsMode        string
	DnsNameservers []string
}

func ModifyCommand() *cli.Command {
	return &cli.Command{
		Name:    "modify",
		Usage:   "modify a network: rename it (only while nothing is attached) or change its dns settings",
		Action:  modifyCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &ModifyCommandOptions.Identifier,
				UsageText:   "identifier of the network to modify",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier>",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "name",
				Usage:       "new name for the network, only allowed while the network has no attached instances",
				Destination: &ModifyCommandOptions.Name,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "dns-mode",
				Usage:       "which dns servers instances on this network are told about: default (the platform default, currently none), none (never advertise any) or custom (advertise exactly --dns-nameservers)",
				DefaultText: "custom when --dns-nameservers is set",
				Destination: &ModifyCommandOptions.DnsMode,
				OnlyOnce:    true,
			},
			&cli.StringSliceFlag{
				Name:        "dns-nameservers",
				Usage:       "comma-separated IPv4 dns server addresses to advertise, requires --dns-mode=custom",
				Destination: &ModifyCommandOptions.DnsNameservers,
			},
		},
	}
}

func buildModifyDnsMode() (types.DnsMode, error) {
	switch ModifyCommandOptions.DnsMode {
	case "default":
		return types.DnsMode_DnsDefault, nil
	case "none":
		return types.DnsMode_DnsNone, nil
	case "custom":
		return types.DnsMode_DnsCustom, nil
	case "":
		if len(ModifyCommandOptions.DnsNameservers) > 0 {
			return types.DnsMode_DnsCustom, nil
		}

		return types.DnsMode_DnsDefault, nil
	default:
		return 0, fmt.Errorf("unknown --dns-mode %q, expected default, none or custom", ModifyCommandOptions.DnsMode)
	}
}

func modifyCmd(ctx context.Context, cmd *cli.Command) error {
	if ModifyCommandOptions.Identifier == "" {
		return cliError.NewUsageError(cmd, "identifier is required")
	}

	req := &northbound.ModifyNetworkRequest{
		Identifier: ModifyCommandOptions.Identifier,
	}

	if cmd.IsSet("name") {
		req.Name = &ModifyCommandOptions.Name
	}

	if cmd.IsSet("dns-mode") || cmd.IsSet("dns-nameservers") {
		dnsMode, err := buildModifyDnsMode()
		if err != nil {
			return cliError.NewUsageError(cmd, err.Error())
		}

		req.Dns = &northbound.DnsConfig{
			DnsMode:        dnsMode,
			DnsNameservers: ModifyCommandOptions.DnsNameservers,
		}
	}

	if req.Name == nil && req.Dns == nil {
		return cliError.NewUsageError(cmd, "nothing to modify, set --name, --dns-mode or --dns-nameservers")
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northbound.NewNetworkServiceClient(conn)

	_, err = client.ModifyNetwork(ctx, req)
	if err != nil {
		return fmt.Errorf("calling northbound modify network endpoint: %w", err)
	}

	return nil
}
