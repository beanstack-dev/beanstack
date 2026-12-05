package compose

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/urfave/cli/v3"
)

const networkDeleteRetries = 10

var DownCommandOptions struct {
	FilePath string
	Project  string
	Volumes  bool
}

func DownCommand() *cli.Command {
	return &cli.Command{
		Name:  "down",
		Usage: "stop and delete the resources a compose file created",
		Flags: []cli.Flag{
			fileFlag(&DownCommandOptions.FilePath),
			projectFlag(&DownCommandOptions.Project),
			&cli.BoolFlag{
				Name:        "volumes",
				Aliases:     []string{"v"},
				Usage:       "also delete the project's named volumes",
				Destination: &DownCommandOptions.Volumes,
				OnlyOnce:    true,
			},
		},
		Action:  downCmd,
		Suggest: true,
	}
}

func downCmd(ctx context.Context, _ *cli.Command) error {
	project, err := loadProject(DownCommandOptions.FilePath, DownCommandOptions.Project)
	if err != nil {
		return err
	}

	order, err := project.ServiceOrder()
	if err != nil {
		return err
	}

	slices.Reverse(order)

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	instances := northbound.NewInstanceServiceClient(conn)

	for _, serviceName := range order {
		instanceName := project.InstanceName(serviceName)

		_, err = instances.DeleteInstance(ctx, &northbound.DeleteInstanceRequest{Identifier: instanceName, Force: true})
		if err != nil {
			if isNotFound(err) {
				continue
			}

			return fmt.Errorf("deleting instance %s: %w", instanceName, err)
		}

		say("deleted instance %s", instanceName)
	}

	if DownCommandOptions.Volumes {
		volumes := northbound.NewVolumeServiceClient(conn)

		for key := range project.File.Volumes {
			name, external, err := project.VolumeName(key)
			if err != nil {
				return err
			}

			if external {
				continue
			}

			_, err = volumes.DeleteVolume(ctx, &northbound.DeleteVolumeRequest{Identifier: name})
			if err != nil {
				if isNotFound(err) {
					continue
				}

				return fmt.Errorf("deleting volume %s: %w", name, err)
			}

			say("deleted volume %s", name)
		}
	}

	networks := northbound.NewNetworkServiceClient(conn)

	for _, key := range project.NetworkKeysInUse() {
		name, external, err := project.NetworkName(key)
		if err != nil {
			return err
		}

		if external {
			continue
		}

		err = deleteNetworkWithRetry(ctx, networks, name)
		if err != nil {
			return err
		}
	}

	say("project %s is down", project.Name)

	return nil
}

func deleteNetworkWithRetry(ctx context.Context, client northbound.NetworkServiceClient, name string) error {
	var err error

	for attempt := 0; attempt < networkDeleteRetries; attempt++ {
		_, err = client.DeleteNetwork(ctx, &northbound.DeleteNetworkRequest{Identifier: name})
		if err == nil {
			say("deleted network %s", name)
			return nil
		}

		if isNotFound(err) {
			return nil
		}

		time.Sleep(time.Second)
	}

	return fmt.Errorf("deleting network %s: %w", name, err)
}
