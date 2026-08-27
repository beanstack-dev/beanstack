package instance

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/beanstack/console"
	"beanstack/internal/utils/cliError"
	"context"
	"fmt"
	"io"
	"net"

	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var ConsoleCommandOptions struct {
	Identifier string
	EscapeChar string
}

func ConsoleCommand() *cli.Command {
	return &cli.Command{
		Name:  "console",
		Usage: "connect to the console on an instance (serial console on VMs, pty on containers)",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "escape",
				Destination: &ConsoleCommandOptions.EscapeChar,
				Usage:       "escape character, use e.g. 'a' or 'A' for Ctrl+A",
				Value:       "]",
			},
		},
		Action:  consoleCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &ConsoleCommandOptions.Identifier,
				UsageText:   "identifier of the instance to connect to",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier>",
	}
}

func consoleCmd(ctx context.Context, cmd *cli.Command) error {
	if ConsoleCommandOptions.Identifier == "" {
		return cliError.NewUsageError(cmd, "identifier is required")
	}

	configManager := config.NewManager()
	_, profile, err := configManager.GetCurrentProfile()
	if err != nil {
		return err
	}

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := northbound.NewInstanceServiceClient(conn)

	connectFn := func() (io.ReadWriter, error) {
		openSerialConsoleResponse, err := client.OpenSerialConsole(ctx, &northbound.OpenSerialConsoleRequest{
			Identifier: ConsoleCommandOptions.Identifier,
		})
		if err != nil {
			return nil, fmt.Errorf("calling northbound open serial console endpoint: %w", err)
		}

		address := net.JoinHostPort(openSerialConsoleResponse.Host, fmt.Sprintf("%d", openSerialConsoleResponse.Port))

		terminalConnection, err := net.Dial("tcp", address)
		if err != nil {
			return nil, fmt.Errorf("connecting: %w", err)
		}

		return terminalConnection, nil
	}

	restartFn := func() error {
		_, err := client.RestartInstance(ctx, &northbound.RestartInstanceRequest{
			Identifier: ConsoleCommandOptions.Identifier,
		})
		if err != nil {
			return fmt.Errorf("calling northbound restart instance endpoint: %w", err)
		}

		return nil
	}

	return console.NewSimple(connectFn, restartFn, ConsoleCommandOptions.EscapeChar).Run()
}
