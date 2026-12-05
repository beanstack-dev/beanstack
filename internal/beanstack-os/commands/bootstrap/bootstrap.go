package bootstrap

import (
	"beanstack/api/osmanager"
	"beanstack/internal/beanstack-os/commands"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"
)

type CommandOutput struct {
	MachineId               string `json:"machineId" yaml:"machineId"`
	NodeRootCertFingerprint string `json:"nodeRootCertFingerprint" yaml:"nodeRootCertFingerprint"`
}

func (b CommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"MACHINE_ID", "NODE_ROOT_CERT_FINGERPRINT"})
	tw.AppendRow([]interface{}{b.MachineId, b.NodeRootCertFingerprint})

	tw.Render()

	return nil
}

func (b CommandOutput) FormatJson(writer io.Writer) error {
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

	client := osmanager.NewBootstrapServiceClient(conn)

	bootstrapResponse, err := client.Bootstrap(ctx, &osmanager.BootstrapRequest{
		RootCertFingerprint: CommandOptions.RootCertFingerprint,
	})
	if err != nil {
		return fmt.Errorf("bootstrapping node: %w", err)
	}

	o := CommandOutput{
		MachineId:               bootstrapResponse.MachineId,
		NodeRootCertFingerprint: bootstrapResponse.NodeRootCertFingerprint,
	}

	output.WriteOutput(o, commands.GlobalFlags.OutputFormat)

	return nil
}
