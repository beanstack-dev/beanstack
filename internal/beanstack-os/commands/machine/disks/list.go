package disks

import (
	"context"

	"github.com/urfave/cli/v3"
)

func ListCommand() *cli.Command {
	return &cli.Command{
		Name:  "list",
		Usage: "list disks on a node",
	}
}

func listCmd(ctx context.Context, _ *cli.Command) error {
	return nil
}
