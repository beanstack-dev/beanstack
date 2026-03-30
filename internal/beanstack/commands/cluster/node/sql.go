package node

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/beanstack/utils"
	"beanstack/internal/utils/cliError"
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

type SqlCommandOutput struct {
	Columns []string   `json:"columns" yaml:"columns"`
	Rows    [][]string `json:"rows" yaml:"rows"`
}

func (s SqlCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	header := table.Row{}
	for _, c := range s.Columns {
		header = append(header, c)
	}
	tw.AppendHeader(header)

	for _, r := range s.Rows {
		row := table.Row{}
		for _, c := range r {
			row = append(row, c)
		}
		tw.AppendRow(row)
	}

	tw.Render()
	return nil
}

func (s SqlCommandOutput) FormatJson(writer io.Writer) error {
	preformatted := utils.PreformatSql(s.Columns, s.Rows)
	err := json.NewEncoder(writer).Encode(preformatted)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

func (s SqlCommandOutput) FormatYaml(writer io.Writer) error {
	preformatted := utils.PreformatSql(s.Columns, s.Rows)
	err := yaml.NewEncoder(writer).Encode(preformatted)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

var SqlCommandOptions struct {
	NodeId string
	Query  string
}

func SqlCommand() *cli.Command {
	return &cli.Command{
		Name:  "sql",
		Usage: "Execute sql on a node",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "query",
				Usage:       "sql query to execute",
				Destination: &SqlCommandOptions.Query,
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				Required: true,
				OnlyOnce: true,
			},
		},
		Action:  sqlCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "node-id",
				Destination: &SqlCommandOptions.NodeId,
				UsageText:   "node id or machine id",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<node-id>",
	}
}

func sqlCmd(ctx context.Context, cmd *cli.Command) error {
	if SqlCommandOptions.NodeId == "" {
		return cliError.NewUsageError(cmd, "node-id is required")
	}

	configManager := config.NewManager()
	_, profile := configManager.GetCurrentProfile()

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := northbound.NewClusterServiceClient(conn)

	sqlResponse, err := client.NodeSql(ctx, &northbound.NodeSqlRequest{
		NodeId: SqlCommandOptions.NodeId,
		Query: &types.SqlQuery{
			Query: SqlCommandOptions.Query,
		},
	})
	if err != nil {
		return fmt.Errorf("executing sql: %w", err)
	}

	switch resp := sqlResponse.Result.Result.(type) {
	case *types.SqlResult_Error:
		return fmt.Errorf("error executing sql: %s", resp.Error.Message)

	case *types.SqlResult_Success:
		s := SqlCommandOutput{
			Columns: resp.Success.Columns,
		}

		for _, r := range resp.Success.Rows {
			s.Rows = append(s.Rows, r.Row)
		}

		output.WriteOutput(s, commands.GlobalFlags.OutputFormat)
		return nil

	case nil:
		fmt.Println("-- no response --")
		return nil

	default:
		return fmt.Errorf("unimplemented response type: %T", resp)
	}
}
