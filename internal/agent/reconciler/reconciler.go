package reconciler

import (
	"beanstack/api/containermanager"
	"beanstack/api/microvmmanager"
	"beanstack/api/networkmanager"
	qemu "beanstack/api/qemumanager"
	"beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/netdev"
	"beanstack/internal/utils/lock"
	"context"
	"fmt"
	"net/netip"
	"path"
	"slices"
	"time"

	"codeberg.org/gwenya/go-fanout"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Reconciler interface {
	CreateVm(id uuid.UUID, startImmediately bool)
	ModifyVm(id uuid.UUID)
	CreateContainer(id uuid.UUID, startImmediately bool)
	CreateMicroVm(id uuid.UUID, startImmediately bool)
	ModifyMicroVm(id uuid.UUID)
	RemoveUnusedNetworks(networkIds []uuid.UUID)
	EnsureAdapter(ctx context.Context, adapterId uuid.UUID) error
}

type reconciler struct {
	dbFactory           db.Factory
	eventFanout         fanout.Fanout[*types.Event]
	imageDirectory      string
	qemuManagerApi      string
	microVmManagerApi   string
	containerManagerApi string
	networkManagerApi   string
	imageManagerApi     string

	networkLocks *lock.Manager
}

func New(
	dbFactory db.Factory,
	eventFanout fanout.Fanout[*types.Event],
	imageDirectory string,
	qemuManagerApi string,
	microVmManagerApi string,
	containerManagerApi string,
	networkManagerApi string,
	imageManagerApi string,
) Reconciler {
	return &reconciler{
		dbFactory:           dbFactory,
		eventFanout:         eventFanout,
		imageDirectory:      imageDirectory,
		qemuManagerApi:      qemuManagerApi,
		microVmManagerApi:   microVmManagerApi,
		containerManagerApi: containerManagerApi,
		networkManagerApi:   networkManagerApi,
		imageManagerApi:     imageManagerApi,

		networkLocks: lock.NewManager(),
	}
}

type adapterAddressSet struct {
	fixed    []string
	floating []string
}

func adapterAddresses(adapter *repositories.NetworkAdapter, network *repositories.Network) (adapterAddressSet, error) {
	set := adapterAddressSet{}

	fixed := adapter.GetFixedAddresses()

	floating := adapter.GetFloatingAddresses()
	if len(fixed) == 0 && len(floating) == 0 {
		return set, nil
	}

	prefix, err := netip.ParsePrefix(network.GetSubnet())
	if err != nil {
		return set, fmt.Errorf("parsing subnet %q of network %s: %w", network.GetSubnet(), network.GetId(), err)
	}

	set.fixed, err = adapterCidrs(adapter, fixed, prefix.Bits())
	if err != nil {
		return set, err
	}

	set.floating, err = adapterCidrs(adapter, floating, prefix.Bits())
	if err != nil {
		return set, err
	}

	return set, nil
}

func adapterCidrs(adapter *repositories.NetworkAdapter, addresses []string, bits int) ([]string, error) {
	cidrs := make([]string, 0, len(addresses))
	for _, address := range addresses {
		parsed, err := netip.ParseAddr(address)
		if err != nil {
			return nil, fmt.Errorf("parsing address %q of adapter %s: %w", address, adapter.GetAdapterKey(), err)
		}

		cidrs = append(cidrs, netip.PrefixFrom(parsed, bits).String())
	}

	return cidrs, nil
}

func ipamModeToWire(mode repositories.IpamMode) (types.IpamMode, error) {
	switch mode {
	case repositories.IpamModeAuto:
		return types.IpamMode_IpamAuto, nil

	case repositories.IpamModeManual:
		return types.IpamMode_IpamManual, nil

	case repositories.IpamModeUnmanaged:
		return types.IpamMode_IpamUnmanaged, nil

	default:
		return 0, fmt.Errorf("unknown ipam mode: %s", mode)
	}
}

func networkDnsNameservers(network *repositories.Network) ([]string, error) {
	switch network.GetDnsMode() {
	case repositories.DnsModeDefault, repositories.DnsModeNone:
		return nil, nil

	case repositories.DnsModeCustom:
		return network.GetDnsNameservers(), nil

	default:
		return nil, fmt.Errorf("unknown dns mode: %s", network.GetDnsMode())
	}
}

func networkSegment(network *repositories.Network) (uint32, networkmanager.SegmentTransport, error) {
	segmentId, err := network.GetSegmentId()
	if err != nil {
		return 0, 0, err
	}

	switch network.GetKind() {
	case repositories.NetworkKindVlan:
		return segmentId, networkmanager.SegmentTransport_SegmentVlan, nil

	case repositories.NetworkKindLocal:
		return segmentId, networkmanager.SegmentTransport_SegmentLocal, nil

	default:
		return 0, 0, fmt.Errorf("unknown network kind %q", network.GetKind())
	}
}

func (r *reconciler) configureNetworkAdapter(
	ctx context.Context,
	networkManager networkmanager.NetworkServiceClient,
	network *repositories.Network,
	adapter *repositories.NetworkAdapter,
	adapterType networkmanager.AdapterType,
) error {
	logger := logging.FromContext(ctx)

	segmentId, transport, err := networkSegment(network)
	if err != nil {
		return err
	}

	r.networkLocks.Lock(network.GetId())
	defer r.networkLocks.Unlock(network.GetId())

	logger.Infof("Calling network manager to configure network (%s segment %d)", transport, segmentId)

	_, err = networkManager.ConfigureNetwork(ctx, &networkmanager.ConfigureNetworkRequest{
		VlanId:     segmentId,
		Transport:  transport,
		NatEnabled: network.GetNatEnabled(),
		Subnet:     network.GetSubnet(),
	})
	if err != nil {
		return fmt.Errorf("configuring network (%s segment %d): %w", transport, segmentId, err)
	}

	ipamMode, err := ipamModeToWire(network.GetIpamMode())
	if err != nil {
		return err
	}

	addresses, err := adapterAddresses(adapter, network)
	if err != nil {
		return err
	}

	logger.Infof("Calling network manager to configure adapter %s", adapter.GetAdapterKey())

	_, err = networkManager.ConfigureAdapter(ctx, &networkmanager.ConfigureAdapterRequest{
		VlanId:            segmentId,
		Transport:         transport,
		AdapterKey:        adapter.GetAdapterKey(),
		MacAddr:           adapter.GetMacAddress(),
		NatEnabled:        network.GetNatEnabled(),
		Subnet:            network.GetSubnet(),
		AdapterType:       adapterType,
		IpamMode:          ipamMode,
		FixedAddresses:    addresses.fixed,
		FloatingAddresses: addresses.floating,
	})
	if err != nil {
		return fmt.Errorf("configuring adapter %s: %w", adapter.GetAdapterKey(), err)
	}

	return nil
}

func adapterTypeOf(adapter *repositories.NetworkAdapter) (networkmanager.AdapterType, error) {
	switch {
	case adapter.GetVmId() != nil:
		return networkmanager.AdapterType_MACVTAP, nil

	case adapter.GetMicroVmId() != nil:
		return networkmanager.AdapterType_MACVTAP, nil

	case adapter.GetContainerId() != nil:
		return networkmanager.AdapterType_MACVLAN, nil

	default:
		return 0, fmt.Errorf("network adapter %s belongs to no instance", adapter.GetId())
	}
}

func (r *reconciler) EnsureAdapter(ctx context.Context, adapterId uuid.UUID) error {
	dbContext, err := r.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	adapter, err := dbContext.NetworkAdapters().Find(ctx, adapterId)
	if err != nil {
		return fmt.Errorf("getting network adapter %s from db: %w", adapterId, err)
	}

	network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkId())
	if err != nil {
		return fmt.Errorf("getting network %s from db: %w", adapter.GetNetworkId(), err)
	}

	adapterType, err := adapterTypeOf(adapter)
	if err != nil {
		return err
	}

	networkManagerConn, err := grpc.NewClient(r.networkManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating network manager grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer networkManagerConn.Close()

	networkManager := networkmanager.NewNetworkServiceClient(networkManagerConn)

	err = r.configureNetworkAdapter(ctx, networkManager, network, adapter, adapterType)
	if err != nil {
		return err
	}

	return nil
}

func (r *reconciler) CreateMicroVm(id uuid.UUID, startImmediately bool) {
	go func() {
		logger := logging.Logger.With("microvm", id)

		ctx := context.TODO()
		ctx = logging.WithLogger(ctx, logger)

		err := r.createMicroVm(ctx, id, startImmediately)
		if err != nil {
			logger.Errorf("creating microvm: %v", err)
		}
	}()
}

func (r *reconciler) ModifyMicroVm(id uuid.UUID) {
	go func() {
		logger := logging.Logger.With("microvm", id)

		ctx := context.TODO()
		ctx = logging.WithLogger(ctx, logger)

		err := r.modifyMicroVm(ctx, id)
		if err != nil {
			logger.Errorf("modifying microvm: %v", err)
		}
	}()
}

func initModeProtoOf(mode repositories.InitMode) (types.InitMode, error) {
	switch mode {
	case repositories.InitModeImage:
		return types.InitMode_InitImage, nil

	case repositories.InitModeBeanstack:
		return types.InitMode_InitBeanstack, nil

	default:
		return 0, fmt.Errorf("unknown init mode: %s", mode)
	}
}

func (r *reconciler) createMicroVm(ctx context.Context, id uuid.UUID, startImmediately bool) (err error) {
	logger := logging.FromContext(ctx)

	logger.Infof("Creating microvm: %v", id)

	dbContext, err := r.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	microVm, err := dbContext.MicroVms().Find(ctx, id)
	if err != nil {
		return fmt.Errorf("getting microvm %s from db: %w", id, err)
	}

	placed := false
	defer func() {
		if err == nil || placed {
			return
		}

		errMsg := err.Error()
		microVm.SetPlacementStatus(repositories.MicroVmPlacementStatusFailed, &errMsg)
		dbContext.MicroVms().Update(microVm)

		saveErr := dbContext.SaveChanges(ctx)
		if saveErr != nil {
			logger.Errorf("failed to persist placement failure for microvm %s: %v", id, saveErr)
			return
		}

		r.eventFanout.Publish(&types.Event{
			EventId:         uuid.New().String(),
			UnixTimestampMs: uint64(time.Now().UnixMilli()),
			Kind: &types.Event_InstanceEvent{
				InstanceEvent: &types.InstanceEvent{
					InstanceId: id.String(),
					Kind: &types.InstanceEvent_PlacementFailedEvent{
						PlacementFailedEvent: &types.InstancePlacementFailedEvent{
							Error: errMsg,
						},
					},
				},
			},
		})
	}()

	networkAdapters := make([]*microvmmanager.NetworkAdapterInfo, 0, len(microVm.GetNetworkOrder()))

	networkManagerConn, err := grpc.NewClient(r.networkManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating network manager grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer networkManagerConn.Close()

	networkManager := networkmanager.NewNetworkServiceClient(networkManagerConn)

	for _, adapterId := range microVm.GetNetworkOrder() {
		adapter, err := dbContext.NetworkAdapters().Find(ctx, adapterId)
		if err != nil {
			return fmt.Errorf("getting network adapter %s from db: %w", adapterId, err)
		}

		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkId())
		if err != nil {
			return fmt.Errorf("getting network %s from db: %w", adapter.GetNetworkId(), err)
		}

		networkAdapters = append(networkAdapters, &microvmmanager.NetworkAdapterInfo{
			AdapterName: netdev.NicName(adapter.GetAdapterKey()),
			MacAddress:  adapter.GetMacAddress(),
		})

		err = r.configureNetworkAdapter(ctx, networkManager, network, adapter, networkmanager.AdapterType_MACVTAP)
		if err != nil {
			return err
		}
	}

	microVmManagerConn, err := grpc.NewClient(r.microVmManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating microvm manager grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer microVmManagerConn.Close()

	microVmManager := microvmmanager.NewMicroVmServiceClient(microVmManagerConn)

	initMode, err := initModeProtoOf(microVm.GetInitMode())
	if err != nil {
		return err
	}

	logger.Infof("Calling microvm manager to create vm")

	_, err = microVmManager.CreateVm(ctx, &microvmmanager.CreateVmRequest{
		Id: microVm.GetId().String(),
		Spec: &types.MachineSpec{
			CpuCores:  microVm.GetCpuCount(),
			RamBytes:  microVm.GetRamBytes(),
			DiskBytes: microVm.GetDiskBytes(),
		},
		ReadonlyDisk: microVm.GetReadonlyDisk(),
		Kernel:       r.imagePath("kernel", microVm.GetKernel()),
		Image:        r.imagePath("ext4", microVm.GetImage()),
		Networks:     networkAdapters,
		SerialNumber: microVm.GetSerialNumber(),
		InitMode:     initMode,
		CloudInit: &types.CloudInitData{
			Meta:    microVm.GetCloudInitMetaData(),
			Vendor:  microVm.GetCloudInitVendorData(),
			User:    microVm.GetCloudInitUserData(),
			Network: microVm.GetCloudInitNetworkConfig(),
		},
		ImageMetadata: microVm.GetImageMetadata(),
	})
	if err != nil {
		return fmt.Errorf("calling microvm manager to create vm: %w", err)
	}

	microVm.SetPlacementStatus(repositories.MicroVmPlacementStatusPlaced, nil)
	dbContext.MicroVms().Update(microVm)

	if err = dbContext.SaveChanges(ctx); err != nil {
		return fmt.Errorf("persisting placement status: %w", err)
	}

	placed = true

	r.eventFanout.Publish(&types.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: uint64(time.Now().UnixMilli()),
		Kind: &types.Event_InstanceEvent{
			InstanceEvent: &types.InstanceEvent{
				InstanceId: id.String(),
				Kind:       &types.InstanceEvent_PlacedEvent{},
			},
		},
	})

	r.eventFanout.Publish(&types.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: uint64(time.Now().UnixMilli()),
		Kind: &types.Event_InstanceEvent{
			InstanceEvent: &types.InstanceEvent{
				InstanceId: id.String(),
				Kind:       &types.InstanceEvent_CreatedEvent{},
			},
		},
	})

	if startImmediately {
		_, err := microVmManager.StartVm(ctx, &microvmmanager.StartVmRequest{
			Id: microVm.GetId().String(),
		})
		if err != nil {
			return fmt.Errorf("calling microvm manager to start vm: %w", err)
		}
	}

	return nil
}

func (r *reconciler) modifyMicroVm(ctx context.Context, id uuid.UUID) error {
	logger := logging.FromContext(ctx)

	logger.Infof("Modifying microvm: %v", id)

	dbContext, err := r.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	microVm, err := dbContext.MicroVms().Find(ctx, id)
	if err != nil {
		return fmt.Errorf("getting microvm %s from db: %w", id, err)
	}

	networkAdapters := make([]*microvmmanager.NetworkAdapterInfo, 0, len(microVm.GetNetworkOrder()))

	networkManagerConn, err := grpc.NewClient(r.networkManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating network manager grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer networkManagerConn.Close()

	networkManager := networkmanager.NewNetworkServiceClient(networkManagerConn)

	for _, adapterId := range microVm.GetNetworkOrder() {
		adapter, err := dbContext.NetworkAdapters().Find(ctx, adapterId)
		if err != nil {
			return fmt.Errorf("getting network adapter %s from db: %w", adapterId, err)
		}

		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkId())
		if err != nil {
			return fmt.Errorf("getting network %s from db: %w", adapter.GetNetworkId(), err)
		}

		networkAdapters = append(networkAdapters, &microvmmanager.NetworkAdapterInfo{
			AdapterName: netdev.NicName(adapter.GetAdapterKey()),
			MacAddress:  adapter.GetMacAddress(),
		})

		err = r.configureNetworkAdapter(ctx, networkManager, network, adapter, networkmanager.AdapterType_MACVTAP)
		if err != nil {
			return err
		}
	}

	microVmManagerConn, err := grpc.NewClient(r.microVmManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating microvm manager grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer microVmManagerConn.Close()

	microVmManager := microvmmanager.NewMicroVmServiceClient(microVmManagerConn)

	logger.Infof("Calling microvm manager to modify vm")

	_, err = microVmManager.ModifyVm(ctx, &microvmmanager.ModifyVmRequest{
		Id: microVm.GetId().String(),
		Spec: &types.MachineSpec{
			CpuCores:  microVm.GetCpuCount(),
			RamBytes:  microVm.GetRamBytes(),
			DiskBytes: microVm.GetDiskBytes(),
		},
		ReadonlyDisk: microVm.GetReadonlyDisk(),
		Networks:     networkAdapters,
	})
	if err != nil {
		return fmt.Errorf("calling microvm manager: %w", err)
	}

	return nil
}

func (r *reconciler) CreateContainer(id uuid.UUID, startImmediately bool) {
	go func() {
		ctx := context.TODO()

		err := r.createContainer(ctx, id, startImmediately)
		if err != nil {
			logging.FromContext(ctx).Errorf("creating container: %v", err)
		}
	}()
}

func (r *reconciler) createContainer(ctx context.Context, id uuid.UUID, startImmediately bool) (err error) {
	logger := logging.FromContext(ctx)

	logger.Infof("Creating container: %v", id)

	dbContext, err := r.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	container, err := dbContext.Containers().Find(ctx, id)
	if err != nil {
		return fmt.Errorf("getting container %s from db: %w", id, err)
	}

	uidGidMapBase, err := r.reserveContainerUidRange(ctx, id)
	if err != nil {
		return fmt.Errorf("reserving container uid/gid range: %w", err)
	}

	placed := false
	defer func() {
		if err == nil || placed {
			return
		}

		errMsg := err.Error()
		container.SetPlacementStatus(repositories.ContainerPlacementStatusFailed, &errMsg)
		dbContext.Containers().Update(container)

		saveErr := dbContext.SaveChanges(ctx)
		if saveErr != nil {
			logger.Errorf("failed to persist placement failure for container %s: %v", id, saveErr)
			return
		}

		r.eventFanout.Publish(&types.Event{
			EventId:         uuid.New().String(),
			UnixTimestampMs: uint64(time.Now().UnixMilli()),
			Kind: &types.Event_InstanceEvent{
				InstanceEvent: &types.InstanceEvent{
					InstanceId: id.String(),
					Kind: &types.InstanceEvent_PlacementFailedEvent{
						PlacementFailedEvent: &types.InstancePlacementFailedEvent{
							Error: errMsg,
						},
					},
				},
			},
		})
	}()

	containerManagerConn, err := grpc.NewClient(r.containerManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating container manager grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer containerManagerConn.Close()

	containerManager := containermanager.NewContainerServiceClient(containerManagerConn)

	var process *types.ContainerProcess

	if container.GetProcess() != nil {
		var terminal *types.NullableBool
		if container.GetProcess().Terminal != nil {
			terminal = &types.NullableBool{Value: *container.GetProcess().Terminal}
		}

		var noNewPrivileges *types.NullableBool
		if container.GetProcess().NoNewPrivileges != nil {
			noNewPrivileges = &types.NullableBool{Value: *container.GetProcess().NoNewPrivileges}
		}

		process = &types.ContainerProcess{
			Args:            container.GetProcess().Args,
			Cwd:             container.GetProcess().Cwd,
			Env:             container.GetProcess().Env,
			Terminal:        terminal,
			NoNewPrivileges: noNewPrivileges,
		}
	}

	instanceAdapters := make([]*networkmanager.InstanceAdapter, 0, len(container.GetNetworkOrder()))

	var dnsNameservers []string

	networkManagerConn, err := grpc.NewClient(r.networkManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating network manager grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer networkManagerConn.Close()

	networkManager := networkmanager.NewNetworkServiceClient(networkManagerConn)

	for _, adapterId := range container.GetNetworkOrder() {
		adapter, err := dbContext.NetworkAdapters().Find(ctx, adapterId)
		if err != nil {
			return fmt.Errorf("getting network adapter %s from db: %w", adapterId, err)
		}

		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkId())
		if err != nil {
			return fmt.Errorf("getting network %s from db: %w", adapter.GetNetworkId(), err)
		}

		ipamMode, err := ipamModeToWire(network.GetIpamMode())
		if err != nil {
			return fmt.Errorf("mapping ipam mode of network %s: %w", network.GetId(), err)
		}

		addresses, err := adapterAddresses(adapter, network)
		if err != nil {
			return err
		}

		networkNameservers, err := networkDnsNameservers(network)
		if err != nil {
			return fmt.Errorf("resolving dns nameservers of network %s: %w", network.GetId(), err)
		}

		for _, nameserver := range networkNameservers {
			if !slices.Contains(dnsNameservers, nameserver) {
				dnsNameservers = append(dnsNameservers, nameserver)
			}
		}

		instanceAdapters = append(instanceAdapters, &networkmanager.InstanceAdapter{
			AdapterKey:        adapter.GetAdapterKey(),
			InterfaceName:     netdev.InstanceInterfaceName(len(instanceAdapters)),
			FixedAddresses:    addresses.fixed,
			FloatingAddresses: addresses.floating,
			IpamMode:          ipamMode,
			NatEnabled:        network.GetNatEnabled(),
			Subnet:            network.GetSubnet(),
		})

		err = r.configureNetworkAdapter(ctx, networkManager, network, adapter, networkmanager.AdapterType_MACVLAN)
		if err != nil {
			return err
		}
	}

	created, err := containerManager.CreateContainer(ctx, &containermanager.CreateContainerRequest{
		Id:             container.GetId().String(),
		Image:          r.imagePath("erofs", container.GetImage()),
		ImageMetadata:  container.GetImageMetadata(),
		ReadonlyRootfs: container.GetReadonlyRoot(),
		ContainerSpec: &types.ContainerSpec{
			CpuQuotaUs:       container.GetCpuQuotaUs(),
			CpuPeriodUs:      container.GetCpuPeriodUs(),
			MemoryLimitBytes: container.GetMemoryLimitBytes(),
		},
		Hostname:       container.GetHostName(),
		Process:        process,
		UidGidMapBase:  uidGidMapBase,
		SerialNumber:   container.GetSerialNumber(),
		DnsNameservers: dnsNameservers,
	})
	if err != nil {
		return fmt.Errorf("calling container manager to create container: %w", err)
	}

	_, err = networkManager.AttachInstanceAdapters(ctx, &networkmanager.AttachInstanceAdaptersRequest{
		InstanceId: container.GetId().String(),
		Pid:        created.GetPid(),
		Adapters:   instanceAdapters,
	})
	if err != nil {
		return fmt.Errorf("calling network manager to attach instance adapters: %w", err)
	}

	container.SetPlacementStatus(repositories.ContainerPlacementStatusPlaced, nil)
	dbContext.Containers().Update(container)

	if err = dbContext.SaveChanges(ctx); err != nil {
		return fmt.Errorf("persisting placement status: %w", err)
	}

	placed = true

	r.eventFanout.Publish(&types.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: uint64(time.Now().UnixMilli()),
		Kind: &types.Event_InstanceEvent{
			InstanceEvent: &types.InstanceEvent{
				InstanceId: id.String(),
				Kind:       &types.InstanceEvent_PlacedEvent{},
			},
		},
	})

	r.eventFanout.Publish(&types.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: uint64(time.Now().UnixMilli()),
		Kind: &types.Event_InstanceEvent{
			InstanceEvent: &types.InstanceEvent{
				InstanceId: id.String(),
				Kind:       &types.InstanceEvent_CreatedEvent{},
			},
		},
	})

	if startImmediately {
		_, err := containerManager.StartContainer(ctx, &containermanager.StartContainerRequest{
			Id: container.GetId().String(),
		})
		if err != nil {
			return fmt.Errorf("calling container manager to start container: %w", err)
		}
	}

	return nil
}

const (
	containerUidRangeOffset = 100000
	containerUidRangeSize   = 65536
)

func (r *reconciler) reserveContainerUidRange(ctx context.Context, containerId uuid.UUID) (uint32, error) {
	dbContext, err := r.dbFactory.NewDbContext(ctx)
	if err != nil {
		return 0, fmt.Errorf("creating db context: %w", err)
	}

	uidRange, err := dbContext.ContainerUidRanges().FindFree(ctx)
	if err != nil {
		return 0, fmt.Errorf("finding free container uid range: %w", err)
	}

	if uidRange != nil {
		uidRange.SetContainerId(&containerId)
		dbContext.ContainerUidRanges().Update(uidRange)
	} else {
		block, err := dbContext.ContainerUidRanges().GetNextBlock(ctx)
		if err != nil {
			return 0, fmt.Errorf("getting next container uid range block: %w", err)
		}

		uidRange = repositories.NewContainerUidRange(block)
		uidRange.SetContainerId(&containerId)
		dbContext.ContainerUidRanges().Insert(uidRange)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return 0, fmt.Errorf("saving changes: %w", err)
	}

	return containerUidRangeOffset + uidRange.GetBlock()*containerUidRangeSize, nil
}

func (r *reconciler) CreateVm(id uuid.UUID, startImmediately bool) {
	go func() {
		logger := logging.Logger.With("vm", id)

		ctx := context.TODO()
		ctx = logging.WithLogger(ctx, logger)

		err := r.createVm(ctx, id, startImmediately)
		if err != nil {
			// TODO: proper logging and reporting to control plane
			logger.Errorf("reconciling VM: %v", err)
		}
	}()
}

func (r *reconciler) ModifyVm(id uuid.UUID) {
	go func() {
		logger := logging.Logger.With("vm", id)

		ctx := context.TODO()
		ctx = logging.WithLogger(ctx, logger)

		err := r.modifyVm(ctx, id)
		if err != nil {
			// TODO: proper logging and reporting to control plane
			logger.Errorf("reconciling VM: %v", err)
		}
	}()
}

func (r *reconciler) createVm(ctx context.Context, id uuid.UUID, startImmediately bool) (err error) {
	logger := logging.FromContext(ctx)

	logger.Infof("Creating VM: %v", id)

	dbContext, err := r.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	vm, err := dbContext.Vms().Find(ctx, id)
	if err != nil {
		return fmt.Errorf("getting vm %s from db: %w", id, err)
	}

	placed := false
	defer func() {
		if err == nil || placed {
			return
		}

		errMsg := err.Error()
		vm.SetPlacementStatus(repositories.VmPlacementStatusFailed, &errMsg)
		dbContext.Vms().Update(vm)

		saveErr := dbContext.SaveChanges(ctx)
		if saveErr != nil {
			logger.Errorf("failed to persist placement failure for vm %s: %v", id, saveErr)
			return
		}

		r.eventFanout.Publish(&types.Event{
			EventId:         uuid.New().String(),
			UnixTimestampMs: uint64(time.Now().UnixMilli()),
			Kind: &types.Event_InstanceEvent{
				InstanceEvent: &types.InstanceEvent{
					InstanceId: id.String(),
					Kind: &types.InstanceEvent_PlacementFailedEvent{
						PlacementFailedEvent: &types.InstancePlacementFailedEvent{
							Error: errMsg,
						},
					},
				},
			},
		})
	}()

	networkAdapters := make([]*qemu.NetworkAdapterInfo, 0, len(vm.GetNetworkOrder()))

	networkManagerConn, err := grpc.NewClient(r.networkManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating network manager grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer networkManagerConn.Close()

	networkManager := networkmanager.NewNetworkServiceClient(networkManagerConn)

	for _, adapterId := range vm.GetNetworkOrder() {
		adapter, err := dbContext.NetworkAdapters().Find(ctx, adapterId)
		if err != nil {
			return fmt.Errorf("getting network adapter %s from db: %w", adapterId, err)
		}

		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkId())
		if err != nil {
			return fmt.Errorf("getting network %s from db: %w", adapter.GetNetworkId(), err)
		}

		networkAdapters = append(networkAdapters, &qemu.NetworkAdapterInfo{
			AdapterName: netdev.NicName(adapter.GetAdapterKey()),
			MacAddress:  adapter.GetMacAddress(),
		})

		err = r.configureNetworkAdapter(ctx, networkManager, network, adapter, networkmanager.AdapterType_MACVTAP)
		if err != nil {
			return err
		}
	}

	qemuManagerConn, err := grpc.NewClient(r.qemuManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating qemu manager grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer qemuManagerConn.Close()

	qemuManager := qemu.NewQemuServiceClient(qemuManagerConn)

	logger.Infof("Calling qemu manager to reconcile vm")

	_, err = qemuManager.CreateVm(ctx, &qemu.CreateVmRequest{
		Id: vm.GetId().String(),
		Spec: &types.MachineSpec{
			CpuCores:  vm.GetCpuCount(),
			RamBytes:  vm.GetRamBytes(),
			DiskBytes: vm.GetDiskBytes(),
		},
		ReadonlyDisk: vm.GetReadonlyDisk(),
		Image:        r.imagePath("qcow2", vm.GetImage()),
		Networks:     networkAdapters,
		CloudInit: &types.CloudInitData{
			Meta:    vm.GetCloudInitMetaData(),
			Network: vm.GetCloudInitNetworkConfig(),
			Vendor:  vm.GetCloudInitVendorData(),
			User:    vm.GetCloudInitUserData(),
		},
		SerialNumber: vm.GetSerialNumber(),
	})
	if err != nil {
		return fmt.Errorf("calling qemu manager to create VM: %w", err)
	}

	vm.SetPlacementStatus(repositories.VmPlacementStatusPlaced, nil)
	dbContext.Vms().Update(vm)

	if err = dbContext.SaveChanges(ctx); err != nil {
		return fmt.Errorf("persisting placement status: %w", err)
	}

	placed = true

	r.eventFanout.Publish(&types.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: uint64(time.Now().UnixMilli()),
		Kind: &types.Event_InstanceEvent{
			InstanceEvent: &types.InstanceEvent{
				InstanceId: id.String(),
				Kind:       &types.InstanceEvent_PlacedEvent{},
			},
		},
	})

	logger.Debug("publishing create event")
	r.eventFanout.Publish(&types.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: uint64(time.Now().UnixMilli()),
		Kind: &types.Event_InstanceEvent{
			InstanceEvent: &types.InstanceEvent{
				InstanceId: id.String(),
				Kind:       &types.InstanceEvent_CreatedEvent{},
			},
		},
	})
	logger.Debug("published create event")

	if startImmediately {
		_, err := qemuManager.StartVm(ctx, &qemu.StartVmRequest{
			Id: vm.GetId().String(),
		})
		if err != nil {
			return fmt.Errorf("calling qemu manager to start VM: %w", err)
		}
	}

	return nil
}

func (r *reconciler) imagePath(formatDir string, sha256 string) string {
	first := sha256[0:2]
	second := sha256[2:4]

	return path.Join(r.imageDirectory, formatDir, first, second, sha256)
}

func (r *reconciler) modifyVm(ctx context.Context, id uuid.UUID) error {
	logger := logging.FromContext(ctx)

	logger.Infof("Modifying VM: %v", id)

	dbContext, err := r.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	vm, err := dbContext.Vms().Find(ctx, id)
	if err != nil {
		return fmt.Errorf("getting vm %s from db: %w", id, err)
	}

	logger.Infof("Downloading image")

	conn, err := grpc.Dial(r.imageManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating image manager grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	networkAdapters := make([]*qemu.NetworkAdapterInfo, 0, len(vm.GetNetworkOrder()))

	networkManagerConn, err := grpc.NewClient(r.networkManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating network manager grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer networkManagerConn.Close()

	networkManager := networkmanager.NewNetworkServiceClient(networkManagerConn)

	for _, adapterId := range vm.GetNetworkOrder() {
		adapter, err := dbContext.NetworkAdapters().Find(ctx, adapterId)
		if err != nil {
			return fmt.Errorf("getting network adapter %s from db: %w", adapterId, err)
		}

		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkId())
		if err != nil {
			return fmt.Errorf("getting network %s from db: %w", adapter.GetNetworkId(), err)
		}

		networkAdapters = append(networkAdapters, &qemu.NetworkAdapterInfo{
			AdapterName: netdev.NicName(adapter.GetAdapterKey()),
			MacAddress:  adapter.GetMacAddress(),
		})

		err = r.configureNetworkAdapter(ctx, networkManager, network, adapter, networkmanager.AdapterType_MACVTAP)
		if err != nil {
			return err
		}
	}

	qemuManagerConn, err := grpc.NewClient(r.qemuManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating qemu manager grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer qemuManagerConn.Close()

	qemuManager := qemu.NewQemuServiceClient(qemuManagerConn)

	logger.Infof("Calling qemu manager to reconcile vm")

	_, err = qemuManager.ModifyVm(ctx, &qemu.ModifyVmRequest{
		Id: vm.GetId().String(),
		Spec: &types.MachineSpec{
			CpuCores:  vm.GetCpuCount(),
			RamBytes:  vm.GetRamBytes(),
			DiskBytes: vm.GetDiskBytes(),
		},
		ReadonlyDisk: vm.GetReadonlyDisk(),
		Networks:     networkAdapters,
		CloudInit: &types.CloudInitData{
			Meta:    vm.GetCloudInitMetaData(),
			Network: vm.GetCloudInitNetworkConfig(),
			Vendor:  vm.GetCloudInitVendorData(),
			User:    vm.GetCloudInitUserData(),
		},
	})
	if err != nil {
		return fmt.Errorf("calling qemu manager: %w", err)
	}

	return nil
}

func RemoveNetworkAdapter(
	ctx context.Context,
	networkManager networkmanager.NetworkServiceClient,
	network *repositories.Network,
	adapter *repositories.NetworkAdapter,
	adapterType networkmanager.AdapterType,
) error {
	logger := logging.FromContext(ctx)

	if details, ok := network.GetDetails().(*repositories.VxlanDetails); ok {
		logger.Infof("Skipping adapter removal for %s: vxlan transport is never configured (vni %d)", adapter.GetAdapterKey(), details.Vni)
		return nil
	}

	segmentId, transport, err := networkSegment(network)
	if err != nil {
		return err
	}

	addresses, err := adapterAddresses(adapter, network)
	if err != nil {
		return err
	}

	logger.Infof("Calling network manager to remove adapter %s", adapter.GetAdapterKey())

	_, err = networkManager.RemoveAdapter(ctx, &networkmanager.RemoveAdapterRequest{
		VlanId:            segmentId,
		Transport:         transport,
		AdapterKey:        adapter.GetAdapterKey(),
		Subnet:            network.GetSubnet(),
		AdapterType:       adapterType,
		FixedAddresses:    addresses.fixed,
		FloatingAddresses: addresses.floating,
	})
	if err != nil {
		return fmt.Errorf("removing adapter %s: %w", adapter.GetAdapterKey(), err)
	}

	return nil
}

func (r *reconciler) RemoveUnusedNetworks(networkIds []uuid.UUID) {
	go func() {
		ctx := logging.WithLogger(context.TODO(), logging.Logger)

		err := r.removeUnusedNetworks(ctx, networkIds)
		if err != nil {
			logging.FromContext(ctx).Errorf("removing unused networks: %v", err)
		}
	}()
}

func (r *reconciler) removeUnusedNetworks(ctx context.Context, networkIds []uuid.UUID) error {
	networkManagerConn, err := grpc.NewClient(r.networkManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating network manager client: %w", err)
	}
	defer networkManagerConn.Close()

	networkManager := networkmanager.NewNetworkServiceClient(networkManagerConn)

	for _, networkId := range networkIds {
		err = r.removeNetworkIfUnused(ctx, networkManager, networkId)
		if err != nil {
			return err
		}
	}

	return nil
}

func (r *reconciler) removeNetworkIfUnused(
	ctx context.Context,
	networkManager networkmanager.NetworkServiceClient,
	networkId uuid.UUID,
) error {
	logger := logging.FromContext(ctx)

	r.networkLocks.Lock(networkId)
	defer r.networkLocks.Unlock(networkId)

	dbContext, err := r.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	inUse, err := dbContext.NetworkAdapters().Any(ctx, repositories.NewNetworkAdapterFilter().WithNetworkId(networkId))
	if err != nil {
		return fmt.Errorf("checking adapters of network %s: %w", networkId, err)
	}

	if inUse {
		return nil
	}

	network, err := dbContext.Networks().Find(ctx, networkId)
	if err != nil {
		return fmt.Errorf("getting network %s: %w", networkId, err)
	}

	if _, ok := network.GetDetails().(*repositories.VxlanDetails); !ok {
		segmentId, transport, err := networkSegment(network)
		if err != nil {
			return err
		}

		logger.Infof("Calling network manager to remove network (%s segment %d)", transport, segmentId)

		_, err = networkManager.RemoveNetwork(ctx, &networkmanager.RemoveNetworkRequest{
			VlanId:    segmentId,
			Transport: transport,
		})
		if err != nil {
			return fmt.Errorf("removing network (%s segment %d): %w", transport, segmentId, err)
		}
	}

	dbContext.Networks().Delete(network)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return fmt.Errorf("saving changes: %w", err)
	}

	return nil
}
