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

var StartCommandOptions struct {
	Identifier string
}

func StartCommand() *cli.Command {
	return &cli.Command{
		Name:    "start",
		Usage:   "start an instance",
		Action:  startCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &StartCommandOptions.Identifier,
				UsageText:   "identifier of the instance to start",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier>",
	}
}

func startCmd(ctx context.Context, cmd *cli.Command) error {
	if StartCommandOptions.Identifier == "" {
		return cliError.NewUsageError(cmd, "identifier is required")
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewInstanceServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	_, err = client.StartInstance(ctx, connect.NewRequest(&northbound.StartInstanceRequest{
		Identifier: StartCommandOptions.Identifier,
	}))
	if err != nil {
		return fmt.Errorf("calling northbound start instance endpoint: %w", err)
	}

	return nil
}
