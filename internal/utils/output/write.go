package output

import (
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/shared/logging"
	"io"
	"os"
)

type Formattable interface {
	FormatPlain(writer io.Writer) error
	FormatJson(writer io.Writer) error
	FormatYaml(writer io.Writer) error
}

func WriteOutput(output Formattable) {
	if output == nil {
		return
	}

	stdout := io.Writer(os.Stdout)
	var err error

	switch commands.GlobalFlags.OutputFormat {
	case "plain":
		err = output.FormatPlain(stdout)

	case "json":
		err = output.FormatJson(stdout)

	case "yaml":
		err = output.FormatYaml(stdout)

	default:
		logging.Logger.Fatalf("unsupported output format: %s", commands.GlobalFlags.OutputFormat)
	}

	if err != nil {
		logging.Logger.Panicf("formatting output: %v", err)
	}

	print("\n")
}
