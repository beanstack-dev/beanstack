package instance

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/cliError"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/urfave/cli/v3"
)

var RestartCommandOptions struct {
	Identifier string
}

func RestartCommand() *cli.Command {
	return &cli.Command{
		Name:    "restart",
		Usage:   "restart an instance",
		Action:  restartCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &RestartCommandOptions.Identifier,
				UsageText:   "identifier of the instance to restart",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier>",
	}
}

func restartCmd(ctx context.Context, cmd *cli.Command) error {
	if RestartCommandOptions.Identifier == "" {
		return cliError.NewUsageError(cmd, "identifier is required")
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewInstanceServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	_, err = client.RestartInstance(ctx, connect.NewRequest(&northbound.RestartInstanceRequest{
		Identifier: RestartCommandOptions.Identifier,
	}))
	if err != nil {
		return fmt.Errorf("calling northbound restart instance endpoint: %w", err)
	}

	return nil
}
