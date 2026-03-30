package bootstrap

import (
	"beanstack/api/osmanager"
	"beanstack/internal/beanstack-os/commands"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"gopkg.in/yaml.v3"
)

type BootstrapCommandOutput struct {
	MachineId               string `json:"machine_id" yaml:"machine_id"`
	NodeRootCertFingerprint string `json:"node_root_cert_fingerprint" yaml:"node_root_cert_fingerprint"`
}

func (b BootstrapCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"MACHINE_ID", "NODE_ROOT_CERT_FINGERPRINT"})
	tw.AppendRow([]interface{}{b.MachineId, b.NodeRootCertFingerprint})

	tw.Render()
	return nil
}

func (b BootstrapCommandOutput) FormatJson(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(b)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

func (b BootstrapCommandOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(b)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

var BootstrapCommandOptions struct {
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
				Destination: &BootstrapCommandOptions.RootCertFingerprint,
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
	conn, err := grpc.NewClient(commands.GlobalFlags.GetNodeAddress(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := osmanager.NewBootstrapServiceClient(conn)

	bootstrapResponse, err := client.Bootstrap(ctx, &osmanager.BootstrapRequest{
		RootCertFingerprint: BootstrapCommandOptions.RootCertFingerprint,
	})
	if err != nil {
		return fmt.Errorf("bootstrapping node: %w", err)
	}

	o := BootstrapCommandOutput{
		MachineId:               bootstrapResponse.MachineId,
		NodeRootCertFingerprint: bootstrapResponse.NodeRootCertFingerprint,
	}

	output.WriteOutput(o, commands.GlobalFlags.OutputFormat)
	return nil
}
