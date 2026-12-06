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

var StopCommandOptions struct {
	Identifier string
}

func StopCommand() *cli.Command {
	return &cli.Command{
		Name:    "stop",
		Usage:   "stop an instance",
		Action:  stopCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &StopCommandOptions.Identifier,
				UsageText:   "identifier of the instance to stop",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier>",
	}
}

func stopCmd(ctx context.Context, cmd *cli.Command) error {
	if StopCommandOptions.Identifier == "" {
		return cliError.NewUsageError(cmd, "identifier is required")
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewInstanceServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	_, err = client.StopInstance(ctx, connect.NewRequest(&northbound.StopInstanceRequest{
		Identifier: StopCommandOptions.Identifier,
	}))
	if err != nil {
		return fmt.Errorf("calling northbound stop instance endpoint: %w", err)
	}

	return nil
}
