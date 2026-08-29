package cluster

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/beanstack/utils"
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
)

var SqlCommandOptions struct {
	Query string
}

func SqlCommand() *cli.Command {
	return &cli.Command{
		Name:  "sql",
		Usage: "Execute sql on the control plane",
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
	}
}

func sqlCmd(ctx context.Context, cmd *cli.Command) error {
	conn, err := config.Dial()
	if err != nil {
		return err
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := northbound.NewClusterServiceClient(conn)

	sqlResponse, err := client.ControlPlaneSql(ctx, &northbound.ControlPlaneSqlRequest{
		Query: &types.SqlQuery{
			Query: SqlCommandOptions.Query,
		},
	})
	if err != nil {
		return fmt.Errorf("executing sql: %w", err)
	}

	return utils.WriteSqlResult(sqlResponse.GetResult())
}
