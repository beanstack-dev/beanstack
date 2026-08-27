package profile

import (
	"beanstack/internal/beanstack/config"
	cpConfig "beanstack/internal/controlplane/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/cliError"
	"context"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"
)

var DiscoverCommandOptions struct {
	Name  string
	Path  string
	Force bool
}

func DiscoverCommand() *cli.Command {
	return &cli.Command{
		Name:  "discover",
		Usage: "try to discover the local beanstack installation and add it as a profile",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "path",
				Destination: &DiscoverCommandOptions.Path,
				Usage:       "path to the beanstack installation to discover",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				OnlyOnce: true,
			},
			&cli.BoolFlag{
				Name:        "force",
				Usage:       "force overwrite existing profile",
				Destination: &DiscoverCommandOptions.Force,
				OnlyOnce:    true,
			},
		},
		Action:  discoverCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "name",
				Destination: &DiscoverCommandOptions.Name,
				UsageText:   "name of the profile to add",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<name>",
	}
}

var defaultDiscoverPaths = []string{
	"/etc/beanstack",
}

func discoverCmd(ctx context.Context, cmd *cli.Command) error {
	if DiscoverCommandOptions.Name == "" {
		return cliError.NewUsageError(cmd, "name is required")
	}

	configFilePath := ""

	discoverPaths := defaultDiscoverPaths
	if DiscoverCommandOptions.Path != "" {
		logging.FromContext(ctx).Debugf("using custom path for beanstack installation discovery: %q", DiscoverCommandOptions.Path)
		discoverPaths = []string{
			DiscoverCommandOptions.Path,
		}
	}

	for _, discoverPath := range discoverPaths {
		logging.FromContext(ctx).Debugf("discovering beanstack installation at %q", discoverPath)
		filePath := discoverPath
		if !strings.HasSuffix(filePath, ".yaml") {
			filePath = path.Join(filePath, "controlplane.yaml")
		}

		stat, err := os.Stat(filePath)
		if err == nil && !stat.IsDir() {
			logging.FromContext(ctx).Debugf("beanstack installation found at %q", filePath)
			configFilePath = filePath
			break
		}
	}

	if configFilePath == "" {
		return fmt.Errorf("beanstack installation not found")
	}

	var c cpConfig.Config
	yamlFile, err := os.ReadFile(configFilePath)
	if err != nil {
		return fmt.Errorf("reading config file: %w", err)
	}

	err = yaml.Unmarshal(yamlFile, &c)
	if err != nil {
		return fmt.Errorf("unmarshaling config file: %w", err)
	}

	if c.Server.Northbound == "" {
		return fmt.Errorf("northbound address not configured in discovered controlplane config at %q", configFilePath)
	}

	endpoint := c.Server.Northbound
	endpoint = strings.Replace(endpoint, "0.0.0.0", "localhost", 1)

	configManager := config.NewManager()
	err = configManager.AddProfile(DiscoverCommandOptions.Name, config.NewProfile(endpoint), DiscoverCommandOptions.Force)
	if err != nil {
		return fmt.Errorf("adding profile: %w", err)
	}

	fmt.Printf("adding profile %q with endpoint %q, found at %q\n", DiscoverCommandOptions.Name, endpoint, configFilePath)
	return nil
}
