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
	"slices"
	"strings"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"
)

type ListProfilesOutput struct {
	Profiles []ListProfilesItem `json:"profiles" yaml:"profiles"`
}

func (l ListProfilesOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"NAME", "ENDPOINT"})

	for _, profile := range l.Profiles {
		tw.AppendRow(table.Row{profile.Name, profile.Endpoint})
	}

	tw.Render()

	return nil
}

func (l ListProfilesOutput) FormatJson(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(l)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func (l ListProfilesOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(l)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

type ListProfilesItem struct {
	Name     string `json:"name" yaml:"name"`
	Endpoint string `json:"endpoint" yaml:"endpoint"`
}

func ListCommand() *cli.Command {
	return &cli.Command{
		Name:    "list",
		Usage:   "list beanstack profiles",
		Action:  listCmd,
		Suggest: true,
	}
}

func listCmd(ctx context.Context, _ *cli.Command) error {
	configManager := config.NewManager()

	logging.FromContext(ctx).Debugf("listing profiles")

	profiles := configManager.ListProfiles()

	listOutput := ListProfilesOutput{Profiles: make([]ListProfilesItem, 0)}
	for name, profile := range profiles {
		listOutput.Profiles = append(listOutput.Profiles, ListProfilesItem{
			Name:     name,
			Endpoint: profile.Endpoint,
		})
	}

	slices.SortFunc(listOutput.Profiles, func(a ListProfilesItem, b ListProfilesItem) int {
		return strings.Compare(a.Name, b.Name)
	})

	output.WriteOutput(listOutput, commands.GlobalFlags.OutputFormat)

	return nil
}
