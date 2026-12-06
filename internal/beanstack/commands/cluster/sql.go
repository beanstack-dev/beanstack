package cluster

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/beanstack/utils"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
)

var SQLCommandOptions struct {
	Query string
}

func SQLCommand() *cli.Command {
	return &cli.Command{
		Name:  "sql",
		Usage: "Execute sql on the control plane",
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
	}
}

func sqlCmd(ctx context.Context, _ *cli.Command) error {
	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northbound.NewClusterServiceClient(conn)

	sqlResponse, err := client.ControlPlaneSQL(ctx, &northbound.ControlPlaneSQLRequest{
		Query: &types.SqlQuery{
			Query: SQLCommandOptions.Query,
		},
	})
	if err != nil {
		return fmt.Errorf("executing sql: %w", err)
	}

	return utils.WriteSQLResult(sqlResponse.GetResult())
}
