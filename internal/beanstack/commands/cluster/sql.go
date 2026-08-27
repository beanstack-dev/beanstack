package cluster

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/beanstack/utils"
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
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
