package bootstrap

import (
	"beanstack/api/osmanager"
	"beanstack/api/osmanager/osmanagerconnect"
	"beanstack/internal/beanstack-os/commands"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"connectrpc.com/connect"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"
)

type CommandOutput struct {
	MachineID               string `json:"machineId" yaml:"machineId"`
	NodeRootCertFingerprint string `json:"nodeRootCertFingerprint" yaml:"nodeRootCertFingerprint"`
}

func (b CommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"MACHINE_ID", "NODE_ROOT_CERT_FINGERPRINT"})
	tw.AppendRow([]interface{}{b.MachineID, b.NodeRootCertFingerprint})

	tw.Render()

	return nil
}

func (b CommandOutput) FormatJSON(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(b)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func (b CommandOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(b)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

var CommandOptions struct {
	RootCertFingerprint string
}

func Command() *cli.Command {
	return &cli.Command{
		Name:  "bootstrap",
		Usage: "bootstrap beanstack os on a node",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "root-cert-fingerprint",
				Usage:       "fingerprint of the root certificate to use for TLS",
				Destination: &CommandOptions.RootCertFingerprint,
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				Required: true,
				OnlyOnce: true,
			},
		},
		Action:  bootstrapCmd,
		Suggest: true,
	}
}

func bootstrapCmd(ctx context.Context, _ *cli.Command) error {
	conn, err := commands.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "os manager connection")

	client := osmanagerconnect.NewBootstrapServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	bootstrapResponse, err := client.Bootstrap(ctx, connect.NewRequest(&osmanager.BootstrapRequest{
		RootCertFingerprint: CommandOptions.RootCertFingerprint,
	}))
	if err != nil {
		return fmt.Errorf("bootstrapping node: %w", err)
	}

	o := CommandOutput{
		MachineID:               bootstrapResponse.Msg.MachineId,
		NodeRootCertFingerprint: bootstrapResponse.Msg.NodeRootCertFingerprint,
	}

	output.WriteOutput(o, commands.GlobalFlags.OutputFormat)

	return nil
}
