package reconciler

import (
	"beanstack/api/networkmanager"
	qemu "beanstack/api/qemumanager"
	"beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/images"
	sharedTypes "beanstack/internal/shared/types"
	"context"
	"encoding/base64"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Reconciler interface {
	ReconcileVM(id uuid.UUID)
}

type runnerThingie struct {
	dbFactory                db.Factory
	downloader               images.ImageDownloader
	qemuManagerSocketPath    string
	networkManagerSocketPath string
}

func New(dbFactory db.Factory, downloader images.ImageDownloader, qemuManagerSocketPath string, networkManagerSocketPath string) Reconciler {
	return &runnerThingie{
		dbFactory:                dbFactory,
		downloader:               downloader,
		qemuManagerSocketPath:    qemuManagerSocketPath,
		networkManagerSocketPath: networkManagerSocketPath,
	}
}

func (r *runnerThingie) ReconcileVM(id uuid.UUID) {
	go func() {
		err := r.reconcileVM(context.TODO(), id)
		if err != nil {
			// TODO: proper logging and reporting to control plane
			fmt.Printf("reconciling VM: %v", err)
		}

	}()
}

func (r *runnerThingie) reconcileVM(ctx context.Context, id uuid.UUID) error {
	dbContext, err := r.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Instances().Find(ctx, id)
	if err != nil {
		return fmt.Errorf("getting instance %s from db: %w", id, err)
	}

	progress, result := r.downloader.EnsureImageIsDownloaded(instance.GetImageUrl(), instance.GetImageHash())

	lastProgress := -1

loop:
	for {
		select {
		case p := <-progress:
			{
				// TODO: report image download progress to controlplane
				if p.Total > 0 {
					percent := int(p.Current * 100 / p.Total)
					if percent > lastProgress+10 {
						lastProgress = percent
						fmt.Printf("download progress: %d/%d (%d%%)\n", p.Current, p.Total, percent)
					}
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

	networks := make([]*qemu.NetworkAdapterInfo, 0, len(instance.GetNetworkOrder()))

	for _, adapterId := range instance.GetNetworkOrder() {
		adapter, err := dbContext.NetworkAdapters().Find(ctx, adapterId)
		if err != nil {
			return fmt.Errorf("getting network adapter %s from db: %w", adapterId, err)
		}

		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkId())
		if err != nil {
			return fmt.Errorf("getting network %s from db: %w", adapter.GetNetworkId(), err)
		}

		networks = append(networks, &qemu.NetworkAdapterInfo{
			AdapterName:      adapter.GetAdapterName(),
			MacAddress:       adapter.GetMacAddress(),
			Vni:              uint32(network.GetVni()),
			BridgeName:       network.GetBridgeName(),
			VxlanAdapterName: network.GetVxlanAdapterName(),
		})

	}

	networkManagerConn, err := grpc.NewClient("unix:"+r.networkManagerSocketPath, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating network manager grpc client: %w", err)
	}

	networkManager := networkmanager.NewNetworkServiceClient(networkManagerConn)

	if instance.GetState() != sharedTypes.InstanceStateDeleted {
		for _, network := range networks {
			_, err := networkManager.ConfigureNetwork(ctx, &networkmanager.ConfigureNetworkRequest{
				Vni: network.GetVni(),
			})
			if err != nil {
				return fmt.Errorf("configuring network %d: %w", network.GetVni(), err)
			}
		}
	}

	qemuManagerConn, err := grpc.NewClient("unix:"+r.qemuManagerSocketPath, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating qemu manager grpc client: %w", err)
	}

	qemuManager := qemu.NewQemuServiceClient(qemuManagerConn)

	_, err = qemuManager.ReconcileVM(ctx, &qemu.ReconcileVMRequest{
		Id: instance.GetId().String(),
		Spec: &types.MachineSpec{
			CpuCores:  instance.GetCpuCount(),
			RamBytes:  instance.GetRamBytes(),
			DiskBytes: instance.GetDiskBytes(),
		},
		ImageId:  instance.GetImageHash(),
		Networks: networks,
		State:    string(instance.GetState()),
		CloudInit: &types.CloudInitData{
			Meta: base64.RawStdEncoding.EncodeToString([]byte(fmt.Sprintf("instance-id: %s", instance.GetId()))),
			// sets the root password to "root" for development purposes
			User: "I2Nsb3VkLWNvbmZpZwp1c2VyczoKICAtIG5hbWU6IHJvb3QKICAgIGxvY2tfcGFzc3dkOiBmYWxzZQogICAgaGFzaGVkX3Bhc3N3ZDogIiQ2JHJvdW5kcz00MDk2JG5xeHpzQ1VCNjJSaVVqS3AkWVgwVjhGRGZ6LzlMZFY2ZDVzMFVHS0JUOHRBSDJzdnpCSUxvUzlaL3JXWGpjbnk5WjkuQU50NVhJNlBVODcyNjhVckpyV2VxdG1IMWx1cGdadEtaSS8iCgo",
		},
	})

	if err != nil {
		return err
	}

	return nil
}
