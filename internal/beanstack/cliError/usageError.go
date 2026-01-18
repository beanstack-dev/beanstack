package cliError

import "github.com/urfave/cli/v3"

type UsageError struct {
	cmd     *cli.Command
	message string
}

func (e UsageError) Error() string {
	return e.message
}

func NewUsageError(cmd *cli.Command, message string) UsageError {
	return UsageError{cmd: cmd, message: message}
}

func (e UsageError) Command() *cli.Command {
	return e.cmd
}
