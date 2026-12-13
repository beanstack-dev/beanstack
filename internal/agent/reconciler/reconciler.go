package reconciler

import (
	"beanstack/api/containermanager"
	"beanstack/api/containermanager/containermanagerconnect"
	"beanstack/api/microvmmanager"
	"beanstack/api/microvmmanager/microvmmanagerconnect"
	"beanstack/api/networkmanager"
	"beanstack/api/networkmanager/networkmanagerconnect"
	qemu "beanstack/api/qemumanager"
	"beanstack/api/qemumanager/qemumanagerconnect"
	"beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/netdev"
	"beanstack/internal/utils/lock"
	netutil "beanstack/internal/utils/network"
	"context"
	"fmt"
	"net/netip"
	"path"
	"slices"

	"codeberg.org/gwenya/go-fanout"
	"connectrpc.com/connect"
	"github.com/The127/go-clock"
	"github.com/google/uuid"
)

type Reconciler interface {
	CreateVM(ctx context.Context, id uuid.UUID, startImmediately bool)
	ModifyVM(ctx context.Context, id uuid.UUID)
	CreateContainer(ctx context.Context, id uuid.UUID, startImmediately bool)
	CreateMicroVM(ctx context.Context, id uuid.UUID, startImmediately bool)
	ModifyMicroVM(ctx context.Context, id uuid.UUID)
	RemoveUnusedNetworks(ctx context.Context, networkIDs []uuid.UUID)
	EnsureAdapter(ctx context.Context, adapterID uuid.UUID) error
}

type reconciler struct {
	clock               clock.Service
	dbFactory           db.Factory
	eventFanout         fanout.Fanout[*types.Event]
	imageDirectory      string
	qemuManagerAPI      string
	microVMManagerAPI   string
	containerManagerAPI string
	networkManagerAPI   string

	networkLocks *lock.Manager
}

func New(
	clk clock.Service,
	dbFactory db.Factory,
	eventFanout fanout.Fanout[*types.Event],
	imageDirectory string,
	qemuManagerAPI string,
	microVMManagerAPI string,
	containerManagerAPI string,
	networkManagerAPI string,
) Reconciler {
	return &reconciler{
		clock:               clk,
		dbFactory:           dbFactory,
		eventFanout:         eventFanout,
		imageDirectory:      imageDirectory,
		qemuManagerAPI:      qemuManagerAPI,
		microVMManagerAPI:   microVMManagerAPI,
		containerManagerAPI: containerManagerAPI,
		networkManagerAPI:   networkManagerAPI,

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
		return set, fmt.Errorf("parsing subnet %q of network %s: %w", network.GetSubnet(), network.GetID(), err)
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
		return types.IpamMode_IPAM_MODE_AUTO, nil

	case repositories.IpamModeManual:
		return types.IpamMode_IPAM_MODE_MANUAL, nil

	case repositories.IpamModeUnmanaged:
		return types.IpamMode_IPAM_MODE_UNMANAGED, nil

	default:
		return 0, fmt.Errorf("unknown ipam mode: %s", mode)
	}
}

func networkDNSNameservers(network *repositories.Network) ([]string, error) {
	switch network.GetDNSMode() {
	case repositories.DNSModeDefault, repositories.DNSModeNone:
		return nil, nil

	case repositories.DNSModeCustom:
		return network.GetDNSNameservers(), nil

	default:
		return nil, fmt.Errorf("unknown dns mode: %s", network.GetDNSMode())
	}
}

func networkSegment(network *repositories.Network) (uint32, networkmanager.SegmentTransport, error) {
	segmentID, err := network.GetSegmentID()
	if err != nil {
		return 0, 0, err
	}

	switch network.GetKind() {
	case repositories.NetworkKindVlan:
		return segmentID, networkmanager.SegmentTransport_SEGMENT_TRANSPORT_VLAN, nil

	case repositories.NetworkKindLocal:
		return segmentID, networkmanager.SegmentTransport_SEGMENT_TRANSPORT_LOCAL, nil

	default:
		return 0, 0, fmt.Errorf("unknown network kind %q", network.GetKind())
	}
}

func (r *reconciler) configureNetworkAdapter(
	ctx context.Context,
	networkManager networkmanagerconnect.NetworkServiceClient,
	network *repositories.Network,
	adapter *repositories.NetworkAdapter,
	adapterType networkmanager.AdapterType,
) error {
	logger := logging.FromContext(ctx)

	segmentID, transport, err := networkSegment(network)
	if err != nil {
		return err
	}

	r.networkLocks.Lock(network.GetID())
	defer r.networkLocks.Unlock(network.GetID())

	logger.Infof("Calling network manager to configure network (%s segment %d)", transport, segmentID)

	_, err = networkManager.ConfigureNetwork(ctx, connect.NewRequest(&networkmanager.ConfigureNetworkRequest{
		VlanId:     segmentID,
		Transport:  transport,
		NatEnabled: network.GetNatEnabled(),
		Subnet:     network.GetSubnet(),
	}))
	if err != nil {
		return fmt.Errorf("configuring network (%s segment %d): %w", transport, segmentID, err)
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

	_, err = networkManager.ConfigureAdapter(ctx, connect.NewRequest(&networkmanager.ConfigureAdapterRequest{
		VlanId:            segmentID,
		Transport:         transport,
		AdapterKey:        adapter.GetAdapterKey(),
		MacAddr:           adapter.GetMacAddress(),
		NatEnabled:        network.GetNatEnabled(),
		Subnet:            network.GetSubnet(),
		AdapterType:       adapterType,
		IpamMode:          ipamMode,
		FixedAddresses:    addresses.fixed,
		FloatingAddresses: addresses.floating,
	}))
	if err != nil {
		return fmt.Errorf("configuring adapter %s: %w", adapter.GetAdapterKey(), err)
	}

	return nil
}

func adapterTypeOf(adapter *repositories.NetworkAdapter) (networkmanager.AdapterType, error) {
	switch {
	case adapter.GetVMID() != nil:
		return networkmanager.AdapterType_ADAPTER_TYPE_MACVTAP, nil

	case adapter.GetMicroVMID() != nil:
		return networkmanager.AdapterType_ADAPTER_TYPE_MACVTAP, nil

	case adapter.GetContainerID() != nil:
		return networkmanager.AdapterType_ADAPTER_TYPE_MACVLAN, nil

	default:
		return 0, fmt.Errorf("network adapter %s belongs to no instance", adapter.GetID())
	}
}

func (r *reconciler) EnsureAdapter(ctx context.Context, adapterID uuid.UUID) error {
	dbContext, err := r.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	adapter, err := dbContext.NetworkAdapters().Find(ctx, adapterID)
	if err != nil {
		return fmt.Errorf("getting network adapter %s from db: %w", adapterID, err)
	}

	network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkID())
	if err != nil {
		return fmt.Errorf("getting network %s from db: %w", adapter.GetNetworkID(), err)
	}

	adapterType, err := adapterTypeOf(adapter)
	if err != nil {
		return err
	}

	networkManagerConn, err := netutil.NewConnectConn(r.networkManagerAPI, nil)
	if err != nil {
		return fmt.Errorf("creating network manager client: %w", err)
	}
	defer logging.CloseAndLog(ctx, networkManagerConn, "network manager connection")

	networkManager := networkmanagerconnect.NewNetworkServiceClient(networkManagerConn.HTTPClient, networkManagerConn.BaseURL, networkManagerConn.Options)

	err = r.configureNetworkAdapter(ctx, networkManager, network, adapter, adapterType)
	if err != nil {
		return err
	}

	return nil
}

func (r *reconciler) CreateMicroVM(ctx context.Context, id uuid.UUID, startImmediately bool) {
	go func() {
		logger := logging.FromContext(ctx).With("microvm", id)

		ctx := context.WithoutCancel(ctx)
		ctx = logging.WithLogger(ctx, logger)

		err := r.createMicroVM(ctx, id, startImmediately)
		if err != nil {
			logger.Errorf("creating microvm: %v", err)
		}
	}()
}

func (r *reconciler) ModifyMicroVM(ctx context.Context, id uuid.UUID) {
	go func() {
		logger := logging.FromContext(ctx).With("microvm", id)

		ctx := context.WithoutCancel(ctx)
		ctx = logging.WithLogger(ctx, logger)

		err := r.modifyMicroVM(ctx, id)
		if err != nil {
			logger.Errorf("modifying microvm: %v", err)
		}
	}()
}

func initModeProtoOf(mode repositories.InitMode) (types.InitMode, error) {
	switch mode {
	case repositories.InitModeImage:
		return types.InitMode_INIT_MODE_IMAGE, nil

	case repositories.InitModeBeanstack:
		return types.InitMode_INIT_MODE_BEANSTACK, nil

	default:
		return 0, fmt.Errorf("unknown init mode: %s", mode)
	}
}

func (r *reconciler) createMicroVM(ctx context.Context, id uuid.UUID, startImmediately bool) (err error) {
	logger := logging.FromContext(ctx)

	logger.Infof("Creating microvm: %v", id)

	dbContext, err := r.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	microVM, err := dbContext.MicroVms().Find(ctx, id)
	if err != nil {
		return fmt.Errorf("getting microvm %s from db: %w", id, err)
	}

	placed := false
	defer func() {
		if err == nil || placed {
			return
		}

		errMsg := err.Error()
		microVM.SetPlacementStatus(repositories.MicroVMPlacementStatusFailed, &errMsg)
		dbContext.MicroVms().Update(microVM)

		saveErr := dbContext.SaveChanges(ctx)
		if saveErr != nil {
			logger.Errorf("failed to persist placement failure for microvm %s: %v", id, saveErr)
			return
		}

		r.eventFanout.Publish(&types.Event{
			EventId:         uuid.New().String(),
			UnixTimestampMs: uint64(r.clock.Now().UnixMilli()),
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

	networkAdapters := make([]*microvmmanager.NetworkAdapterInfo, 0, len(microVM.GetNetworkOrder()))

	networkManagerConn, err := netutil.NewConnectConn(r.networkManagerAPI, nil)
	if err != nil {
		return fmt.Errorf("creating network manager client: %w", err)
	}
	defer logging.CloseAndLog(ctx, networkManagerConn, "network manager connection")

	networkManager := networkmanagerconnect.NewNetworkServiceClient(networkManagerConn.HTTPClient, networkManagerConn.BaseURL, networkManagerConn.Options)

	for _, adapterID := range microVM.GetNetworkOrder() {
		adapter, err := dbContext.NetworkAdapters().Find(ctx, adapterID)
		if err != nil {
			return fmt.Errorf("getting network adapter %s from db: %w", adapterID, err)
		}

		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkID())
		if err != nil {
			return fmt.Errorf("getting network %s from db: %w", adapter.GetNetworkID(), err)
		}

		networkAdapters = append(networkAdapters, &microvmmanager.NetworkAdapterInfo{
			AdapterName: netdev.NicName(adapter.GetAdapterKey()),
			MacAddress:  adapter.GetMacAddress(),
		})

		err = r.configureNetworkAdapter(ctx, networkManager, network, adapter, networkmanager.AdapterType_ADAPTER_TYPE_MACVTAP)
		if err != nil {
			return err
		}
	}

	microVMManagerConn, err := netutil.NewConnectConn(r.microVMManagerAPI, nil)
	if err != nil {
		return fmt.Errorf("creating microvm manager client: %w", err)
	}
	defer logging.CloseAndLog(ctx, microVMManagerConn, "microvm manager connection")

	microVMManager := microvmmanagerconnect.NewMicroVmServiceClient(microVMManagerConn.HTTPClient, microVMManagerConn.BaseURL, microVMManagerConn.Options)

	initMode, err := initModeProtoOf(microVM.GetInitMode())
	if err != nil {
		return err
	}

	logger.Infof("Calling microvm manager to create vm")

	_, err = microVMManager.CreateVM(ctx, connect.NewRequest(&microvmmanager.CreateVMRequest{
		Id: microVM.GetID().String(),
		Spec: &types.MachineSpec{
			CpuCores:  microVM.GetCPUCount(),
			RamBytes:  microVM.GetRAMBytes(),
			DiskBytes: microVM.GetDiskBytes(),
		},
		ReadonlyDisk: microVM.GetReadonlyDisk(),
		Kernel:       r.imagePath("kernel", microVM.GetKernel()),
		Image:        r.imagePath("ext4", microVM.GetImage()),
		Networks:     networkAdapters,
		SerialNumber: microVM.GetSerialNumber(),
		InitMode:     initMode,
		CloudInit: &types.CloudInitData{
			Meta:    microVM.GetCloudInitMetaData(),
			Vendor:  microVM.GetCloudInitVendorData(),
			User:    microVM.GetCloudInitUserData(),
			Network: microVM.GetCloudInitNetworkConfig(),
		},
		ImageMetadata: microVM.GetImageMetadata(),
	}))
	if err != nil {
		return fmt.Errorf("calling microvm manager to create vm: %w", err)
	}

	microVM.SetPlacementStatus(repositories.MicroVMPlacementStatusPlaced, nil)
	dbContext.MicroVms().Update(microVM)

	if err = dbContext.SaveChanges(ctx); err != nil {
		return fmt.Errorf("persisting placement status: %w", err)
	}

	placed = true

	r.eventFanout.Publish(&types.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: uint64(r.clock.Now().UnixMilli()),
		Kind: &types.Event_InstanceEvent{
			InstanceEvent: &types.InstanceEvent{
				InstanceId: id.String(),
				Kind:       &types.InstanceEvent_PlacedEvent{},
			},
		},
	})

	r.eventFanout.Publish(&types.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: uint64(r.clock.Now().UnixMilli()),
		Kind: &types.Event_InstanceEvent{
			InstanceEvent: &types.InstanceEvent{
				InstanceId: id.String(),
				Kind:       &types.InstanceEvent_CreatedEvent{},
			},
		},
	})

	if startImmediately {
		_, err := microVMManager.StartVM(ctx, connect.NewRequest(&microvmmanager.StartVMRequest{
			Id: microVM.GetID().String(),
		}))
		if err != nil {
			return fmt.Errorf("calling microvm manager to start vm: %w", err)
		}
	}

	return nil
}

func (r *reconciler) modifyMicroVM(ctx context.Context, id uuid.UUID) error {
	logger := logging.FromContext(ctx)

	logger.Infof("Modifying microvm: %v", id)

	dbContext, err := r.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	microVM, err := dbContext.MicroVms().Find(ctx, id)
	if err != nil {
		return fmt.Errorf("getting microvm %s from db: %w", id, err)
	}

	networkAdapters := make([]*microvmmanager.NetworkAdapterInfo, 0, len(microVM.GetNetworkOrder()))

	networkManagerConn, err := netutil.NewConnectConn(r.networkManagerAPI, nil)
	if err != nil {
		return fmt.Errorf("creating network manager client: %w", err)
	}
	defer logging.CloseAndLog(ctx, networkManagerConn, "network manager connection")

	networkManager := networkmanagerconnect.NewNetworkServiceClient(networkManagerConn.HTTPClient, networkManagerConn.BaseURL, networkManagerConn.Options)

	for _, adapterID := range microVM.GetNetworkOrder() {
		adapter, err := dbContext.NetworkAdapters().Find(ctx, adapterID)
		if err != nil {
			return fmt.Errorf("getting network adapter %s from db: %w", adapterID, err)
		}

		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkID())
		if err != nil {
			return fmt.Errorf("getting network %s from db: %w", adapter.GetNetworkID(), err)
		}

		networkAdapters = append(networkAdapters, &microvmmanager.NetworkAdapterInfo{
			AdapterName: netdev.NicName(adapter.GetAdapterKey()),
			MacAddress:  adapter.GetMacAddress(),
		})

		err = r.configureNetworkAdapter(ctx, networkManager, network, adapter, networkmanager.AdapterType_ADAPTER_TYPE_MACVTAP)
		if err != nil {
			return err
		}
	}

	microVMManagerConn, err := netutil.NewConnectConn(r.microVMManagerAPI, nil)
	if err != nil {
		return fmt.Errorf("creating microvm manager client: %w", err)
	}
	defer logging.CloseAndLog(ctx, microVMManagerConn, "microvm manager connection")

	microVMManager := microvmmanagerconnect.NewMicroVmServiceClient(microVMManagerConn.HTTPClient, microVMManagerConn.BaseURL, microVMManagerConn.Options)

	logger.Infof("Calling microvm manager to modify vm")

	_, err = microVMManager.ModifyVM(ctx, connect.NewRequest(&microvmmanager.ModifyVMRequest{
		Id: microVM.GetID().String(),
		Spec: &types.MachineSpec{
			CpuCores:  microVM.GetCPUCount(),
			RamBytes:  microVM.GetRAMBytes(),
			DiskBytes: microVM.GetDiskBytes(),
		},
		ReadonlyDisk: microVM.GetReadonlyDisk(),
		Networks:     networkAdapters,
	}))
	if err != nil {
		return fmt.Errorf("calling microvm manager: %w", err)
	}

	return nil
}

func (r *reconciler) CreateContainer(ctx context.Context, id uuid.UUID, startImmediately bool) {
	go func() {
		logger := logging.FromContext(ctx).With("container", id)

		ctx := context.WithoutCancel(ctx)
		ctx = logging.WithLogger(ctx, logger)

		err := r.createContainer(ctx, id, startImmediately)
		if err != nil {
			logger.Errorf("creating container: %v", err)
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

	uidGidMapBase, err := r.reserveContainerUIDRange(ctx, id)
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
			UnixTimestampMs: uint64(r.clock.Now().UnixMilli()),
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

	containerManagerConn, err := netutil.NewConnectConn(r.containerManagerAPI, nil)
	if err != nil {
		return fmt.Errorf("creating container manager client: %w", err)
	}
	defer logging.CloseAndLog(ctx, containerManagerConn, "container manager connection")

	containerManager := containermanagerconnect.NewContainerServiceClient(containerManagerConn.HTTPClient, containerManagerConn.BaseURL, containerManagerConn.Options)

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

	networkManagerConn, err := netutil.NewConnectConn(r.networkManagerAPI, nil)
	if err != nil {
		return fmt.Errorf("creating network manager client: %w", err)
	}
	defer logging.CloseAndLog(ctx, networkManagerConn, "network manager connection")

	networkManager := networkmanagerconnect.NewNetworkServiceClient(networkManagerConn.HTTPClient, networkManagerConn.BaseURL, networkManagerConn.Options)

	for _, adapterID := range container.GetNetworkOrder() {
		adapter, err := dbContext.NetworkAdapters().Find(ctx, adapterID)
		if err != nil {
			return fmt.Errorf("getting network adapter %s from db: %w", adapterID, err)
		}

		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkID())
		if err != nil {
			return fmt.Errorf("getting network %s from db: %w", adapter.GetNetworkID(), err)
		}

		ipamMode, err := ipamModeToWire(network.GetIpamMode())
		if err != nil {
			return fmt.Errorf("mapping ipam mode of network %s: %w", network.GetID(), err)
		}

		addresses, err := adapterAddresses(adapter, network)
		if err != nil {
			return err
		}

		networkNameservers, err := networkDNSNameservers(network)
		if err != nil {
			return fmt.Errorf("resolving dns nameservers of network %s: %w", network.GetID(), err)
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

		err = r.configureNetworkAdapter(ctx, networkManager, network, adapter, networkmanager.AdapterType_ADAPTER_TYPE_MACVLAN)
		if err != nil {
			return err
		}
	}

	created, err := containerManager.CreateContainer(ctx, connect.NewRequest(&containermanager.CreateContainerRequest{
		Id:             container.GetID().String(),
		Image:          r.imagePath("erofs", container.GetImage()),
		ImageMetadata:  container.GetImageMetadata(),
		ReadonlyRootfs: container.GetReadonlyRoot(),
		ContainerSpec: &types.ContainerSpec{
			CpuQuotaUs:       container.GetCPUQuotaUs(),
			CpuPeriodUs:      container.GetCPUPeriodUs(),
			MemoryLimitBytes: container.GetMemoryLimitBytes(),
		},
		Hostname:       container.GetHostName(),
		Process:        process,
		UidGidMapBase:  uidGidMapBase,
		SerialNumber:   container.GetSerialNumber(),
		DnsNameservers: dnsNameservers,
	}))
	if err != nil {
		return fmt.Errorf("calling container manager to create container: %w", err)
	}

	_, err = networkManager.AttachInstanceAdapters(ctx, connect.NewRequest(&networkmanager.AttachInstanceAdaptersRequest{
		InstanceId: container.GetID().String(),
		Pid:        created.Msg.GetPid(),
		Adapters:   instanceAdapters,
	}))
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
		UnixTimestampMs: uint64(r.clock.Now().UnixMilli()),
		Kind: &types.Event_InstanceEvent{
			InstanceEvent: &types.InstanceEvent{
				InstanceId: id.String(),
				Kind:       &types.InstanceEvent_PlacedEvent{},
			},
		},
	})

	r.eventFanout.Publish(&types.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: uint64(r.clock.Now().UnixMilli()),
		Kind: &types.Event_InstanceEvent{
			InstanceEvent: &types.InstanceEvent{
				InstanceId: id.String(),
				Kind:       &types.InstanceEvent_CreatedEvent{},
			},
		},
	})

	if startImmediately {
		_, err := containerManager.StartContainer(ctx, connect.NewRequest(&containermanager.StartContainerRequest{
			Id: container.GetID().String(),
		}))
		if err != nil {
			return fmt.Errorf("calling container manager to start container: %w", err)
		}
	}

	return nil
}

const (
	containerUIDRangeOffset = 100000
	containerUIDRangeSize   = 65536
)

func (r *reconciler) reserveContainerUIDRange(ctx context.Context, containerID uuid.UUID) (uint32, error) {
	dbContext, err := r.dbFactory.NewDbContext(ctx)
	if err != nil {
		return 0, fmt.Errorf("creating db context: %w", err)
	}

	uidRange, err := dbContext.ContainerUIDRanges().FindFree(ctx)
	if err != nil {
		return 0, fmt.Errorf("finding free container uid range: %w", err)
	}

	if uidRange != nil {
		uidRange.SetContainerID(&containerID)
		dbContext.ContainerUIDRanges().Update(uidRange)
	} else {
		block, err := dbContext.ContainerUIDRanges().GetNextBlock(ctx)
		if err != nil {
			return 0, fmt.Errorf("getting next container uid range block: %w", err)
		}

		uidRange = repositories.NewContainerUIDRange(block)
		uidRange.SetContainerID(&containerID)
		dbContext.ContainerUIDRanges().Insert(uidRange)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return 0, fmt.Errorf("saving changes: %w", err)
	}

	return containerUIDRangeOffset + uidRange.GetBlock()*containerUIDRangeSize, nil
}

func (r *reconciler) CreateVM(ctx context.Context, id uuid.UUID, startImmediately bool) {
	go func() {
		logger := logging.FromContext(ctx).With("vm", id)

		ctx := context.WithoutCancel(ctx)
		ctx = logging.WithLogger(ctx, logger)

		err := r.createVM(ctx, id, startImmediately)
		if err != nil {
			// TODO: proper logging and reporting to control plane
			logger.Errorf("reconciling VM: %v", err)
		}
	}()
}

func (r *reconciler) ModifyVM(ctx context.Context, id uuid.UUID) {
	go func() {
		logger := logging.FromContext(ctx).With("vm", id)

		ctx := context.WithoutCancel(ctx)
		ctx = logging.WithLogger(ctx, logger)

		err := r.modifyVM(ctx, id)
		if err != nil {
			// TODO: proper logging and reporting to control plane
			logger.Errorf("reconciling VM: %v", err)
		}
	}()
}

func (r *reconciler) createVM(ctx context.Context, id uuid.UUID, startImmediately bool) (err error) {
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
		vm.SetPlacementStatus(repositories.VMPlacementStatusFailed, &errMsg)
		dbContext.Vms().Update(vm)

		saveErr := dbContext.SaveChanges(ctx)
		if saveErr != nil {
			logger.Errorf("failed to persist placement failure for vm %s: %v", id, saveErr)
			return
		}

		r.eventFanout.Publish(&types.Event{
			EventId:         uuid.New().String(),
			UnixTimestampMs: uint64(r.clock.Now().UnixMilli()),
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

	networkManagerConn, err := netutil.NewConnectConn(r.networkManagerAPI, nil)
	if err != nil {
		return fmt.Errorf("creating network manager client: %w", err)
	}
	defer logging.CloseAndLog(ctx, networkManagerConn, "network manager connection")

	networkManager := networkmanagerconnect.NewNetworkServiceClient(networkManagerConn.HTTPClient, networkManagerConn.BaseURL, networkManagerConn.Options)

	for _, adapterID := range vm.GetNetworkOrder() {
		adapter, err := dbContext.NetworkAdapters().Find(ctx, adapterID)
		if err != nil {
			return fmt.Errorf("getting network adapter %s from db: %w", adapterID, err)
		}

		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkID())
		if err != nil {
			return fmt.Errorf("getting network %s from db: %w", adapter.GetNetworkID(), err)
		}

		networkAdapters = append(networkAdapters, &qemu.NetworkAdapterInfo{
			AdapterName: netdev.NicName(adapter.GetAdapterKey()),
			MacAddress:  adapter.GetMacAddress(),
		})

		err = r.configureNetworkAdapter(ctx, networkManager, network, adapter, networkmanager.AdapterType_ADAPTER_TYPE_MACVTAP)
		if err != nil {
			return err
		}
	}

	qemuManagerConn, err := netutil.NewConnectConn(r.qemuManagerAPI, nil)
	if err != nil {
		return fmt.Errorf("creating qemu manager client: %w", err)
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	qemuManager := qemumanagerconnect.NewQemuServiceClient(qemuManagerConn.HTTPClient, qemuManagerConn.BaseURL, qemuManagerConn.Options)

	logger.Infof("Calling qemu manager to reconcile vm")

	_, err = qemuManager.CreateVM(ctx, connect.NewRequest(&qemu.CreateVMRequest{
		Id: vm.GetID().String(),
		Spec: &types.MachineSpec{
			CpuCores:  vm.GetCPUCount(),
			RamBytes:  vm.GetRAMBytes(),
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
	}))
	if err != nil {
		return fmt.Errorf("calling qemu manager to create VM: %w", err)
	}

	vm.SetPlacementStatus(repositories.VMPlacementStatusPlaced, nil)
	dbContext.Vms().Update(vm)

	if err = dbContext.SaveChanges(ctx); err != nil {
		return fmt.Errorf("persisting placement status: %w", err)
	}

	placed = true

	r.eventFanout.Publish(&types.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: uint64(r.clock.Now().UnixMilli()),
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
		UnixTimestampMs: uint64(r.clock.Now().UnixMilli()),
		Kind: &types.Event_InstanceEvent{
			InstanceEvent: &types.InstanceEvent{
				InstanceId: id.String(),
				Kind:       &types.InstanceEvent_CreatedEvent{},
			},
		},
	})
	logger.Debug("published create event")

	if startImmediately {
		_, err := qemuManager.StartVM(ctx, connect.NewRequest(&qemu.StartVMRequest{
			Id: vm.GetID().String(),
		}))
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

func (r *reconciler) modifyVM(ctx context.Context, id uuid.UUID) error {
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

	networkAdapters := make([]*qemu.NetworkAdapterInfo, 0, len(vm.GetNetworkOrder()))

	networkManagerConn, err := netutil.NewConnectConn(r.networkManagerAPI, nil)
	if err != nil {
		return fmt.Errorf("creating network manager client: %w", err)
	}
	defer logging.CloseAndLog(ctx, networkManagerConn, "network manager connection")

	networkManager := networkmanagerconnect.NewNetworkServiceClient(networkManagerConn.HTTPClient, networkManagerConn.BaseURL, networkManagerConn.Options)

	for _, adapterID := range vm.GetNetworkOrder() {
		adapter, err := dbContext.NetworkAdapters().Find(ctx, adapterID)
		if err != nil {
			return fmt.Errorf("getting network adapter %s from db: %w", adapterID, err)
		}

		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkID())
		if err != nil {
			return fmt.Errorf("getting network %s from db: %w", adapter.GetNetworkID(), err)
		}

		networkAdapters = append(networkAdapters, &qemu.NetworkAdapterInfo{
			AdapterName: netdev.NicName(adapter.GetAdapterKey()),
			MacAddress:  adapter.GetMacAddress(),
		})

		err = r.configureNetworkAdapter(ctx, networkManager, network, adapter, networkmanager.AdapterType_ADAPTER_TYPE_MACVTAP)
		if err != nil {
			return err
		}
	}

	qemuManagerConn, err := netutil.NewConnectConn(r.qemuManagerAPI, nil)
	if err != nil {
		return fmt.Errorf("creating qemu manager client: %w", err)
	}
	defer logging.CloseAndLog(ctx, qemuManagerConn, "qemu manager connection")

	qemuManager := qemumanagerconnect.NewQemuServiceClient(qemuManagerConn.HTTPClient, qemuManagerConn.BaseURL, qemuManagerConn.Options)

	logger.Infof("Calling qemu manager to reconcile vm")

	_, err = qemuManager.ModifyVM(ctx, connect.NewRequest(&qemu.ModifyVMRequest{
		Id: vm.GetID().String(),
		Spec: &types.MachineSpec{
			CpuCores:  vm.GetCPUCount(),
			RamBytes:  vm.GetRAMBytes(),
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
	}))
	if err != nil {
		return fmt.Errorf("calling qemu manager: %w", err)
	}

	return nil
}

func RemoveNetworkAdapter(
	ctx context.Context,
	networkManager networkmanagerconnect.NetworkServiceClient,
	network *repositories.Network,
	adapter *repositories.NetworkAdapter,
	adapterType networkmanager.AdapterType,
) error {
	logger := logging.FromContext(ctx)

	if details, ok := network.GetDetails().(*repositories.VxlanDetails); ok {
		logger.Infof("Skipping adapter removal for %s: vxlan transport is never configured (vni %d)", adapter.GetAdapterKey(), details.Vni)
		return nil
	}

	segmentID, transport, err := networkSegment(network)
	if err != nil {
		return err
	}

	addresses, err := adapterAddresses(adapter, network)
	if err != nil {
		return err
	}

	logger.Infof("Calling network manager to remove adapter %s", adapter.GetAdapterKey())

	_, err = networkManager.RemoveAdapter(ctx, connect.NewRequest(&networkmanager.RemoveAdapterRequest{
		VlanId:            segmentID,
		Transport:         transport,
		AdapterKey:        adapter.GetAdapterKey(),
		Subnet:            network.GetSubnet(),
		AdapterType:       adapterType,
		FixedAddresses:    addresses.fixed,
		FloatingAddresses: addresses.floating,
	}))
	if err != nil {
		return fmt.Errorf("removing adapter %s: %w", adapter.GetAdapterKey(), err)
	}

	return nil
}

func (r *reconciler) RemoveUnusedNetworks(ctx context.Context, networkIDs []uuid.UUID) {
	go func() {
		ctx := context.WithoutCancel(ctx)

		err := r.removeUnusedNetworks(ctx, networkIDs)
		if err != nil {
			logging.FromContext(ctx).Errorf("removing unused networks: %v", err)
		}
	}()
}

func (r *reconciler) removeUnusedNetworks(ctx context.Context, networkIDs []uuid.UUID) error {
	networkManagerConn, err := netutil.NewConnectConn(r.networkManagerAPI, nil)
	if err != nil {
		return fmt.Errorf("creating network manager client: %w", err)
	}
	defer logging.CloseAndLog(ctx, networkManagerConn, "network manager connection")

	networkManager := networkmanagerconnect.NewNetworkServiceClient(networkManagerConn.HTTPClient, networkManagerConn.BaseURL, networkManagerConn.Options)

	for _, networkID := range networkIDs {
		err = r.removeNetworkIfUnused(ctx, networkManager, networkID)
		if err != nil {
			return err
		}
	}

	return nil
}

func (r *reconciler) removeNetworkIfUnused(
	ctx context.Context,
	networkManager networkmanagerconnect.NetworkServiceClient,
	networkID uuid.UUID,
) error {
	logger := logging.FromContext(ctx)

	r.networkLocks.Lock(networkID)
	defer r.networkLocks.Unlock(networkID)

	dbContext, err := r.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	inUse, err := dbContext.NetworkAdapters().Any(ctx, repositories.NewNetworkAdapterFilter().WithNetworkID(networkID))
	if err != nil {
		return fmt.Errorf("checking adapters of network %s: %w", networkID, err)
	}

	if inUse {
		return nil
	}

	network, err := dbContext.Networks().Find(ctx, networkID)
	if err != nil {
		return fmt.Errorf("getting network %s: %w", networkID, err)
	}

	if _, ok := network.GetDetails().(*repositories.VxlanDetails); !ok {
		segmentID, transport, err := networkSegment(network)
		if err != nil {
			return err
		}

		logger.Infof("Calling network manager to remove network (%s segment %d)", transport, segmentID)

		_, err = networkManager.RemoveNetwork(ctx, connect.NewRequest(&networkmanager.RemoveNetworkRequest{
			VlanId:    segmentID,
			Transport: transport,
		}))
		if err != nil {
			return fmt.Errorf("removing network (%s segment %d): %w", transport, segmentID, err)
		}
	}

	dbContext.Networks().Delete(network)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return fmt.Errorf("saving changes: %w", err)
	}

	return nil
}
