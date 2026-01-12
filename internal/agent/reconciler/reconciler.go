package reconciler

import (
	"beanstack/api/containermanager"
	"beanstack/api/networkmanager"
	qemu "beanstack/api/qemumanager"
	"beanstack/api/types"
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/images"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"github.com/google/uuid"
	"go.podman.io/image/v5/signature"
	imageStorage "go.podman.io/image/v5/storage"
	"go.podman.io/image/v5/transports/alltransports"
	"go.podman.io/storage"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"go.podman.io/image/v5/copy"
)

type Reconciler interface {
	ReconcileVM(id uuid.UUID)
	ReconcileContainer(id uuid.UUID)
}

type reconciler struct {
	dbFactory           db.Factory
	downloader          images.ImageDownloader
	qemuManagerApi      string
	containerManagerApi string
	networkManagerApi   string
}

func New(
	dbFactory db.Factory,
	downloader images.ImageDownloader,
	qemuManagerApi string,
	containerManagerApi string,
	networkManagerApi string,
) Reconciler {
	return &reconciler{
		dbFactory:           dbFactory,
		downloader:          downloader,
		qemuManagerApi:      qemuManagerApi,
		containerManagerApi: containerManagerApi,
		networkManagerApi:   networkManagerApi,
	}
}

func (r *reconciler) ReconcileContainer(id uuid.UUID) {
	go func() {
		err := r.reconcileContainer(context.TODO(), id)
		if err != nil {
			// TODO: proper logging and reporting to control plane
			logging.Logger.Errorf("reconciling container: %v", err)
		}
	}()
}

func (r *reconciler) reconcileContainer(ctx context.Context, id uuid.UUID) error {
	logging.Logger.Infof("Reconciling container: %v", id)
	dbContext, err := r.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	container, err := dbContext.Containers().Find(ctx, id)
	if err != nil {
		return fmt.Errorf("getting container %s from db: %w", id, err)
	}

	// download image
	logging.Logger.Infof("Downloading image")
	defaultPolicy, err := signature.DefaultPolicy(nil)
	if err != nil {
		return fmt.Errorf("getting default policy: %w", err)
	}

	policyContext, err := signature.NewPolicyContext(defaultPolicy)
	if err != nil {
		return fmt.Errorf("creating policy context: %w", err)
	}

	image := "docker://quay.io/podman/stable:latest"
	srcRef, err := alltransports.ParseImageName(image)
	if err != nil {
		return fmt.Errorf("parsing image name: %w", err)
	}

	storeOpts := storage.StoreOptions{
		GraphRoot: config.C.OciStorageDirectory + "/graph", // e.g. /var/lib/containers/storage
		RunRoot:   config.C.OciStorageDirectory + "/run",   // e.g. /run/containers/storage
	}

	store, err := storage.GetStore(storeOpts)
	if err != nil {
		return fmt.Errorf("opening storage: %w", err)
	}

	destRef, err := imageStorage.Transport.ParseStoreReference(store, image)
	if err != nil {
		return fmt.Errorf("parsing storage reference: %w", err)
	}

	_, err = copy.Image(ctx, policyContext, destRef, srcRef, &copy.Options{})
	if err != nil {
		return fmt.Errorf("downloading oci image: %w", err)
	}

	// TODO: verify the image hash

	// call network manager
	// prepare volumes

	// call container manager
	containerManagerConn, err := grpc.NewClient(r.containerManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating qemu manager grpc client: %w", err)
	}

	containerManager := containermanager.NewContainerServiceClient(containerManagerConn)

	logging.Logger.Infof("Calling container manager to start container")
	_, err = containerManager.ReconcileContainer(ctx, &containermanager.ReconcileContainerRequest{
		Id:      container.GetId().String(),
		ImageId: container.GetImageHash(),
		State:   string(container.GetState()),
	})
	if err != nil {
		return fmt.Errorf("calling container manager: %w", err)
	}

	return nil
}

func (r *reconciler) ReconcileVM(id uuid.UUID) {
	go func() {
		err := r.reconcileVM(context.TODO(), id)
		if err != nil {
			// TODO: proper logging and reporting to control plane
			logging.Logger.Errorf("reconciling VM: %v", err)
		}
	}()
}

func (r *reconciler) reconcileVM(ctx context.Context, id uuid.UUID) error {
	logging.Logger.Infof("Reconciling VM: %v", id)
	dbContext, err := r.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Instances().Find(ctx, id)
	if err != nil {
		return fmt.Errorf("getting instance %s from db: %w", id, err)
	}

	logging.Logger.Infof("Downloading image")
	progress, result := r.downloader.EnsureImageIsDownloaded(instance.GetImageUrl(), instance.GetImageHash())

	lastProgress := -1

loop:
	for {
		select {
		case p := <-progress:
			{
				// TODO: report image download progress to controlplane
				percent := int(p.Current * 100 / p.Total)
				step := percent / 10 * 10 // 0, 10, 20, ...

				if step > lastProgress {
					lastProgress = step
					fmt.Printf(
						"download progress: %d/%d (%d%%)\n",
						p.Current, p.Total, step,
					)
				}
			}
		case err := <-result:
			{
				if err != nil {
					return fmt.Errorf("downloading image: %w", err)
				}

				break loop
			}
		}
	}

	logging.Logger.Infof("Finished downloading image")

	networkManagerConn, err := grpc.NewClient(r.networkManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating network manager grpc client: %w", err)
	}

	networkManager := networkmanager.NewNetworkServiceClient(networkManagerConn)

	volumeModels, err := dbContext.Volumes().List(ctx, repositories.NewVolumeFilter().WithInstanceId(instance.GetId()))
	if err != nil {
		return fmt.Errorf("querying volumes: %w", err)
	}

	volumes := make([]*qemu.VolumeInfo, 0, len(volumeModels))
	for _, model := range volumeModels {
		volumes = append(volumes, &qemu.VolumeInfo{
			Serial: model.GetSerial(),
			Pool:   model.GetRbdPool(),
			Name:   model.GetRbdName(),
		})
	}

	networkAdapters := make([]*qemu.NetworkAdapterInfo, 0, len(instance.GetNetworkOrder()))

	for _, adapterId := range instance.GetNetworkOrder() {
		adapter, err := dbContext.NetworkAdapters().Find(ctx, adapterId)
		if err != nil {
			return fmt.Errorf("getting network adapter %s from db: %w", adapterId, err)
		}

		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkId())
		if err != nil {
			return fmt.Errorf("getting network %s from db: %w", adapter.GetNetworkId(), err)
		}

		networkAdapters = append(networkAdapters, &qemu.NetworkAdapterInfo{
			AdapterName: adapter.GetAdapterName(),
			MacAddress:  adapter.GetMacAddress(),
			BridgeName:  network.GetBridgeName(),
		})

		logging.Logger.Infof("Calling network manager to configure network %d", network.GetVni())
		_, err = networkManager.ConfigureNetwork(ctx, &networkmanager.ConfigureNetworkRequest{
			Vni: uint32(network.GetVni()),
		})
		if err != nil {
			return fmt.Errorf("configuring network %d: %w", network.GetVni(), err)
		}

		logging.Logger.Infof("Calling network manager to configure adapter %s", adapter.GetAdapterName())
		_, err = networkManager.ConfigureAdapter(ctx, &networkmanager.ConfigureAdapterRequest{
			Vni:  uint32(network.GetVni()),
			Name: adapter.GetAdapterName(),
		})
		if err != nil {
			return fmt.Errorf("configuring adapter %s: %w", adapter.GetAdapterName(), err)
		}
	}

	qemuManagerConn, err := grpc.NewClient(r.qemuManagerApi, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating qemu manager grpc client: %w", err)
	}

	qemuManager := qemu.NewQemuServiceClient(qemuManagerConn)

	logging.Logger.Infof("Calling qemu manager to reconcile instance")
	_, err = qemuManager.ReconcileVM(ctx, &qemu.ReconcileVMRequest{
		Id: instance.GetId().String(),
		Spec: &types.MachineSpec{
			CpuCores:  instance.GetCpuCount(),
			RamBytes:  instance.GetRamBytes(),
			DiskBytes: instance.GetDiskBytes(),
		},
		ImageId:  instance.GetImageHash(),
		Networks: networkAdapters,
		Volumes:  volumes,
		State:    string(instance.GetState()),
		CloudInit: &types.CloudInitData{
			Meta:    instance.GetCloudInitMetaData(),
			Network: instance.GetCloudInitNetworkConfig(),
			Vendor:  instance.GetCloudInitVendorData(),
			User:    instance.GetCloudInitUserData(),
		},
	})
	if err != nil {
		return fmt.Errorf("calling qemu manager: %w", err)
	}

	return nil
}
