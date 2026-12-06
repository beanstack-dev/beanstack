package node

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/beanstack/utils"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/cliError"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/urfave/cli/v3"
)

var SQLCommandOptions struct {
	NodeID string
	Query  string
}

func SQLCommand() *cli.Command {
	return &cli.Command{
		Name:  "sql",
		Usage: "Execute sql on a node",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "query",
				Usage:       "sql query to execute",
				Destination: &SQLCommandOptions.Query,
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
				Destination: &SQLCommandOptions.NodeID,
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
	if SQLCommandOptions.NodeID == "" {
		return cliError.NewUsageError(cmd, "node-id is required")
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewClusterServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	sqlResponse, err := client.NodeSQL(ctx, connect.NewRequest(&northbound.NodeSQLRequest{
		NodeId: SQLCommandOptions.NodeID,
		Query: &types.SqlQuery{
			Query: SQLCommandOptions.Query,
		},
	}))
	if err != nil {
		return fmt.Errorf("executing sql: %w", err)
	}

	return utils.WriteSQLResult(sqlResponse.Msg.GetResult())
}
