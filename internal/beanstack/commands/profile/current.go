package profile

import (
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"
)

type CurrentProfileOutput struct {
	Name     string `json:"name" yaml:"name"`
	Endpoint string `json:"endpoint" yaml:"endpoint"`
}

func (c CurrentProfileOutput) FormatPlain(writer io.Writer) error {
	_, err := fmt.Fprintf(writer, "%q at %q", c.Name, c.Endpoint)
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}

	return nil
}

func (c CurrentProfileOutput) FormatJSON(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(c)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func (c CurrentProfileOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(c)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func CurrentCommand() *cli.Command {
	return &cli.Command{
		Name:    "current",
		Usage:   "get the current beanstack profile",
		Action:  currentCmd,
		Suggest: true,
	}
}

func currentCmd(ctx context.Context, _ *cli.Command) error {
	configManager := config.NewManager()

	logging.FromContext(ctx).Debugf("getting current profile")

	name, profile, err := configManager.GetCurrentProfile()
	if err != nil {
		return err
	}

	currentProfile := CurrentProfileOutput{
		Name:     name,
		Endpoint: profile.Endpoint,
	}

	output.WriteOutput(currentProfile, commands.GlobalFlags.OutputFormat)

	return nil
}
