package output

import (
	"beanstack/internal/shared/logging"
	"fmt"
	"io"
	"os"
)

type Formattable interface {
	FormatPlain(writer io.Writer) error
	FormatJson(writer io.Writer) error
	FormatYaml(writer io.Writer) error
}

func ValidateFormat(format string) error {
	switch format {
	case "plain", "json", "yaml":
		return nil
	default:
		return fmt.Errorf("unsupported output format %q, expected plain, json or yaml", format)
	}
}

func WriteOutput(output Formattable, format string) {
	if output == nil {
		return
	}

	stdout := io.Writer(os.Stdout)

	var err error

	switch format {
	case "plain":
		err = output.FormatPlain(stdout)

	case "json":
		err = output.FormatJson(stdout)

	case "yaml":
		err = output.FormatYaml(stdout)

	default:
		logging.Logger.Fatalf("unsupported output format: %s", format)
	}

	if err != nil {
		logging.Logger.Fatalf("formatting output: %v", err)
	}

	if format == "plain" {
		_, err = fmt.Fprintln(stdout)
		if err != nil {
			logging.Logger.Fatalf("writing output: %v", err)
		}
	}
}
