package compose

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/beanstack/commands/instance"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/pointer"
	"beanstack/specs"
	"context"
	"fmt"
	"os"
	"sort"
	"time"

	"connectrpc.com/connect"
	"github.com/The127/go-clock"
	"github.com/dustin/go-humanize"
	"github.com/urfave/cli/v3"
)

const (
	defaultCPU        = uint32(1)
	defaultMemory     = "512M"
	defaultDisk       = "1G"
	defaultVolumeSize = "1Gi"

	volumeReadyTimeout = 60 * time.Second
)

var UpCommandOptions struct {
	FilePath string
	Project  string
	Pool     string
	Subnet   string
	Timeout  time.Duration
}

func UpCommand() *cli.Command {
	return &cli.Command{
		Name:  "up",
		Usage: "create and start the services of a compose file",
		Flags: []cli.Flag{
			fileFlag(&UpCommandOptions.FilePath),
			projectFlag(&UpCommandOptions.Project),
			&cli.StringFlag{
				Name:        "pool",
				Usage:       "storage pool for volumes the compose file declares",
				Destination: &UpCommandOptions.Pool,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "subnet",
				Usage:       "CIDR subnet for the project's default network",
				DefaultText: "the next free /24 from " + addressPool,
				Destination: &UpCommandOptions.Subnet,
				OnlyOnce:    true,
			},
			&cli.DurationFlag{
				Name:        "timeout",
				Usage:       "how long to wait for each instance to be placed",
				Value:       instance.DefaultWaitTimeout,
				Destination: &UpCommandOptions.Timeout,
				OnlyOnce:    true,
			},
		},
		Action:  upCmd,
		Suggest: true,
	}
}

func fileFlag(destination *string) *cli.StringFlag {
	return &cli.StringFlag{
		Name:        "file",
		Aliases:     []string{"f"},
		Usage:       "path to the compose file",
		Value:       "docker-compose.yml",
		Destination: destination,
		TakesFile:   true,
		OnlyOnce:    true,
	}
}

func projectFlag(destination *string) *cli.StringFlag {
	return &cli.StringFlag{
		Name:        "project",
		Aliases:     []string{"p"},
		Usage:       "project name, the prefix of every created resource",
		DefaultText: "the compose file's top-level name, otherwise its directory name",
		Destination: destination,
		OnlyOnce:    true,
	}
}

func loadProject(filePath string, projectName string) (*Project, error) {
	raw, err := os.ReadFile(filePath) //nolint:gosec // The path is the compose file the user names.
	if err != nil {
		return nil, fmt.Errorf("reading compose file: %w", err)
	}

	file, err := Parse(warnToStderr, raw)
	if err != nil {
		return nil, err
	}

	return NewProject(projectName, filePath, file)
}

func upCmd(ctx context.Context, _ *cli.Command) error {
	project, err := loadProject(UpCommandOptions.FilePath, UpCommandOptions.Project)
	if err != nil {
		return err
	}

	order, err := project.ServiceOrder()
	if err != nil {
		return err
	}

	if UpCommandOptions.Pool == "" {
		for key := range project.File.Volumes {
			if _, external, _ := project.VolumeName(key); !external {
				return fmt.Errorf("the compose file declares volumes, --pool is required")
			}
		}
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	err = ensureImages(ctx, conn, project)
	if err != nil {
		return err
	}

	networkNames, err := ensureNetworks(ctx, conn, project)
	if err != nil {
		return err
	}

	err = ensureVolumes(ctx, clock.NewSystemClock(), conn, project)
	if err != nil {
		return err
	}

	for _, serviceName := range order {
		err = ensureService(ctx, conn, project, serviceName, networkNames)
		if err != nil {
			return err
		}
	}

	say("project %s is up", project.Name)

	return nil
}

func ensureImages(ctx context.Context, conn *network.ConnectConn, project *Project) error {
	existing, err := listImageNames(ctx, conn)
	if err != nil {
		return err
	}

	client := northboundconnect.NewImagesServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	refs := map[string]bool{}
	for _, service := range project.File.Services {
		refs[service.Image] = true
	}

	sortedRefs := make([]string, 0, len(refs))
	for ref := range refs {
		sortedRefs = append(sortedRefs, ref)
	}

	sort.Strings(sortedRefs)

	for _, ref := range sortedRefs {
		if existing[ref] {
			continue
		}

		source := "oci://" + normalizeImageRef(ref)
		say("importing image %s from %s", ref, source)

		stream, err := client.CreateImageFromURL(ctx, connect.NewRequest(&northbound.CreateImageFromURLRequest{
			Metadata: &northbound.ImageMetadata{
				Type:     northbound.ImageType_IMAGE_TYPE_CONTAINER,
				Name:     pointer.To(ref),
				Arch:     "x86_64",
				InitMode: types.InitMode_INIT_MODE_IMAGE,
			},
			Source: source,
		}))
		if err != nil {
			return fmt.Errorf("importing image %s: %w", ref, err)
		}

		for stream.Receive() {
			_ = stream.Msg()
		}

		err = stream.Err()
		logging.CloseAndLog(ctx, stream, "image import stream")

		if err != nil {
			return fmt.Errorf("importing image %s: %w", ref, err)
		}
	}

	return nil
}

func ensureNetworks(ctx context.Context, conn *network.ConnectConn, project *Project) (map[string]string, error) {
	existing, subnets, err := listNetworksByName(ctx, conn)
	if err != nil {
		return nil, err
	}

	client := northboundconnect.NewNetworkServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)
	networkNames := map[string]string{}

	for _, key := range project.NetworkKeysInUse() {
		name, external, err := project.NetworkName(key)
		if err != nil {
			return nil, err
		}

		networkNames[key] = name

		if external {
			if !existing[name] {
				return nil, fmt.Errorf("external network %q does not exist", name)
			}

			continue
		}

		if existing[name] {
			continue
		}

		subnet := UpCommandOptions.Subnet
		if subnet == "" || key != defaultNetworkKey {
			subnet, err = nextFreeSubnet(subnets)
			if err != nil {
				return nil, err
			}
		}

		subnets = append(subnets, subnet)

		say("creating network %s with subnet %s", name, subnet)

		_, err = client.CreateNetwork(ctx, connect.NewRequest(&northbound.CreateNetworkRequest{
			Name: name,
			Transport: &northbound.CreateNetworkRequest_Local{
				Local: &northbound.LocalTransport{},
			},
			NatEnabled: true,
			Subnet:     subnet,
			IpamMode:   types.IpamMode_IPAM_MODE_AUTO,
			DnsMode:    types.DnsMode_DNS_MODE_DEFAULT,
		}))
		if err != nil {
			return nil, fmt.Errorf("creating network %s: %w", name, err)
		}
	}

	return networkNames, nil
}

func ensureVolumes(ctx context.Context, clk clock.Service, conn *network.ConnectConn, project *Project) error {
	if len(project.File.Volumes) == 0 {
		return nil
	}

	existing, err := listVolumesByName(ctx, conn)
	if err != nil {
		return err
	}

	client := northboundconnect.NewVolumeServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	keys := make([]string, 0, len(project.File.Volumes))
	for key := range project.File.Volumes {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	for _, key := range keys {
		name, external, err := project.VolumeName(key)
		if err != nil {
			return err
		}

		if external {
			if !existing[name] {
				return fmt.Errorf("external volume %q does not exist", name)
			}

			continue
		}

		if existing[name] {
			continue
		}

		if UpCommandOptions.Pool == "" {
			return fmt.Errorf("the compose file declares volumes, --pool is required")
		}

		size, err := humanize.ParseBytes(defaultVolumeSize)
		if err != nil {
			return fmt.Errorf("parsing default volume size: %w", err)
		}

		say("creating volume %s (%s on pool %s)", name, defaultVolumeSize, UpCommandOptions.Pool)

		_, err = client.CreateVolume(ctx, connect.NewRequest(&northbound.CreateVolumeRequest{
			Name:      name,
			Pool:      UpCommandOptions.Pool,
			SizeBytes: size,
			Content:   types.VolumeContent_VOLUME_CONTENT_FILESYSTEM,
		}))
		if err != nil {
			return fmt.Errorf("creating volume %s: %w", name, err)
		}

		err = waitForVolumeReady(ctx, clk, client, name)
		if err != nil {
			return err
		}
	}

	return nil
}

func waitForVolumeReady(ctx context.Context, clk clock.Service, client northboundconnect.VolumeServiceClient, name string) error {
	deadline := clk.Now().Add(volumeReadyTimeout)

	for {
		resp, err := client.InspectVolume(ctx, connect.NewRequest(&northbound.InspectVolumeRequest{Identifier: name}))
		if err != nil {
			return fmt.Errorf("inspecting volume %s: %w", name, err)
		}

		if resp.Msg.GetStatus() == types.VolumeStatus_VOLUME_STATUS_READY {
			return nil
		}

		if resp.Msg.GetStatusError() != "" {
			return fmt.Errorf("volume %s failed: %s", name, resp.Msg.GetStatusError())
		}

		if clk.Now().After(deadline) {
			return fmt.Errorf("timed out waiting for volume %s to become ready", name)
		}

		time.Sleep(time.Second)
	}
}

func ensureService(ctx context.Context, conn *network.ConnectConn, project *Project, serviceName string, networkNames map[string]string) error {
	client := northboundconnect.NewInstanceServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	service := project.File.Services[serviceName]
	instanceName := project.InstanceName(serviceName)

	_, err := client.GetStatus(ctx, connect.NewRequest(&northbound.GetStatusRequest{Identifier: instanceName}))
	if err == nil {
		say("service %s: instance %s already exists, left untouched", serviceName, instanceName)
		return nil
	}

	if !isNotFound(err) {
		return fmt.Errorf("checking instance %s: %w", instanceName, err)
	}

	spec := buildServiceSpec(project, serviceName, service, networkNames)

	err = spec.Validate()
	if err != nil {
		return fmt.Errorf("service %s: %w", serviceName, err)
	}

	request, err := instance.BuildCreateInstanceRequest(spec, false)
	if err != nil {
		return fmt.Errorf("service %s: building create request: %w", serviceName, err)
	}

	say("creating instance %s for service %s", instanceName, serviceName)

	created, err := client.CreateInstance(ctx, connect.NewRequest(request))
	if err != nil {
		return fmt.Errorf("creating instance %s: %w", instanceName, err)
	}

	reservationStatus, reservationError, err := instance.WaitForPlacement(ctx, conn, client, created.Msg.GetId(), UpCommandOptions.Timeout)
	if err != nil {
		return err
	}

	if reservationStatus == northbound.ReservationStatus_RESERVATION_STATUS_FAILED {
		return fmt.Errorf("instance %s failed to place: %s", instanceName, reservationError)
	}

	volumes := northboundconnect.NewVolumeServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	for _, serviceVolume := range service.Volumes {
		volumeName, _, err := project.VolumeName(serviceVolume.Volume)
		if err != nil {
			return fmt.Errorf("service %s: %w", serviceName, err)
		}

		_, err = volumes.AttachVolume(ctx, connect.NewRequest(&northbound.AttachVolumeRequest{
			Volume:      volumeName,
			Instance:    instanceName,
			Destination: serviceVolume.Destination,
		}))
		if err != nil {
			return fmt.Errorf("attaching volume %s to %s: %w", volumeName, instanceName, err)
		}
	}

	_, err = client.StartInstance(ctx, connect.NewRequest(&northbound.StartInstanceRequest{Identifier: instanceName}))
	if err != nil {
		return fmt.Errorf("starting instance %s: %w", instanceName, err)
	}

	return nil
}

func buildServiceSpec(project *Project, serviceName string, service Service, networkNames map[string]string) specs.InstanceSpec {
	cpu := service.Cpus
	if cpu == 0 {
		cpu = defaultCPU
	}

	memory := service.Memory
	if memory == "" {
		memory = defaultMemory
	}

	var networks []specs.Network
	for _, key := range project.ServiceNetworkKeys(service) {
		networks = append(networks, specs.Network{
			Name:    networkNames[key],
			Aliases: []string{serviceName},
		})
	}

	var args []string

	args = append(args, service.Entrypoint...)
	args = append(args, service.Command...)

	var process *specs.Process
	if len(args) > 0 || len(service.Environment) > 0 {
		process = &specs.Process{
			Args: args,
			Env:  service.Environment,
			Cwd:  "/",
		}
	}

	return specs.InstanceSpec{
		Name:  pointer.To(project.InstanceName(serviceName)),
		Kind:  specs.InstanceKindContainer,
		Arch:  pointer.To("x86_64"),
		Image: pointer.To(service.Image),
		Resources: specs.Resources{
			CPU:    pointer.To(cpu),
			Memory: pointer.To(memory),
			Disk:   pointer.To(defaultDisk),
		},
		Networks:         networks,
		ContainerDetails: &specs.ContainerSpec{Process: process},
	}
}
