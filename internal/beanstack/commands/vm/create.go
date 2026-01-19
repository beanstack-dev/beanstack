package vm

import "github.com/urfave/cli/v3"

func CreateCommand() *cli.Command {
	return &cli.Command{
		Name:  "create",
		Usage: "create a new virtual machine",
	}
}
