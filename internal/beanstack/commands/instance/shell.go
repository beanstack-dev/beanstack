package instance

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/urfave/cli/v3"
	"golang.org/x/term"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var ShellCommandOptions struct {
	Identifier string
}

func ShellCommand() *cli.Command {
	return &cli.Command{
		Name:    "shell",
		Usage:   "open a shell on an instance",
		Action:  shellCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &ShellCommandOptions.Identifier,
				UsageText:   "identifier of the instance to open a shell on",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier>",
	}
}

func shellCmd(ctx context.Context, _ *cli.Command) error {
	_, err := uuid.Parse(ShellCommandOptions.Identifier)
	if err != nil {
		return fmt.Errorf("invalid identifier, must be a uuid: %w", err)
	}

	configManager := config.NewManager()
	_, profile := configManager.GetCurrentProfile()

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer conn.Close()

	client := northbound.NewInstanceServiceClient(conn)
	openSerialConsoleResponse, err := client.OpenSerialConsole(ctx, &northbound.OpenSerialConsoleRequest{
		InstanceId: ShellCommandOptions.Identifier,
	})
	if err != nil {
		return fmt.Errorf("calling northbound open serial console endpoint: %w", err)
	}

	println("Opening serial console...")

	oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return err
	}
	defer term.Restore(int(os.Stdin.Fd()), oldState)

	terminalConnection, err := dial(openSerialConsoleResponse.Address)
	if err != nil {
		return err
	}
	defer terminalConnection.Close()

	done := make(chan struct{}, 2)

	go func() {
		_, _ = io.Copy(terminalConnection, os.Stdin)
		done <- struct{}{}
	}()

	go func() {
		_, _ = io.Copy(os.Stdout, terminalConnection)
		done <- struct{}{}
	}()

	<-done
	return nil
}

func dial(endpoint string) (net.Conn, error) {
	logging.Logger.Debugf("dialing %s", endpoint)
	if strings.HasPrefix(endpoint, "unix://") {
		return net.Dial("unix", strings.TrimPrefix(endpoint, "unix://"))
	}
	return net.Dial("tcp", endpoint)
}
