package node

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/beanstack/utils"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/cliError"
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
)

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

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northbound.NewClusterServiceClient(conn)

	sqlResponse, err := client.NodeSQL(ctx, &northbound.NodeSQLRequest{
		NodeId: SqlCommandOptions.NodeId,
		Query: &types.SqlQuery{
			Query: SqlCommandOptions.Query,
		},
	})
	if err != nil {
		return fmt.Errorf("executing sql: %w", err)
	}

	return utils.WriteSqlResult(sqlResponse.GetResult())
}
